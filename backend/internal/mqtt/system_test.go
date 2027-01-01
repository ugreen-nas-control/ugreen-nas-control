package mqtt

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadCPUStat(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "stat")
	writeFile(t, p, "cpu  100 10 50 800 20 5 5 10 7 3\ncpu0 60 5 20 400 10 2 3 5 0 0\ncpu1 40 5 30 400 10 3 2 5 0 0\nintr 123\nctxt 5\n")
	all, cores, ok := readCPUStat(p)
	if !ok || len(cores) != 2 {
		t.Fatalf("ok %v cores %v", ok, cores)
	}
	// total = user nice system idle iowait irq softirq steal = 1000; busy leaves out idle and iowait (guest is inside user already)
	if all.total != 1000 || all.busy != 180 {
		t.Errorf("all %+v", all)
	}
	if cores[0].total != 505 || cores[0].busy != 95 {
		t.Errorf("cpu0 %+v", cores[0])
	}
	if _, _, ok := readCPUStat(filepath.Join(dir, "missing")); ok {
		t.Error("no file, no reading")
	}
}

func TestPctBetween(t *testing.T) {
	if v := pctBetween(cpuTimes{busy: 100, total: 1000}, cpuTimes{busy: 150, total: 1100}); v == nil || *v != 50 {
		t.Errorf("half busy: %v", v)
	}
	if v := pctBetween(cpuTimes{busy: 100, total: 1000}, cpuTimes{busy: 100, total: 1300}); v == nil || *v != 0 {
		t.Errorf("idle: %v", v)
	}
	if pctBetween(cpuTimes{busy: 100, total: 1000}, cpuTimes{busy: 100, total: 1000}) != nil {
		t.Error("no time passed")
	}
	if pctBetween(cpuTimes{busy: 500, total: 1000}, cpuTimes{busy: 100, total: 2000}) != nil {
		t.Error("a counter that went backwards (a reset) gives no value")
	}
}

func TestReadLoadavgAndMeminfo(t *testing.T) {
	dir := t.TempDir()
	la := filepath.Join(dir, "loadavg")
	writeFile(t, la, "0.42 0.55 0.61 2/345 12345\n")
	if l, ok := readLoadavg(la); !ok || l != [3]float64{0.42, 0.55, 0.61} {
		t.Errorf("loadavg %v %v", l, ok)
	}
	writeFile(t, la, "garbage\n")
	if _, ok := readLoadavg(la); ok {
		t.Error("garbage is no reading")
	}

	mi := filepath.Join(dir, "meminfo")
	writeFile(t, mi, "MemTotal:        8000000 kB\nMemFree:          500000 kB\nMemAvailable:    6000000 kB\nBuffers: 1 kB\nSwapTotal:       2000000 kB\nSwapFree:        1500000 kB\n")
	mem, swap := readMeminfo(mi)
	if mem == nil || mem.Total != 8000000*1024 || mem.Available != 6000000*1024 || mem.Used != 2000000*1024 || mem.UsedPct != 25 {
		t.Errorf("mem %+v", mem)
	}
	if swap == nil || swap.Total != 2000000*1024 || swap.Used != 500000*1024 || swap.UsedPct != 25 {
		t.Errorf("swap %+v", swap)
	}
	writeFile(t, mi, "MemTotal: 8000000 kB\nMemFree: 500000 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\n")
	if mem, swap := readMeminfo(mi); mem != nil || swap != nil {
		t.Errorf("without MemAvailable there is no memory reading, and no swap means nil: %+v %+v", mem, swap)
	}
	if mem, swap := readMeminfo(filepath.Join(dir, "none")); mem != nil || swap != nil {
		t.Error("no file")
	}
}

func TestCollectorSystem(t *testing.T) {
	dir := t.TempDir()
	stat, load, mem := filepath.Join(dir, "stat"), filepath.Join(dir, "loadavg"), filepath.Join(dir, "meminfo")
	oldStat, oldLoad, oldMem, oldSys := procStat, procLoadavg, procMeminfo, sysDir
	t.Cleanup(func() { procStat, procLoadavg, procMeminfo, sysDir = oldStat, oldLoad, oldMem, oldSys })
	procStat, procLoadavg, procMeminfo, sysDir = stat, load, mem, dir
	for n, khz := range map[string]string{"0": "2400000", "1": "1200499"} { // cpu2 has no cpufreq
		writeFile(t, filepath.Join(dir, "devices", "system", "cpu", "cpu"+n, "cpufreq", "scaling_cur_freq"), khz+"\n")
	}
	writeFile(t, load, "1.00 2.00 3.00 1/2 3\n")
	writeFile(t, mem, "MemTotal: 1000 kB\nMemAvailable: 400 kB\nSwapTotal: 0 kB\nSwapFree: 0 kB\n")

	c := &collector{}
	writeFile(t, stat, "cpu  0 0 0 0 0 0 0 0\ncpu0 0 0 0 0 0 0 0 0\ncpu1 0 0 0 0 0 0 0 0\ncpu2 0 0 0 0 0 0 0 0\n")
	first := c.system()
	if first.CPUPct != nil || len(first.Cores) != 3 || first.Cores[0].Pct != nil {
		t.Errorf("the first state has no utilisation yet: %+v", first)
	}
	if first.MHz == nil || *first.MHz != 1800 || *first.Cores[0].MHz != 2400 || *first.Cores[1].MHz != 1200 || first.Cores[2].MHz != nil {
		t.Errorf("frequencies: %+v", first)
	}
	writeFile(t, stat, "cpu  60 0 0 140 0 0 0 0\ncpu0 40 0 0 10 0 0 0 0\ncpu1 10 0 0 90 0 0 0 0\ncpu2 10 0 0 40 0 0 0 0\n")
	s := c.system()
	if s.CPUPct == nil || *s.CPUPct != 30 || *s.Cores[0].Pct != 80 || *s.Cores[1].Pct != 10 || *s.Cores[2].Pct != 20 {
		t.Errorf("utilisation: all %v cores %+v", s.CPUPct, s.Cores)
	}
	if s.Load != [3]float64{1, 2, 3} || s.Mem == nil || s.Mem.UsedPct != 60 || s.Swap != nil {
		t.Errorf("load/mem: %+v %+v", s.Load, s.Mem)
	}

	// in the JSON the unknown stays null, and the keys are the documented ones
	b, _ := json.Marshal(first)
	for _, key := range []string{`"cpu_pct":null`, `"cores":[`, `"cpu_mhz":1800`, `"load":[1,2,3]`, `"mem":{"total":`, `"used_pct":60`, `"swap":null`} {
		if !strings.Contains(string(b), key) {
			t.Errorf("json lacks %s: %s", key, b)
		}
	}
	// a missing /proc/stat leaves the block without CPU values but does not fail
	os.Remove(stat)
	if n := c.system(); n.CPUPct != nil || len(n.Cores) != 0 {
		t.Errorf("no /proc/stat: %+v", n)
	}
}
