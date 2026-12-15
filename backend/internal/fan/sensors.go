package fan

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control/internal/testenv"
)

// Where the sensors live; tests point these at a fake tree.
var (
	hwmonDir = envOr("UGREEN_HWMON", "/sys/class/hwmon")
	disksINI = envOr("UGREEN_DISKS_INI", "/var/local/emhttp/disks.ini")
	devsINI  = envOr("UGREEN_DEVS_INI", "/var/local/emhttp/devs.ini")
)

func envOr(key, def string) string {
	if v := testenv.Get(key); v != "" {
		return v
	}
	return def
}

type Temp struct {
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
	Temp  *int   `json:"temp"`
}

type Disk struct {
	Name    string `json:"name"`
	Device  string `json:"device"`
	ID      string `json:"id,omitempty"` // Unraid's disk id: model_serial
	Temp    *int   `json:"temp"`
	Standby bool   `json:"standby"`
	HDD     bool   `json:"hdd"`
}

// NICTemp is one temperature of a network chip (a NIC with a hwmon, e.g. atlantic: PHY and MAC per port).
type NICTemp struct {
	Iface string `json:"iface"`
	Label string `json:"label,omitempty"` // PHY, MAC
	Temp  *int   `json:"temp"`
}

// Sensors is everything the fan curves look at, plus temperatures that are only shown (GPU, NIC, NVMe
// sensors beyond the composite one); the curves never read those.
type Sensors struct {
	CPU       *int      `json:"cpu"`
	CPUCores  []Temp    `json:"cpu_cores"`
	NVMe      []Temp    `json:"nvme"`
	NVMeExtra []Temp    `json:"nvme_extra"` // Sensor 1, Sensor 2 ... of each drive (name = nvme0, ...)
	NIC       []NICTemp `json:"nic"`
	GPU       *int      `json:"gpu"`
	Disks     []Disk    `json:"disks"`
	// Unassigned are drives Unraid lists in devs.ini but not in disks.ini (mounted with Unassigned Devices, named dev1, dev2 ...).
	// They show their temperature in the case view; the curves read them only when an input names one (disk_max:dev1).
	Unassigned []Disk `json:"unassigned,omitempty"`
	Board      *int   `json:"board"` // mainboard temperature of the fan controller (EC, CS201x); never the ACPI zone
	// ACPI is the acpitz zone. On UGREEN boards it holds a fixed BIOS value (about 28 °C, model reports #165, #266), so it
	// is no measurement: shown as raw data only, never a fan input.
	ACPI *int `json:"acpi_zone"`
	// NotConnected lists the inputs whose reading is not a temperature (an unwired thermistor); they are left out above.
	NotConnected []NotConnected `json:"not_connected"`
}

func readInt(path string) (int, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return n, err == nil
}

func readString(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

// NotConnected is one input that reports a value no sensor can have; Raw is that value in °C.
type NotConnected struct {
	Source string `json:"source"`
	Name   string `json:"name"`
	Raw    int    `json:"raw"`
}

// Plausible temperature range in °C. Outside it the input is not wired (-128 from an empty ITE input, -21 from an ACPI zone
// without a sensor): it is never shown or used.
const (
	tempMin = -10
	tempMax = 125
)

func plausibleTemp(t int) bool { return t >= tempMin && t <= tempMax }

// temp reads a hwmon input in °C; an implausible reading is recorded in NotConnected and returns nil.
func (s *Sensors) temp(source, path string) *int {
	t, _ := s.tempOK(readInt, source, path)
	return t
}

// tempOK is temp that also says whether the file could be read; rd reads the integer in it.
func (s *Sensors) tempOK(rd func(string) (int, bool), source, path string) (*int, bool) {
	t := milliFrom(rd, path)
	if t == nil {
		return nil, false
	}
	if plausibleTemp(*t) {
		return t, true
	}
	name := readString(strings.TrimSuffix(path, "_input") + "_label")
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), "_input")
	}
	s.NotConnected = append(s.NotConnected, NotConnected{Source: source, Name: name, Raw: *t})
	return nil, true
}

func milli(path string) *int { return milliFrom(readInt, path) }

func milliFrom(rd func(string) (int, bool), path string) *int {
	n, ok := rd(path)
	if !ok {
		return nil
	}
	t := (n + 500) / 1000
	if n < 0 {
		t = (n - 500) / 1000
	}
	return &t
}

// ReadSensors collects CPU (coretemp, or k10temp on AMD), NVMe (hwmon) and Unraid's disk temperatures.
// Disks are only read from disks.ini, so a spun-down disk is never woken up. It looks for the sensor files on
// every call; the daemon's SensorReader keeps them between ticks.
func ReadSensors() Sensors {
	s, _ := discoverSensors().read()
	return s
}

// sensorRediscover is how long a SensorReader trusts the sensor files it found.
const sensorRediscover = 30 * time.Second

// SensorReader reads the sensors like ReadSensors but finds the hwmon chips, their input files, the NVMe names and
// the NIC interfaces only every sensorRediscover, or at once when one of those files can no longer be read.
// Values are read on every call. It is not safe for concurrent use.
type SensorReader struct {
	now  func() time.Time // time.Now when nil
	plan *sensorPlan
}

func (r *SensorReader) Read() Sensors {
	now := time.Now
	if r.now != nil {
		now = r.now
	}
	fresh := false
	if r.plan == nil || r.plan.hwmon != hwmonDir || r.plan.sys != sysDir || now().Sub(r.plan.found) >= sensorRediscover {
		r.rediscover(now())
		fresh = true
	}
	s, ok := r.plan.read()
	if !ok && !fresh {
		r.rediscover(now())
		s, _ = r.plan.read()
	}
	return s
}

// rediscover drops the plan, closing its open files, and finds the sensors again.
func (r *SensorReader) rediscover(now time.Time) {
	r.plan.close()
	r.plan = discoverSensors()
	r.plan.found = now
	r.plan.fds = &fdCache{files: map[string]*os.File{}}
}

// fdCache keeps the sensor files open and reads them from offset 0, which sysfs answers with a fresh value each time.
// A failed read reopens the file once, so a replaced file is followed; a file that is gone is dropped.
type fdCache struct {
	files map[string]*os.File
	buf   [64]byte
}

func (c *fdCache) readInt(path string) (int, bool) {
	for attempt := 0; attempt < 2; attempt++ {
		f := c.files[path]
		if f == nil {
			var err error
			if f, err = os.Open(path); err != nil {
				return 0, false
			}
			c.files[path] = f
		}
		n, err := f.ReadAt(c.buf[:], 0)
		if err == nil || err == io.EOF {
			if n == len(c.buf) {
				return readInt(path) // longer than any temperature
			}
			if v, perr := strconv.Atoi(strings.TrimSpace(string(c.buf[:n]))); perr == nil {
				return v, true
			}
		}
		_ = f.Close()
		delete(c.files, path)
	}
	return 0, false
}

func (c *fdCache) close() {
	for p, f := range c.files {
		_ = f.Close()
		delete(c.files, p)
	}
}

// sensorPlan is where the sensors are: the hwmon chips we read and the input files of each.
type sensorPlan struct {
	hwmon, sys string // the roots it was found under
	found      time.Time
	chips      []chipPlan
	fds        *fdCache // nil: open each file for every read
}

func (p *sensorPlan) close() {
	if p != nil && p.fds != nil {
		p.fds.close()
	}
}

type chipPlan struct {
	chip   string // hwmon name
	name   string // nvme0 for an NVMe drive, the interface of a NIC
	inputs []inputPlan
}

type inputPlan struct {
	path  string
	label string
	num   int // N of tempN_input
}

func sortedInputs(dir string) []inputPlan {
	paths, _ := filepath.Glob(filepath.Join(dir, "temp*_input"))
	sort.Slice(paths, func(i, j int) bool { return tempNumber(paths[i]) < tempNumber(paths[j]) })
	out := make([]inputPlan, len(paths))
	for i, p := range paths {
		out[i] = inputPlan{path: p, label: readString(strings.TrimSuffix(p, "_input") + "_label"), num: tempNumber(p)}
	}
	return out
}

func discoverSensors() *sensorPlan {
	p := &sensorPlan{hwmon: hwmonDir, sys: sysDir}
	dirs, _ := filepath.Glob(filepath.Join(hwmonDir, "hwmon*"))
	sort.Slice(dirs, func(i, j int) bool { return hwmonNumber(dirs[i]) < hwmonNumber(dirs[j]) })

	for _, dir := range dirs {
		chip := readString(filepath.Join(dir, "name"))
		switch chip {
		case "coretemp", "k10temp":
			p.chips = append(p.chips, chipPlan{chip: chip, inputs: sortedInputs(dir)})
		case "nvme":
			name := filepath.Base(readLink(filepath.Join(dir, "device")))
			first := inputPlan{path: filepath.Join(dir, "temp1_input"), label: readString(filepath.Join(dir, "temp1_label")), num: 1}
			p.chips = append(p.chips, chipPlan{chip: chip, name: name, inputs: append([]inputPlan{first}, sortedInputs(dir)...)})
		case "acpitz", "amdgpu", "nouveau", "i915", "xe":
			p.chips = append(p.chips, chipPlan{chip: chip, inputs: []inputPlan{{path: filepath.Join(dir, "temp1_input"), num: 1}}})
		default:
			if iface := nicOf(dir); iface != "" {
				in := sortedInputs(dir)
				for i := range in {
					in[i].label = strings.TrimSuffix(in[i].label, " Temperature")
				}
				p.chips = append(p.chips, chipPlan{chip: chip, name: iface, inputs: in})
			}
		}
	}
	return p
}

// read takes the temperatures from the planned files; ok is false when one of them could not be read.
func (p *sensorPlan) read() (s Sensors, ok bool) {
	s = Sensors{NVMeExtra: []Temp{}, NIC: []NICTemp{}, NotConnected: []NotConnected{}}
	ok = true
	rd := readInt
	if p.fds != nil {
		rd = p.fds.readInt
	}
	temp := func(source, path string) *int {
		t, readable := s.tempOK(rd, source, path)
		ok = ok && readable
		return t
	}

	for _, c := range p.chips {
		chip := c.chip
		switch chip {
		case "coretemp":
			for _, in := range c.inputs {
				t := temp(chip, in.path)
				if strings.HasPrefix(in.label, "Package") {
					if s.CPU == nil {
						s.CPU = t
					}
					continue
				}
				s.CPUCores = append(s.CPUCores, Temp{Name: in.label, Temp: t})
			}
		case "k10temp":
			// AMD: Tdie where the chip has it, else Tctl; Tccd* are the core dies.
			for _, in := range c.inputs {
				t := temp(chip, in.path)
				switch in.label {
				case "Tdie":
					if t != nil {
						s.CPU = t
					}
				case "Tctl":
					if s.CPU == nil {
						s.CPU = t
					}
				default:
					s.CPUCores = append(s.CPUCores, Temp{Name: in.label, Temp: t})
				}
			}
		case "nvme":
			first := c.inputs[0]
			s.NVMe = append(s.NVMe, Temp{Name: c.name, Label: first.label, Temp: temp(chip, first.path)})
			// temp2 and up (Sensor 1, ...): shown only; their max/crit are not trustworthy.
			for _, in := range c.inputs[1:] {
				if in.num > 1 {
					s.NVMeExtra = append(s.NVMeExtra, Temp{Name: c.name, Label: in.label, Temp: temp(chip, in.path)})
				}
			}
		case "acpitz":
			if s.ACPI == nil {
				s.ACPI = temp(chip, c.inputs[0].path)
			}
		case "amdgpu", "nouveau", "i915", "xe":
			if s.GPU == nil {
				s.GPU = temp(chip, c.inputs[0].path)
			}
		default:
			for _, in := range c.inputs {
				s.NIC = append(s.NIC, NICTemp{Iface: c.name, Label: in.label, Temp: temp(chip, in.path)})
			}
		}
	}

	// hwmon numbers follow probe order; nvme0, nvme1, ... read better.
	sort.SliceStable(s.NVMe, func(i, j int) bool { return s.NVMe[i].Name < s.NVMe[j].Name })
	sort.SliceStable(s.NVMeExtra, func(i, j int) bool { return s.NVMeExtra[i].Name < s.NVMeExtra[j].Name })
	sort.SliceStable(s.NIC, func(i, j int) bool { return s.NIC[i].Iface < s.NIC[j].Iface })

	// Without a package sensor the hottest core counts.
	if s.CPU == nil {
		for _, c := range s.CPUCores {
			if c.Temp != nil && (s.CPU == nil || *c.Temp > *s.CPU) {
				t := *c.Temp
				s.CPU = &t
			}
		}
	}

	s.Disks = readDisks(disksINI)
	s.Unassigned = readUnassigned(devsINI, s.Disks)
	return s, ok
}

// nicOf is the network interface a hwmon belongs to, "" when it isn't a NIC's: the hwmon's device has a
// net/<iface> child, or the chip is named after an interface in /sys/class/net (atlantic: eth0).
func nicOf(dir string) string {
	if nets, _ := filepath.Glob(filepath.Join(dir, "device", "net", "*")); len(nets) > 0 {
		return filepath.Base(nets[0])
	}
	name := readString(filepath.Join(dir, "name"))
	if name == "" || strings.ContainsAny(name, "/") {
		return ""
	}
	if _, err := os.Stat(filepath.Join(sysDir, "class", "net", name)); err == nil {
		return name
	}
	return ""
}

func readLink(path string) string {
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	return target
}

func hwmonNumber(path string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(filepath.Base(path), "hwmon"))
	return n
}

func tempNumber(path string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "temp"), "_input"))
	return n
}

// readDisks parses Unraid's disks.ini: [section] lines and key="value" lines.
// NVMe devices are skipped; their own sensors are read above.
func readDisks(path string) []Disk {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var disks []Disk
	var cur map[string]string

	flush := func() {
		if cur == nil || cur["device"] == "" || strings.HasPrefix(cur["device"], "nvme") {
			return
		}
		d := Disk{
			Name:    cur["name"],
			Device:  cur["device"],
			ID:      cur["id"],
			Standby: cur["spundown"] == "1",
			HDD:     cur["rotational"] != "0",
		}
		if n, err := strconv.Atoi(cur["temp"]); err == nil && plausibleTemp(n) {
			d.Temp = &n
		}
		disks = append(disks, d)
	}

	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			flush()
			cur = map[string]string{}
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && cur != nil {
			cur[key] = strings.Trim(value, `"`)
		}
	}
	flush()

	return disks
}

// readUnassigned parses Unraid's devs.ini like readDisks parses disks.ini, with the section name (dev1) as the drive's name. Drives
// that disks.ini lists already and NVMe devices are skipped. A drive Unraid reports as spun down keeps no temperature, so it is never read.
func readUnassigned(path string, assigned []Disk) []Disk {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	known := map[string]bool{}
	for _, d := range assigned {
		known[d.Device] = true
	}

	var out []Disk
	var cur map[string]string
	var section string
	flush := func() {
		if cur == nil || section == "" || cur["device"] == "" || strings.HasPrefix(cur["device"], "nvme") || known[cur["device"]] {
			return
		}
		d := Disk{Name: section, Device: cur["device"], ID: cur["id"], Standby: cur["spundown"] == "1", HDD: cur["rotational"] != "0"}
		if n, err := strconv.Atoi(cur["temp"]); err == nil && plausibleTemp(n) && !d.Standby {
			d.Temp = &n
		}
		out = append(out, d)
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			flush()
			section, cur = strings.Trim(line, "[]\""), map[string]string{}
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && cur != nil {
			cur[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
		}
	}
	flush()
	return out
}

// DisksFor are the drives an input looks at: the array and cache drives, and with names also the unassigned ones among them.
// An input without names keeps reading the array and cache drives only, so an unassigned drive never changes a curve by itself.
func (s Sensors) DisksFor(names []string) []Disk {
	if len(names) == 0 || len(s.Unassigned) == 0 {
		return s.Disks
	}
	all := make([]Disk, 0, len(s.Disks)+len(s.Unassigned))
	return append(append(all, s.Disks...), s.Unassigned...)
}

// Hottest disk and NVMe; nil when none reports a temperature.
func (s Sensors) MaxDisk() *int { return s.MaxDiskExcept(nil) }

func (s Sensors) MaxDiskExcept(ignore map[string]bool) *int {
	var hottest *int
	for _, d := range s.Disks {
		if ignore[d.Name] {
			continue
		}
		if d.Temp != nil && (hottest == nil || *d.Temp > *hottest) {
			hottest = d.Temp
		}
	}
	return hottest
}

func (s Sensors) MaxNVMe() *int { return s.MaxNVMeExcept(nil) }

func (s Sensors) MaxNVMeExcept(ignore map[string]bool) *int {
	var hottest *int
	for _, n := range s.NVMe {
		if ignore[n.Name] {
			continue
		}
		if n.Temp != nil && (hottest == nil || *n.Temp > *hottest) {
			hottest = n.Temp
		}
	}
	return hottest
}
