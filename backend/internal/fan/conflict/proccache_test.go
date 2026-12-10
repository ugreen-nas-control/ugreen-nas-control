package conflict

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const rival = "/usr/bin/ugreen-leds\x00"

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// proc makes /proc/<pid> with a cmdline; born is what the kernel's creation time of the pid directory is.
func proc(t *testing.T, r Roots, pid int, cmdline string, born time.Time) {
	t.Helper()
	write(t, filepath.Join(r.Proc, fmt.Sprint(pid), "cmdline"), cmdline)
	if err := os.Chtimes(filepath.Join(r.Proc, fmt.Sprint(pid)), born, born); err != nil {
		t.Fatal(err)
	}
}

func cached(t *testing.T) Roots {
	r := roots(t)
	r.Cache = &ProcCache{}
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
	proc(t, r, 2, "", epoch)
	for i := 0; i < 2; i++ {
		if got := r.Running(); len(got) != 0 {
			t.Fatalf("scan %d: %v", i, got)
		}
	}
	// Not read any more: a cmdline that appears behind the cache's back is not seen while the directory is the same.
	proc(t, r, 2, rival, epoch)
	if got := r.Running(); len(got) != 0 {
		t.Fatalf("confirmed kernel thread was read again: %v", got)
	}
}

func TestEmptyCmdlineIsReadTwiceBeforeItIsTrusted(t *testing.T) {
	r := cached(t)
	proc(t, r, 20, "", epoch) // a process in the middle of exec can read empty once
	r.Running()
	proc(t, r, 20, rival, epoch)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 20 {
		t.Fatalf("rival after one empty read: %v", got)
	}
}

func TestRivalOnNewPidIsFoundNextCall(t *testing.T) {
	r := cached(t)
	proc(t, r, 2, "", epoch)
	proc(t, r, 3, "", epoch)
	r.Running()
	r.Running()
	proc(t, r, 4000, rival, epoch.Add(time.Hour))
	if got := pids(r.Running()); len(got) != 1 || got[0] != 4000 {
		t.Fatalf("got %v", got)
	}
}

func TestVanishedPidIsPrunedAndReusedPidWithRivalIsFound(t *testing.T) {
	r := cached(t)
	proc(t, r, 77, "", epoch)
	r.Running()
	r.Running() // confirmed
	if err := os.RemoveAll(filepath.Join(r.Proc, "77")); err != nil {
		t.Fatal(err)
	}
	r.Running()
	if _, ok := r.Cache.idle[77]; ok {
		t.Fatal("entry of a vanished pid kept")
	}
	// Reused with the very same directory time: still found, because nothing is remembered about it.
	proc(t, r, 77, rival, epoch)
	if got := pids(r.Running()); len(got) != 1 || got[0] != 77 {
		t.Fatalf("got %v", got)
	}
}

func TestReusedPidWithinOneScanIsFoundByItsNewDirectoryTime(t *testing.T) {
	r := cached(t)
	proc(t, r, 88, "", epoch)
	r.Running()
	r.Running() // confirmed
	// The kernel thread exits and a rival takes the pid between two scans: the pid never left the listing.
	proc(t, r, 88, rival, epoch.Add(2*time.Second))
	if got := pids(r.Running()); len(got) != 1 || got[0] != 88 {
		t.Fatalf("got %v", got)
	}
}

func TestOneShotRootsKeepNoState(t *testing.T) {
	r := roots(t) // no Cache
	proc(t, r, 2, "", epoch)
	r.Running()
	proc(t, r, 2, rival, epoch)
	if got := r.Running(); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
}

func fakeProc(b testing.TB, kernel, user int) Roots {
	d := b.TempDir()
	r := Roots{Proc: d, Self: 1, Cache: nil}
	for i := 2; i < 2+kernel+user; i++ {
		dir := filepath.Join(d, fmt.Sprint(i))
		os.MkdirAll(dir, 0o755)
		cmd := ""
		if i >= 2+kernel {
			cmd = "/usr/sbin/sshd\x00-D\x00"
		}
		os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmd), 0o644)
		os.Chtimes(dir, epoch, epoch)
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
