package fan

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sensorTree(t *testing.T) (set func(path, content string)) {
	t.Helper()
	dir := t.TempDir()
	oldH, oldS, oldI := hwmonDir, sysDir, disksINI
	t.Cleanup(func() { hwmonDir, sysDir, disksINI = oldH, oldS, oldI })
	hwmonDir, sysDir, disksINI = filepath.Join(dir, "hwmon"), filepath.Join(dir, "sys"), filepath.Join(dir, "none.ini")
	return func(path, content string) {
		full := filepath.Join(dir, path)
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSensorReaderRediscoversAfter30sAndAfterAFailedRead(t *testing.T) {
	set := sensorTree(t)
	set("hwmon/hwmon0/name", "coretemp\n")
	set("hwmon/hwmon0/temp1_label", "Package id 0\n")
	set("hwmon/hwmon0/temp1_input", "50000\n")
	clock := time.Unix(1000, 0)
	r := &SensorReader{now: func() time.Time { return clock }}

	if s := r.Read(); s.CPU == nil || *s.CPU != 50 || len(s.NVMe) != 0 {
		t.Fatalf("first read: %+v", s)
	}

	// A chip that appears is not looked for before 30 s, but the values of the known one are read at once.
	set("hwmon/hwmon1/name", "nvme\n")
	set("hwmon/hwmon1/temp1_input", "40000\n")
	set("hwmon/hwmon0/temp1_input", "60000\n")
	clock = clock.Add(sensorRediscover - time.Second)
	if s := r.Read(); s.CPU == nil || *s.CPU != 60 || len(s.NVMe) != 0 {
		t.Fatalf("before 30 s: %+v", s)
	}
	clock = clock.Add(time.Second)
	if s := r.Read(); len(s.NVMe) != 1 || s.NVMe[0].Temp == nil || *s.NVMe[0].Temp != 40 {
		t.Fatalf("after 30 s: %+v", s)
	}

	// A file that cannot be read any more (the hwmon renumbered) rediscovers within the same read. Sysfs fails the
	// read of a removed attribute; a removed regular file keeps answering through its open descriptor, so empty it.
	os.Truncate(filepath.Join(hwmonDir, "hwmon0", "temp1_input"), 0)
	if err := os.RemoveAll(filepath.Join(hwmonDir, "hwmon0")); err != nil {
		t.Fatal(err)
	}
	set("hwmon/hwmon2/name", "coretemp\n")
	set("hwmon/hwmon2/temp1_label", "Package id 0\n")
	set("hwmon/hwmon2/temp1_input", "70000\n")
	clock = clock.Add(time.Second)
	if s := r.Read(); s.CPU == nil || *s.CPU != 70 {
		t.Fatalf("after a failed read: %+v", s)
	}
}

func TestSensorReaderMatchesReadSensors(t *testing.T) {
	set := sensorTree(t)
	set("hwmon/hwmon0/name", "k10temp\n")
	set("hwmon/hwmon0/temp1_label", "Tctl\n")
	set("hwmon/hwmon0/temp1_input", "56750\n")
	set("hwmon/hwmon1/name", "nvme\n")
	set("hwmon/hwmon1/temp1_label", "Composite\n")
	set("hwmon/hwmon1/temp1_input", "41000\n")
	set("hwmon/hwmon1/temp2_label", "Sensor 1\n")
	set("hwmon/hwmon1/temp2_input", "39000\n")
	set("sys/class/net/eth0/x", "")
	set("hwmon/hwmon2/name", "eth0\n")
	set("hwmon/hwmon2/temp1_label", "PHY Temperature\n")
	set("hwmon/hwmon2/temp1_input", "-128000\n")
	r := &SensorReader{}
	want := ReadSensors()
	for i := 0; i < 2; i++ {
		got := r.Read()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("read %d: %+v want %+v", i, got, want)
		}
	}
	if want.CPU == nil || len(want.NVMeExtra) != 1 || len(want.NotConnected) != 1 {
		t.Fatalf("fixture does not cover what it should: %+v", want)
	}
}

func openSensorFiles(t *testing.T) int {
	t.Helper()
	ents, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc/self/fd")
	}
	n := 0
	for _, e := range ents {
		if l, _ := os.Readlink(filepath.Join("/proc/self/fd", e.Name())); strings.HasPrefix(l, hwmonDir) {
			n++
		}
	}
	return n
}

func TestSensorReaderKeepsFilesOpenAndClosesThemOnRediscovery(t *testing.T) {
	set := sensorTree(t)
	set("hwmon/hwmon0/name", "coretemp\n")
	set("hwmon/hwmon0/temp1_label", "Package id 0\n")
	set("hwmon/hwmon0/temp1_input", "50000\n")
	set("hwmon/hwmon0/temp2_label", "Core 0\n")
	set("hwmon/hwmon0/temp2_input", "48000\n")
	clock := time.Unix(1000, 0)
	r := &SensorReader{now: func() time.Time { return clock }}
	t.Cleanup(func() { r.plan.close() })

	for i := 0; i < 3; i++ {
		set("hwmon/hwmon0/temp1_input", strconv.Itoa(50000+i*1000)+"\n")
		if s := r.Read(); s.CPU == nil || *s.CPU != 50+i || openSensorFiles(t) != 2 {
			t.Fatalf("read %d: %+v, %d files open", i, s, openSensorFiles(t))
		}
	}
	// Rediscovery closes the old files before it opens the new ones; the count never grows.
	for i := 0; i < 3; i++ {
		clock = clock.Add(sensorRediscover)
		r.Read()
		if n := openSensorFiles(t); n != 2 {
			t.Fatalf("after rediscovery %d: %d files open", i, n)
		}
	}
	// Changed roots drop the plan too.
	set("other/hwmon0/name", "coretemp\n")
	oldH := hwmonDir
	hwmonDir = filepath.Join(filepath.Dir(oldH), "other")
	r.Read()
	hwmonDir = oldH
	if n := openSensorFiles(t); n != 0 {
		t.Fatalf("after the roots changed: %d files open", n)
	}
}

func TestSensorReaderFollowsAReplacedFile(t *testing.T) {
	set := sensorTree(t)
	set("hwmon/hwmon0/name", "coretemp\n")
	set("hwmon/hwmon0/temp1_label", "Package id 0\n")
	set("hwmon/hwmon0/temp1_input", "50000\n")
	r := &SensorReader{now: func() time.Time { return time.Unix(1000, 0) }}
	t.Cleanup(func() { r.plan.close() })
	r.Read()

	// The open file is stale after a replacement; its failed read makes the reader open the new one.
	path := filepath.Join(hwmonDir, "hwmon0", "temp1_input")
	os.Truncate(path, 0)
	os.Rename(path, path+".old")
	set("hwmon/hwmon0/temp1_input", "61000\n")
	if s := r.Read(); s.CPU == nil || *s.CPU != 61 {
		t.Fatalf("after the replacement: %+v", s)
	}
	if n := openSensorFiles(t); n != 1 {
		t.Fatalf("%d files open", n)
	}
}

func BenchmarkSensorReader(b *testing.B) {
	dir := b.TempDir()
	for i := 0; i < 8; i++ {
		d := filepath.Join(dir, "hwmon", "hwmon"+string(rune('0'+i)))
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, "name"), []byte("nvme\n"), 0o644)
		os.WriteFile(filepath.Join(d, "temp1_input"), []byte("40000\n"), 0o644)
	}
	oldH, oldI := hwmonDir, disksINI
	defer func() { hwmonDir, disksINI = oldH, oldI }()
	hwmonDir, disksINI = filepath.Join(dir, "hwmon"), filepath.Join(dir, "none.ini")
	b.Run("ReadSensors", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			ReadSensors()
		}
	})
	b.Run("SensorReader", func(b *testing.B) {
		r := &SensorReader{}
		for i := 0; i < b.N; i++ {
			r.Read()
		}
	})
}

func BenchmarkDiskTemperatures(b *testing.B) {
	var ini strings.Builder
	for i := range 8 {
		n := strconv.Itoa(i + 1)
		ini.WriteString("[disk" + n + "]\nname=\"disk" + n + "\"\ndevice=\"sd" + string(rune('a'+i)) + "\"\nid=\"Drive_" + n + "\"\ntemp=\"38\"\nspundown=\"0\"\nrotational=\"1\"\n")
		ini.WriteString("status=\"DISK_OK\"\nnumReads=\"100\"\nnumWrites=\"100\"\nnumErrors=\"0\"\nsize=\"8000000000\"\nfsType=\"xfs\"\nwarning=\"50\"\ncritical=\"60\"\n")
	}
	path := filepath.Join(b.TempDir(), "disks.ini")
	if err := os.WriteFile(path, []byte(ini.String()), 0o600); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if got := readDisks(path); len(got) != 8 {
			b.Fatalf("got %d disks", len(got))
		}
	}
}

func TestDiskINIFreshFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "disks.ini")
	const drives = "device=\"before-section\"\n[disk1]\nname=\"disk1\"\ndevice=\"sda\"\nid=\"first\"\n" +
		"rotational=\"0\"\nspundown=\"1\"\ntemp=\"30\"\ntemp=\"37\"\n[disk2]\nname=\"disk2\"\ndevice=\"sdb\"\n" +
		"[cache]\ndevice=\"nvme0n1\"\n[parity]\ndevice=\"sdc\"\ntemp=\"999\""
	if err := os.WriteFile(path, []byte(drives), 0o600); err != nil {
		t.Fatal(err)
	}
	temp := 37
	want := []Disk{{Name: "disk1", Device: "sda", ID: "first", Temp: &temp, Standby: true}, {Name: "disk2", Device: "sdb", HDD: true}, {Device: "sdc", HDD: true}}
	if got := readDisks(path); !reflect.DeepEqual(got, want) {
		t.Fatalf("disks.ini = %+v, want %+v", got, want)
	}
	if err := os.WriteFile(path, []byte("[\"dev1\"]\nname=\"ignored\"\n device = \"sdb\"\n temp = \"42\""), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readUnassigned(path, nil); len(got) != 1 || got[0].Name != "dev1" || got[0].Temp == nil || *got[0].Temp != 42 {
		t.Fatalf("devs.ini = %+v", got)
	}
}
