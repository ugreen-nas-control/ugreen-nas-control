package mqtt

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// What the system itself reports about its load and memory, read from /proc and sysfs the way `free`, `uptime` and `top` do. Nothing here
// wakes a drive or writes anything.
var (
	procStat    = envOr("UGREEN_PROC_STAT", "/proc/stat")
	procLoadavg = envOr("UGREEN_PROC_LOADAVG", "/proc/loadavg")
	procMeminfo = envOr("UGREEN_PROC_MEMINFO", "/proc/meminfo")
)

// PubCore is one logical CPU: its utilisation in % since the last state and its current frequency in MHz (null where cpufreq is missing).
type PubCore struct {
	Pct *float64 `json:"pct"`
	MHz *int     `json:"mhz"`
}

// PubMem is memory in bytes. Used is Total minus Available (the kernel's MemAvailable counts reclaimable cache as free), so it
// matches what `free` shows as available, not the cache-inclusive "used" of older tools.
type PubMem struct {
	Total     int64   `json:"total"`
	Available int64   `json:"available"`
	Used      int64   `json:"used"`
	UsedPct   float64 `json:"used_pct"`
}

// PubSystem is the load of the system. CPU and the per-core values are null until the second state: a utilisation needs two readings.
type PubSystem struct {
	CPUPct *float64   `json:"cpu_pct"` // all logical CPUs together, in %
	Cores  []PubCore  `json:"cores"`
	MHz    *int       `json:"cpu_mhz"` // mean of the cores' current frequencies
	Load   [3]float64 `json:"load"`    // 1, 5 and 15 minutes
	Mem    *PubMem    `json:"mem"`
	Swap   *PubMem    `json:"swap"` // null without swap
}

// cpuTimes are the jiffies of one line of /proc/stat: busy (everything but idle and iowait, so steal counts as busy) and total.
type cpuTimes struct{ busy, total uint64 }

// readCPUStat reads the "cpu" line (all CPUs) and the "cpuN" lines, indexed by N. ok is false when nothing could be read.
func readCPUStat(path string) (all cpuTimes, cores map[int]cpuTimes, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return all, nil, false
	}
	cores = map[int]cpuTimes{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		var v [10]uint64 // user nice system idle iowait irq softirq steal guest guest_nice
		for i := 1; i < len(f) && i <= 10; i++ {
			v[i-1], _ = strconv.ParseUint(f[i], 10, 64)
		}
		// guest and guest_nice are already inside user and nice
		total := v[0] + v[1] + v[2] + v[3] + v[4] + v[5] + v[6] + v[7]
		t := cpuTimes{busy: total - v[3] - v[4], total: total}
		if f[0] == "cpu" {
			all, ok = t, true
			continue
		}
		if n, err := strconv.Atoi(strings.TrimPrefix(f[0], "cpu")); err == nil {
			cores[n] = t
		}
	}
	return all, cores, ok
}

// pctBetween is the utilisation in % between two readings; nil when no time passed or a counter went backwards.
func pctBetween(prev, cur cpuTimes) *float64 {
	if cur.total <= prev.total || cur.busy < prev.busy {
		return nil
	}
	v := round1(100 * float64(cur.busy-prev.busy) / float64(cur.total-prev.total))
	return &v
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// readLoadavg reads the three averages from /proc/loadavg.
func readLoadavg(path string) (l [3]float64, ok bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return l, false
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return l, false
	}
	for i := 0; i < 3; i++ {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			return l, false
		}
		l[i] = v
	}
	return l, true
}

// readMeminfo reads memory and swap in bytes. Memory needs MemTotal and MemAvailable (kernel 3.14 and later); without them it is nil.
func readMeminfo(path string) (mem, swap *PubMem) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, nil
	}
	kb := map[string]int64{}
	for _, line := range strings.Split(string(b), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if f := strings.Fields(rest); len(f) > 0 {
			if n, err := strconv.ParseInt(f[0], 10, 64); err == nil {
				kb[name] = n * 1024
			}
		}
	}
	build := func(total, free int64) *PubMem {
		if total <= 0 || free < 0 || free > total {
			return nil
		}
		used := total - free
		return &PubMem{Total: total, Available: free, Used: used, UsedPct: round1(100 * float64(used) / float64(total))}
	}
	if total, ok := kb["MemTotal"]; ok {
		if avail, ok := kb["MemAvailable"]; ok {
			mem = build(total, avail)
		}
	}
	if total := kb["SwapTotal"]; total > 0 {
		swap = build(total, kb["SwapFree"])
	}
	return mem, swap
}

// readCPUMHz is the current frequency of logical CPU n in MHz; nil when cpufreq does not report it (a VM, a driver without it).
func readCPUMHz(cpuDir string, n int) *int {
	b, err := os.ReadFile(filepath.Join(cpuDir, "cpu"+strconv.Itoa(n), "cpufreq", "scaling_cur_freq"))
	if err != nil {
		return nil
	}
	khz, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || khz <= 0 {
		return nil
	}
	mhz := (khz + 500) / 1000
	return &mhz
}

// system makes the load block of a state. The utilisations compare /proc/stat with the reading of the last call, like the network rates.
func (c *collector) system() *PubSystem {
	all, cores, ok := readCPUStat(procStat)
	s := &PubSystem{Cores: []PubCore{}}
	if ok {
		if c.prevStat != nil {
			s.CPUPct = pctBetween(c.prevStat.all, all)
		}
		idx := make([]int, 0, len(cores))
		for n := range cores {
			idx = append(idx, n)
		}
		sort.Ints(idx)
		mhzSum, mhzN := 0, 0
		for _, n := range idx {
			core := PubCore{MHz: readCPUMHz(filepath.Join(sysDir, "devices", "system", "cpu"), n)}
			if c.prevStat != nil {
				if p, had := c.prevStat.cores[n]; had {
					core.Pct = pctBetween(p, cores[n])
				}
			}
			if core.MHz != nil {
				mhzSum += *core.MHz
				mhzN++
			}
			s.Cores = append(s.Cores, core)
		}
		if mhzN > 0 {
			mean := (mhzSum + mhzN/2) / mhzN
			s.MHz = &mean
		}
		c.prevStat = &statReading{all: all, cores: cores}
	}
	s.Load, _ = readLoadavg(procLoadavg)
	s.Mem, s.Swap = readMeminfo(procMeminfo)
	return s
}

// statReading is what the utilisations are measured against at the next state.
type statReading struct {
	all   cpuTimes
	cores map[int]cpuTimes
}
