package conflict

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const rival = "/usr/bin/ugreen-leds\x00"

// proc makes /proc/<pid> with a cmdline.
func proc(t *testing.T, r Roots, pid int, cmdline string) {
	t.Helper()
	write(t, filepath.Join(r.Proc, fmt.Sprint(pid), "cmdline"), cmdline)
}

// lastpid sets the 5th field of /proc/loadavg.
func lastpid(t *testing.T, r Roots, n int) {
	t.Helper()
	write(t, filepath.Join(r.Proc, "loadavg"), fmt.Sprintf("0.10 0.20 0.30 1/400 %d\n", n))
}

func cached(t *testing.T) Roots {
	r := roots(t)
	r.Cache = &ProcCache{}
	lastpid(t, r, 1000)
	return r
}

func pids(ps []Process) (out []int) {
	for _, p := range ps {
		out = append(out, p.PID)
	}
	return out
}

func TestKernelThreadsSkippedAfterTheyAreConfirmed(t *testing.T) {
	r := cached(t)
	proc(t, r, 2, "")
	for i := 0; i < 2; i++ {
		if got := r.Running(); len(got) != 0 {
			t.Fatalf("scan %d: %v", i, got)
		}
	}
	// Not read any more: a cmdline that appears behind the cache's back is not seen while the counter did not wrap.
	proc(t, r, 2, rival)
	if got := r.Running(); len(got) != 0 {
		t.Fatalf("confirmed kernel thread was read again: %v", got)
	}
}

func TestEmptyCmdlineIsReadTwiceBeforeItIsTrusted(t *testing.T) {
	r := cached(t)
	proc(t, r, 20, "") // a process in the middle of exec can read empty once
	r.Running()
	proc(t, r, 20, rival)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 20 {
		t.Fatalf("rival after one empty read: %v", got)
	}
}

func TestRivalOnNewPidIsFoundNextCall(t *testing.T) {
	r := cached(t)
	proc(t, r, 2, "")
	proc(t, r, 3, "")
	r.Running()
	r.Running()
	proc(t, r, 4000, rival)
	lastpid(t, r, 4000)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 4000 {
		t.Fatalf("got %v", got)
	}
}

func TestVanishedPidIsPruned(t *testing.T) {
	r := cached(t)
	proc(t, r, 77, "")
	r.Running()
	r.Running() // confirmed
	if err := os.RemoveAll(filepath.Join(r.Proc, "77")); err != nil {
		t.Fatal(err)
	}
	r.Running()
	if _, ok := r.Cache.idle[77]; ok {
		t.Fatal("entry of a vanished pid kept")
	}
	// Same pid again without a wrap in between: nothing is remembered about it.
	proc(t, r, 77, rival)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 77 {
		t.Fatalf("got %v", got)
	}
}

func TestPidWrapDropsTheCache(t *testing.T) {
	r := cached(t)
	proc(t, r, 88, "")
	r.Running()
	r.Running() // confirmed
	// The kernel thread exits, the counter wraps and a rival takes the pid between two scans.
	proc(t, r, 88, rival)
	lastpid(t, r, 999)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 88 {
		t.Fatalf("got %v", got)
	}
}

func TestUnreadableLoadavgReadsEveryPid(t *testing.T) {
	r := cached(t)
	proc(t, r, 2, "")
	r.Running()
	r.Running() // confirmed
	if err := os.Remove(filepath.Join(r.Proc, "loadavg")); err != nil {
		t.Fatal(err)
	}
	proc(t, r, 2, rival)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 2 {
		t.Fatalf("got %v", got)
	}
	// Nothing is trusted from the blind scan once loadavg is back.
	proc(t, r, 2, "")
	lastpid(t, r, 1000)
	r.Running()
	proc(t, r, 2, rival)
	if got := pids(r.Running()); len(got) != 1 {
		t.Fatalf("pid trusted after a scan without loadavg: %v", got)
	}
}

func TestOneShotRootsKeepNoState(t *testing.T) {
	r := roots(t) // no Cache
	proc(t, r, 2, "")
	r.Running()
	proc(t, r, 2, rival)
	if got := r.Running(); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func TestProgram(t *testing.T) {
	long := "/bin/bash\x00" + strings.Repeat("-x\x00", 3000) + "ugreen-leds\x00"
	for cmd, want := range map[string]string{
		"":                                  "",
		"/usr/bin/ugreen-leds\x00":          "ugreen-leds",
		"ugreen-leds":                       "ugreen-leds",
		"/bin/bash\x00-e\x00/x/autofan\x00": "autofan",
		"/bin/sh\x00-c\x00":                 "sh",
		"/usr/bin/tail\x00-f\x00autofan":    "tail",
		"/usr/bin/foo/\x00":                 "foo",
		long:                                "bash", // the script is beyond what is read
	} {
		b := []byte(cmd)
		if len(b) > cmdlineMax {
			b = b[:cmdlineMax]
		}
		if got := string(program(b)); got != want {
			t.Errorf("%.30q: %q, want %q", cmd, got, want)
		}
	}
}

func fakeProc(b testing.TB, kernel, user int) Roots {
	d := b.TempDir()
	r := Roots{Proc: d, Self: 1, Cache: nil}
	os.WriteFile(filepath.Join(d, "loadavg"), []byte("0.10 0.20 0.30 1/400 9999\n"), 0o644)
	for i := 2; i < 2+kernel+user; i++ {
		dir := filepath.Join(d, fmt.Sprint(i))
		os.MkdirAll(dir, 0o755)
		cmd := ""
		if i >= 2+kernel {
			cmd = "/usr/sbin/sshd\x00-D\x00"
		}
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmd), 0o644)
	}
	return r
}

func BenchmarkRunning(b *testing.B) {
	for _, withCache := range []bool{false, true} {
		b.Run(fmt.Sprintf("cache=%v", withCache), func(b *testing.B) {
			r := fakeProc(b, 300, 100)
			if withCache {
				r.Cache = &ProcCache{}
				r.Running()
				r.Running()
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				r.Running()
			}
		})
	}
}

func TestCmdlineBounds(t *testing.T) {
	r := cached(t)
	long := "/bin/bash\x00" + strings.Repeat("-", cmdlineMax) + "\x00ugreen-leds\x00"
	proc(t, r, 40, long)
	proc(t, r, 41, rival+strings.Repeat("x", cmdlineMax))
	proc(t, r, 42, "ug-fand")
	if got := pids(r.Running()); len(got) != 2 || got[0] != 42 || got[1] != 41 {
		t.Fatalf("rival after truncation: %v", got)
	}
}

func BenchmarkFanOwners(b *testing.B) {
	r := roots(b)
	r.Proc = fakeProc(b, 300, 100).Proc
	r.Cache = &ProcCache{}
	write(b, r.ProcModules, strings.Repeat("dummy 456 1 - Live 0x0\n", 120))
	for i := range 10 {
		write(b, filepath.Join(r.Hwmon, fmt.Sprintf("hwmon%d", i), "name"), "nvme\n")
	}
	r.Running()
	r.Running()
	for _, check := range []struct {
		name   string
		detect func() []Conflict
	}{{"full", r.Detect}, {"daemon", r.FanOwners}} {
		b.Run(check.name, func(b *testing.B) {
			for b.Loop() {
				found := check.detect()
				if len(Blocking(found, Fan)) != 0 || Present(found, Watchdog) {
					b.Fatal(found)
				}
			}
		})
	}
}
