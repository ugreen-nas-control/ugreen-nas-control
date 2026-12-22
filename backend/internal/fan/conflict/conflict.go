// Package conflict finds other tools that can drive the same fan chip or LED controller as UGREEN NAS Control:
// rival plugins, kernel modules that own the chip, hwmon pwm outputs in manual mode and running rival daemons.
// Everything is read only. Every path is a field of Roots, so tests run against a temp directory.
package conflict

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/ugreen-nas-control/ugreen-nas-control/internal/testenv"
)

// Kinds of finding.
const (
	KindPlugin = "plugin" // /boot/config/plugins/<name>.plg
	KindModule = "module" // kernel module that owns one of our chips
	KindHwmon  = "hwmon"  // hwmon device of our Super-I/O chip with pwm outputs in manual mode
	KindDaemon = "daemon" // a rival process is running
)

// Severities. Block: a rival writer is running, the plugin must not write the same chip. Warn: installed or
// loaded, but nothing is seen writing; shown, nothing yields.
const (
	SeverityBlock = "block"
	SeverityWarn  = "warn"
)

// What a finding controls.
const (
	Fan      = "fan"
	LED      = "led"
	Watchdog = "watchdog" // the IT8613E watchdog timer, owned by it87_wdt while that module is loaded
)

// Conflict is one finding.
type Conflict struct {
	Kind     string   `json:"kind"`
	ID       string   `json:"id"`   // plugin name, module name, process name, hwmon name
	Name     string   `json:"name"` // what the user knows it as
	Controls []string `json:"controls"`
	Severity string   `json:"severity"`
	Detail   string   `json:"detail,omitempty"` // e.g. "pwm1, pwm2 manual"
}

// Roots are the places detection reads; the defaults are the real system paths.
type Roots struct {
	PluginsBoot string // /boot/config/plugins
	PluginsWeb  string // /usr/local/emhttp/plugins
	ProcModules string // /proc/modules
	SysModule   string // /sys/module
	Hwmon       string // /sys/class/hwmon
	Proc        string // /proc
	Self        int    // our own pid, never reported
	// Cache lets a long-running caller skip the kernel threads in Running; nil scans every pid.
	Cache *ProcCache
}

// Default returns the real paths; each can be moved with the UGREEN_* variable of the shell tools.
func Default() Roots {
	env := func(key, def string) string {
		if v := testenv.Get(key); v != "" {
			return v
		}
		return def
	}
	return Roots{
		PluginsBoot: env("UGREEN_PLUGINS_BOOT", "/boot/config/plugins"),
		PluginsWeb:  env("UGREEN_PLUGINS_WEB", "/usr/local/emhttp/plugins"),
		ProcModules: env("UGREEN_PROC_MODULES", "/proc/modules"),
		SysModule:   env("UGREEN_SYS_MODULE", "/sys/module"),
		Hwmon:       env("UGREEN_SYS_HWMON", "/sys/class/hwmon"),
		Proc:        env("UGREEN_PROC", "/proc"),
		Self:        os.Getpid(),
	}
}

type plugin struct {
	id, name string
	controls []string
}

// Plugin file names under /boot/config/plugins (without .plg), as the plugins install themselves.
var plugins = []plugin{
	{"fanctrlplus", "FanCtrl Plus", []string{Fan}},
	{"fanctrlplus2", "FanCtrl Plus 2", []string{Fan}},
	{"dynamix.system.autofan", "Dynamix Auto Fan Control", []string{Fan}},
	{"ugreen-it87", "UGREEN it87 driver (IT-Kuny)", []string{Fan}},
	{"ugreen-led-control", "UGREEN LED Control", []string{LED}},
	{"ugreenleds-driver", "UGREEN LEDs driver", []string{LED}},
	{"UGREEN-LEDs-unRAID", "UGREEN LEDs for Unraid", []string{LED}},
	{"UGREEN-DXP4800GT-LED-Driver", "UGREEN DXP4800 GT LED driver", []string{LED}},
	{"UGREEN-DXP4800Pro-LEDs", "UGREEN DXP4800 Pro LEDs", []string{LED}},
	{"ugreen-idx6011-pro", "UGREEN iDX6011 Pro", []string{Fan, LED}},
	{"unraid-ugreen-idx6011-led-fan", "UGREEN iDX6011 LED and fan", []string{LED}},
}

type module struct {
	id, name string
	controls []string
}

// Kernel modules that own one of our chips.
var modules = []module{
	{"it87", "it87 kernel driver", []string{Fan}},
	{"led_ugreen", "led_ugreen kernel driver", []string{LED}},
	{"leds_sio_201x", "UGREEN CS201x LED driver", []string{LED}},
	{"it87_wdt", "it87_wdt kernel driver", []string{Watchdog}},

	// UGREEN's own vendor modules (drivers/ugreen, names as loaded: dashes become underscores). Fan and watchdog
	// registers live behind the same Super-I/O or EC ports we use; the MCU LED drivers own the LED controller.
	{"ug_it86x_sio", "UGREEN IT8613E driver (ug_it86x_sio)", []string{Fan}},
	{"ug_it86x_sio_dh2600", "UGREEN DH2600 IT8613E driver", []string{Fan}},
	{"ug_it86x_cpufan", "UGREEN DXP480T CPU fan driver", []string{Fan}},
	{"ug_idx6011_sio", "UGREEN iDX6011 EC driver (ug_idx6011_sio)", []string{Fan, Watchdog}},
	{"ug_idx6011pro_sio", "UGREEN iDX6011 Pro EC driver (ug_idx6011pro_sio)", []string{Fan, Watchdog}},
	{"ug_201x", "UGREEN CS201x driver (ug_201x)", []string{Fan, LED, Watchdog}},
	{"ug_sio201", "UGREEN CS201x driver (ug_sio201)", []string{Fan, LED, Watchdog}},
	{"leds_mcu", "UGREEN LED MCU driver (leds_mcu)", []string{LED}},
	{"leds_mcu_28a48", "UGREEN LED MCU driver (leds_mcu_28a48)", []string{LED}},
	{"leds_mcu_68a88", "UGREEN LED MCU driver (leds_mcu_68a88)", []string{LED}},
	{"leds_mcu_n76e003", "UGREEN LED MCU driver (leds_mcu_n76e003)", []string{LED}},
	{"leds_mcu_n76e003_dh2600", "UGREEN LED MCU driver (leds_mcu_n76e003_dh2600)", []string{LED}},
}

type daemon struct {
	arg      string // basename of the program (argv[0], or the script behind an interpreter)
	plugin   string // id of the plugin that starts it, as in plugins
	name     string
	controls []string
}

// Processes that write the chips, matched by the program they run, never by a later argument.
var daemons = []daemon{
	{"ug-fand", "ugreen-idx6011-panel", "ug-fand", []string{Fan}},
	{"fanctrlplus2_loop.sh", "fanctrlplus2", "FanCtrl Plus 2", []string{Fan}},
	{"fanctrlplus_loop.sh", "fanctrlplus", "FanCtrl Plus", []string{Fan}},
	{"autofan", "dynamix.system.autofan", "Dynamix Auto Fan Control", []string{Fan}},
	{"ugreen-fan-control", "ugreen-it87", "UGREEN fan control (IT-Kuny)", []string{Fan}},
	{"ugreen-gt-leds", "UGREEN-DXP4800GT-LED-Driver", "UGREEN DXP4800 GT LED driver", []string{LED}},
	{"ugreen-pro-leds", "UGREEN-DXP4800Pro-LEDs", "UGREEN DXP4800 Pro LEDs", []string{LED}},
	{"ugreen-leds", "ugreenleds-driver", "UGREEN LEDs driver", []string{LED}},
	{"panel_dash", "ugreen-idx6011-pro", "UGREEN iDX6011 Pro", []string{Fan, LED}},
}

// hwmon names of the Super-I/O chips this plugin drives.
var chipNames = []string{"it8613", "it5571"}

// Detect lists everything found; rivals that run come first within their kind.
func (r Roots) Detect() []Conflict {
	var out []Conflict
	out = append(out, r.plugins()...)
	out = append(out, r.modules(modules)...)
	out = append(out, r.hwmon()...)
	out = append(out, r.Daemons()...)
	return out
}

func (r Roots) plugins() (out []Conflict) {
	for _, p := range plugins {
		if exists(filepath.Join(r.PluginsBoot, p.id+".plg")) || isDir(filepath.Join(r.PluginsWeb, p.id)) {
			out = append(out, Conflict{Kind: KindPlugin, ID: p.id, Name: p.name, Controls: p.controls, Severity: SeverityWarn})
		}
	}
	return out
}

// FanOwners is the part of Detect that can change a fan or watchdog decision.
// Installed plugins and manual PWM channels are warnings for the status page only.
func (r Roots) FanOwners() []Conflict {
	return append(r.modules(watchdogModules), r.Daemons()...)
}

// Only kernel modules can own the watchdog. A watchdog-only daemon needs no PID scan.
var watchdogModules = slices.DeleteFunc(slices.Clone(modules), func(m module) bool {
	return !slices.Contains(m.controls, Watchdog)
})

func (r Roots) WatchdogOwned() bool {
	return len(r.modules(watchdogModules)) != 0
}

func (r Roots) modules(want []module) (out []Conflict) {
	loaded := make([]bool, len(want))
	if f, err := os.Open(r.ProcModules); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			name, _, _ := bytes.Cut(bytes.TrimLeft(sc.Bytes(), " \t"), []byte(" "))
			for i, m := range want {
				if string(name) == m.id {
					loaded[i] = true
				}
			}
		}
		_ = f.Close()
	}
	for i, m := range want {
		if loaded[i] || isDir(filepath.Join(r.SysModule, m.id)) {
			out = append(out, Conflict{Kind: KindModule, ID: m.id, Name: m.name, Controls: m.controls, Severity: SeverityWarn})
		}
	}
	return out
}

// hwmon: a device of our chip with pwmN_enable = 1 (manual). The BIOS leaves manual mode behind too, so this
// alone never makes a plugin yield.
func (r Roots) hwmon() (out []Conflict) {
	dirs, _ := filepath.Glob(filepath.Join(r.Hwmon, "hwmon*"))
	for _, dir := range dirs {
		name := readTrim(filepath.Join(dir, "name"))
		if !slices.Contains(chipNames, name) {
			continue
		}
		enables, _ := filepath.Glob(filepath.Join(dir, "pwm[0-9]*_enable"))
		var manual []string
		for _, e := range enables {
			if readTrim(e) == "1" {
				manual = append(manual, strings.TrimSuffix(filepath.Base(e), "_enable"))
			}
		}
		if len(manual) == 0 {
			continue
		}
		slices.Sort(manual)
		out = append(out, Conflict{Kind: KindHwmon, ID: name, Name: name + " hwmon", Controls: []string{Fan}, Severity: SeverityWarn, Detail: strings.Join(manual, ", ") + " manual"})
	}
	return out
}

// Process is a running rival: the program that matched, its pid and what it controls.
type Process struct {
	ID       string // program or script name
	Plugin   string // id of the plugin it belongs to, as in Known
	Name     string
	Controls []string
	PID      int
}

// Running lists the rival processes with their pids (the first pid of each program), by the same match as the
// daemon findings.
func (r Roots) Running() []Process {
	var names []string
	if dir, err := os.Open(r.Proc); err == nil {
		names, _ = dir.Readdirnames(-1)
		_ = dir.Close()
	}
	live := r.Cache.begin(r.Proc)
	defer r.Cache.end(live)
	var buf [cmdlineMax]byte
	var out []Process
	seen := map[string]bool{}
	for _, name := range names {
		if name == "" || name[0] < '0' || name[0] > '9' {
			continue
		}
		pid, err := strconv.Atoi(name)
		if err != nil || pid == r.Self || r.Cache.skip(pid, live) {
			continue
		}
		b, err := readCmdline(r.Proc+"/"+name+"/cmdline", buf[:])
		if err != nil {
			continue
		}
		r.Cache.note(pid, len(b) == 0, live)
		prog := program(b)
		for _, d := range daemons {
			if string(prog) != d.arg {
				continue
			}
			if seen[d.arg] {
				// The lowest pid is the parent of a script's children.
				for i := range out {
					if out[i].ID == d.arg && pid < out[i].PID {
						out[i].PID = pid
					}
				}
				continue
			}
			seen[d.arg] = true
			out = append(out, Process{ID: d.arg, Plugin: d.plugin, Name: d.name, Controls: d.controls, PID: pid})
		}
	}
	slices.SortFunc(out, func(a, b Process) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// cmdlineMax bounds what is read of a cmdline: the program and the script behind an interpreter are in the first
// words.
const cmdlineMax = 4096

// readCmdline reads at most len(buf) bytes of path into buf; when the file is longer, the word cut at the end
// is dropped. A raw descriptor avoids creating an os.File and setting up polling for each PID.
func readCmdline(path string, buf []byte) ([]byte, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	for err == syscall.EINTR {
		fd, err = syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC, 0)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = syscall.Close(fd) }()
	n := 0
	for n < len(buf) {
		m, err := syscall.Read(fd, buf[n:])
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if m == 0 {
			return buf[:n], nil
		}
		n += m
	}
	if i := bytes.LastIndexByte(buf[:n], 0); i >= 0 {
		n = i + 1
	}
	return buf[:n], nil
}

// lastPID is the pid the kernel handed out last (5th field of loadavg), -1 when it cannot be read.
func lastPID(proc string) int {
	f, err := os.Open(filepath.Join(proc, "loadavg"))
	if err != nil {
		return -1
	}
	defer func() { _ = f.Close() }()
	var buf [128]byte
	n, _ := f.Read(buf[:])
	fields := bytes.Fields(buf[:n])
	if len(fields) < 5 {
		return -1
	}
	pid, err := strconv.Atoi(string(fields[4]))
	if err != nil {
		return -1
	}
	return pid
}

// ProcCache remembers which pids had an empty command line (kernel threads), so Running does not read them on
// every call. The kernel allocates pids cyclically, so a pid is reused only after last_pid wraps at pid_max:
// when last_pid is lower than at the previous scan, the whole cache is dropped (a wrap with more than pid_max
// forks between two scans is not detected). An
// entry is trusted only after two empty reads (a process in the middle of exec can read empty once) and is
// dropped when the pid leaves /proc. A pid that is not cached is read in full, and without a readable last_pid
// every pid is.
type ProcCache struct {
	mu    sync.Mutex
	last  int
	idle  map[int]bool // pid -> confirmed by a second empty read
	spare map[int]bool // reuse the previous scan's storage
}

// begin returns the pids seen by this scan, nil when the cache cannot be trusted (then every pid is read);
// end swaps them in as the cache. All four methods are no-ops on a nil cache or a nil scan.
func (c *ProcCache) begin(proc string) map[int]bool {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	last := lastPID(proc)
	if last < 0 || last < c.last {
		c.idle = nil
	}
	c.last = max(last, 0)
	if last < 0 {
		return nil
	}
	if c.spare == nil {
		return make(map[int]bool, len(c.idle))
	}
	clear(c.spare)
	return c.spare
}

func (c *ProcCache) end(live map[int]bool) {
	if c == nil {
		return
	}
	c.spare, c.idle = c.idle, live
	if len(c.spare) > 2*len(live) {
		c.spare = nil
	}
	c.mu.Unlock()
}

// skip says whether pid is a confirmed kernel thread; the entry is carried into the new scan.
func (c *ProcCache) skip(pid int, live map[int]bool) bool {
	if live == nil || !c.idle[pid] {
		return false
	}
	live[pid] = true
	return true
}

// note records what a full read of pid found.
func (c *ProcCache) note(pid int, empty bool, live map[int]bool) {
	if live == nil || !empty {
		return
	}
	_, seenBefore := c.idle[pid]
	live[pid] = seenBefore
}

// Daemons returns just the blocking findings, without scanning installed plugins or drivers.
func (r Roots) Daemons() (out []Conflict) {
	for _, p := range r.Running() {
		out = append(out, Conflict{Kind: KindDaemon, ID: p.ID, Name: p.Name, Controls: p.Controls, Severity: SeverityBlock})
	}
	return out
}

// KnownPlugin is a rival plugin the detector looks for.
type KnownPlugin struct {
	ID, Name string
	Controls []string
}

// Known lists the rival plugins by the name they install under.
func Known() []KnownPlugin {
	out := make([]KnownPlugin, len(plugins))
	for i, p := range plugins {
		out[i] = KnownPlugin{p.id, p.name, p.controls}
	}
	return out
}

// interpreters whose first non-option argument is the script that runs.
var interpreters = []string{"sh", "bash", "dash", "ash", "zsh", "php", "perl", "ruby", "bun", "node", "python", "python3"}

// program: base name of argv[0], or of the script when argv[0] is an interpreter. A tool that only has a rival's
// name among its arguments (pgrep -f, grep, tail, an editor) is not that rival. The result points into cmdline.
func program(cmdline []byte) []byte {
	word, rest, _ := bytes.Cut(cmdline, []byte{0})
	if len(word) == 0 {
		return nil
	}
	prog := baseName(word)
	if !slices.ContainsFunc(interpreters, func(i string) bool { return string(prog) == i }) {
		return prog
	}
	for len(rest) > 0 {
		word, rest, _ = bytes.Cut(rest, []byte{0})
		if len(word) > 0 && word[0] != '-' {
			return baseName(word)
		}
	}
	return prog
}

// baseName is filepath.Base for a non-empty path, without a copy.
func baseName(p []byte) []byte {
	t := bytes.TrimRight(p, "/")
	if len(t) == 0 {
		return p[:1]
	}
	return t[bytes.LastIndexByte(t, '/')+1:]
}

// Blocking says whether a running rival writes what is: Fan or LED.
func Blocking(list []Conflict, what string) []Conflict {
	var out []Conflict
	for _, c := range list {
		if c.Severity == SeverityBlock && slices.Contains(c.Controls, what) {
			out = append(out, c)
		}
	}
	return out
}

// Present says whether any finding, of any severity, controls what. The watchdog petter yields on a loaded
// it87_wdt, which is a warning for the fans and never blocks them.
func Present(list []Conflict, what string) bool {
	return slices.ContainsFunc(list, func(c Conflict) bool { return slices.Contains(c.Controls, what) })
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func readTrim(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }
