package ledctl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// settle backdates a file so its timestamp is trusted (a file written a moment ago is always re-read).
func (r *rig) settle(rel string) {
	r.t.Helper()
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(r.dir, rel), old, old); err != nil {
		r.t.Fatal(err)
	}
}

// rewrite changes the content in place, as `echo > file` does: same inode.
func (r *rig) rewrite(rel, content string, mod time.Time) {
	r.t.Helper()
	path := filepath.Join(r.dir, rel)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		r.t.Fatal(err)
	}
}

const smartHdr = "ID# ATTRIBUTE_NAME FLAG VALUE WORST THRESH TYPE UPDATED WHEN_FAILED RAW_VALUE\n"

func smartFile(realloc string) string {
	return smartHdr + "  5 Reallocated_Sector_Ct 0x0033 100 100 010 Pre-fail Always - " + realloc + "\n"
}

func TestSmartNowReadsAgainOnlyWhenTheFileChanged(t *testing.T) {
	r := newRig(t, "DXP4800")
	const want0 = "5=0 187=0 197=0 198=0 failed=0 errors=0"
	r.write("smart/disk1", smartFile("0"))
	r.settle("smart/disk1")
	if got := r.c.smartNow("disk1", "0"); got != want0 {
		t.Fatalf("first read %q", got)
	}

	// Unchanged: the cached values answer, even though the content on disk is not parsed again.
	e := r.c.smartCache[filepath.Join(r.env.SmartDir, "disk1")]
	e.val[0] = 99
	r.c.smartCache[filepath.Join(r.env.SmartDir, "disk1")] = e
	if got := r.c.smartNow("disk1", "3"); got != "5=99 187=0 197=0 198=0 failed=0 errors=3" {
		t.Fatalf("unchanged file was read again: %q", got)
	}

	// Rewritten in place with a new size: read again.
	old := time.Now().Add(-time.Hour)
	r.rewrite("smart/disk1", smartFile("12"), old.Add(time.Minute))
	if got := r.c.smartNow("disk1", "0"); got != "5=12 187=0 197=0 198=0 failed=0 errors=0" {
		t.Fatalf("changed file: %q", got)
	}
	// Same size, new mtime: read again.
	r.rewrite("smart/disk1", smartFile("34"), old.Add(2*time.Minute))
	if got := r.c.smartNow("disk1", "0"); got != "5=34 187=0 197=0 198=0 failed=0 errors=0" {
		t.Fatalf("new mtime: %q", got)
	}
	// Replaced by a rename with the same size and mtime: the inode differs.
	r.write("smart/disk1", smartFile("56"))
	r.rewrite("smart/disk1", smartFile("56"), old.Add(2*time.Minute))
	if got := r.c.smartNow("disk1", "0"); got != "5=56 187=0 197=0 198=0 failed=0 errors=0" {
		t.Fatalf("replaced file: %q", got)
	}
	// Gone: the unreadable answer, and back again later.
	if err := os.Remove(filepath.Join(r.dir, "smart/disk1")); err != nil {
		t.Fatal(err)
	}
	if got := r.c.smartNow("disk1", "0"); got != want0 {
		t.Fatalf("removed file: %q", got)
	}
	r.write("smart/disk1", smartFile("7"))
	if got := r.c.smartNow("disk1", "0"); got != "5=7 187=0 197=0 198=0 failed=0 errors=0" {
		t.Fatalf("file back: %q", got)
	}
}

func TestSmartNowDoesNotTrustAFreshFile(t *testing.T) {
	r := newRig(t, "DXP4800")
	r.write("smart/disk1", smartFile("1"))
	_ = r.c.smartNow("disk1", "0")
	// Written again within the timestamp granularity, same size, same inode: must still be seen.
	path := filepath.Join(r.dir, "smart/disk1")
	fi, _ := os.Stat(path)
	if err := os.WriteFile(path, []byte(smartFile("2")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := r.c.smartNow("disk1", "0"); !strings.HasPrefix(got, "5=2 ") {
		t.Fatalf("fresh file served from the cache: %q", got)
	}
}

func TestCfgLoadReadsAgainOnlyWhenTheFileChanged(t *testing.T) {
	r := newRig(t, "DXP4800")
	r.write("leds.cfg", "smart_color=\"1 2 3\"\n")
	r.settle("leds.cfg")
	r.c.cfgLoad()
	if r.c.cfg["smart_color"] != "1 2 3" {
		t.Fatalf("cfg %v", r.c.cfg)
	}

	// Unchanged: not parsed again (a value planted in memory survives).
	r.c.cfg["planted"] = "x"
	r.c.cfgLoad()
	if r.c.cfg["planted"] != "x" {
		t.Fatal("unchanged settings were parsed again")
	}

	old := time.Now().Add(-time.Hour)
	r.rewrite("leds.cfg", "smart_color=\"1 2 33\"\n", old.Add(time.Minute)) // size and mtime
	r.c.cfgLoad()
	if r.c.cfg["smart_color"] != "1 2 33" || r.c.cfg["planted"] != "" {
		t.Fatalf("changed file: %v", r.c.cfg)
	}
	r.rewrite("leds.cfg", "smart_color=\"1 2 44\"\n", old.Add(2*time.Minute)) // mtime only
	r.c.cfgLoad()
	if r.c.cfg["smart_color"] != "1 2 44" {
		t.Fatalf("new mtime: %v", r.c.cfg)
	}
	r.write("leds.cfg", "smart_color=\"1 2 55\"\n") // replaced, same size
	r.rewrite("leds.cfg", "smart_color=\"1 2 55\"\n", old.Add(2*time.Minute))
	r.c.cfgLoad()
	if r.c.cfg["smart_color"] != "1 2 55" {
		t.Fatalf("replaced file: %v", r.c.cfg)
	}
	if err := os.Remove(filepath.Join(r.dir, "leds.cfg")); err != nil {
		t.Fatal(err)
	}
	r.c.cfgLoad()
	if len(r.c.cfg) != 0 {
		t.Fatalf("removed file: %v", r.c.cfg)
	}
}

func TestDevpathsRefreshListsAgainOnlyWhenTheDirectoryChanged(t *testing.T) {
	r := newRig(t, "DXP4800")
	if err := os.MkdirAll(filepath.Join(r.dir, "sys/block/sda"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.settle("sys/block")
	clock := time.Unix(1000, 0)
	r.c.Now = func() time.Time { return clock }
	r.c.devpathsRefresh()
	if got := strings.Join(r.c.devList, ","); got != "sda" {
		t.Fatalf("devList %q", got)
	}

	// A disk appears; the directory timestamp moves, whatever else stays.
	if err := os.MkdirAll(filepath.Join(r.dir, "sys/block/sdb"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.c.devpathsRefresh()
	if got := strings.Join(r.c.devList, ","); got != "sda,sdb" {
		t.Fatalf("new disk: %q", got)
	}

	// Settled and unchanged: the list is not rebuilt.
	r.settle("sys/block")
	r.c.devpathsRefresh() // stamps the settled directory
	r.c.devList = []string{"planted"}
	r.c.devpathsRefresh()
	if got := strings.Join(r.c.devList, ","); got != "planted" {
		t.Fatalf("unchanged directory was listed again: %q", got)
	}
	// After a minute the paths are resolved again anyway.
	clock = clock.Add(61 * time.Second)
	r.c.devpathsRefresh()
	if got := strings.Join(r.c.devList, ","); got != "sda,sdb" {
		t.Fatalf("after a minute: %q", got)
	}
}

// vfat keeps 2 s and an in-place rewrite keeps the inode: a same-size save in that window must not hide behind the stamp.
func TestCfgLoadSeesSameSizeRewriteWithinTwoSeconds(t *testing.T) {
	r := newRig(t, "DXP4800")
	r.write("leds.cfg", "sync_enabled=\"1\"\n")
	r.c.cfgLoad()
	path := filepath.Join(r.dir, "leds.cfg")
	fi, _ := os.Stat(path)
	if err := os.WriteFile(path, []byte("sync_enabled=\"0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, fi.ModTime(), fi.ModTime()); err != nil {
		t.Fatal(err)
	}
	r.c.cfgLoad()
	if r.c.cfg["sync_enabled"] != "0" {
		t.Fatalf("same-size rewrite not seen: %v", r.c.cfg)
	}
}

func TestCfgLoadReadsAgainAfterAMinute(t *testing.T) {
	r := newRig(t, "DXP4800")
	clock := time.Unix(1000, 0)
	r.c.Now = func() time.Time { return clock }
	r.write("leds.cfg", "sync_enabled=\"1\"\n")
	r.settle("leds.cfg")
	r.c.cfgLoad()
	// Rewritten in place with the same size, mtime and inode: only the periodic read finds it.
	fi, _ := os.Stat(filepath.Join(r.dir, "leds.cfg"))
	r.rewrite("leds.cfg", "sync_enabled=\"0\"\n", fi.ModTime())
	clock = clock.Add(59 * time.Second)
	r.c.cfgLoad()
	if r.c.cfg["sync_enabled"] != "1" {
		t.Fatal("read again too early")
	}
	clock = clock.Add(2 * time.Second)
	r.c.cfgLoad()
	if r.c.cfg["sync_enabled"] != "0" {
		t.Fatal("no forced re-read after a minute")
	}
}
