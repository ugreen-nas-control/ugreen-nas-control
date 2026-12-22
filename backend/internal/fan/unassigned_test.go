package fan

import (
	"os"
	"path/filepath"
	"testing"
)

func writeDevs(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "devs.ini")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old := devsINI
	devsINI = path
	t.Cleanup(func() { devsINI = old })
}

func TestReadUnassigned(t *testing.T) {
	writeDevs(t, "[\"dev1\"]\ndevice=\"sdd\"\nid=\"WDC_WD40EFRX_A\"\ntemp=\"33\"\nspundown=\"0\"\nrotational=\"1\"\n"+
		"[\"dev2\"]\ndevice=\"sdf\"\ntemp=\"31\"\nspundown=\"1\"\n"+ // asleep: its temperature is not trusted
		"[\"dev3\"]\ndevice=\"sdc\"\ntemp=\"40\"\n"+ // already in disks.ini
		"[\"dev4\"]\ndevice=\"nvme5n1\"\ntemp=\"50\"\n"+
		"[\"dev5\"]\ndevice=\"sdg\"\ntemp=\"*\"\nrotational=\"0\"\n"+
		"[\"dev6\"]\ntemp=\"30\"\n")
	got := readUnassigned(devsINI, []Disk{{Name: "disk1", Device: "sdc"}})
	if len(got) != 3 {
		t.Fatalf("want dev1, dev2, dev5: %+v", got)
	}
	if d := got[0]; d.Name != "dev1" || d.Device != "sdd" || d.Temp == nil || *d.Temp != 33 || d.Standby || !d.HDD || d.ID != "WDC_WD40EFRX_A" {
		t.Errorf("dev1 %+v", d)
	}
	if d := got[1]; d.Name != "dev2" || !d.Standby || d.Temp != nil {
		t.Errorf("dev2 asleep has no reading: %+v", d)
	}
	if d := got[2]; d.Temp != nil || d.HDD {
		t.Errorf("dev5: no number, an SSD: %+v", d)
	}
	if readUnassigned(filepath.Join(t.TempDir(), "missing.ini"), nil) != nil {
		t.Error("no file, no drives")
	}
}

// An input without names never reads an unassigned drive; naming it (disk_max:dev1) does.
func TestUnassignedOnlyByName(t *testing.T) {
	t33, t41 := 33, 41
	s := Sensors{
		Disks:      []Disk{{Name: "disk1", Device: "sdc", Temp: &t41}},
		Unassigned: []Disk{{Name: "dev1", Device: "sdd", Temp: &t33}},
	}
	if got := diskTemps(s, nil, nil); len(got) != 1 || got[0] != 41 {
		t.Errorf("no names: array and cache drives only: %v", got)
	}
	if got := diskTemps(s, []string{"dev1"}, nil); len(got) != 1 || got[0] != 33 {
		t.Errorf("named: %v", got)
	}
	if got := diskTemps(s, []string{"disk1", "dev1"}, nil); len(got) != 2 {
		t.Errorf("both named: %v", got)
	}
	if got := hottestDisk(s, nil, nil); got != "disk1" {
		t.Errorf("auto input ignores the unassigned drive: %q", got)
	}
	if got := hottestDisk(s, nil, []string{"dev1"}); got != "dev1" {
		t.Errorf("hottestDisk by name: %q", got)
	}
	if got := diskTemps(s, []string{"dev1"}, map[string]bool{"dev1": true}); len(got) != 0 {
		t.Errorf("an ignored drive stays ignored: %v", got)
	}
	// asleep: no reading only because it sleeps
	asleep := Sensors{Unassigned: []Disk{{Name: "dev1", Device: "sdd", Standby: true}}}
	if !spunDown(InputSpec{Kind: "disk_max", Disks: []string{"dev1"}}, asleep, nil) {
		t.Error("a named unassigned drive in standby is spun down, not a fault")
	}
	if spunDown(InputSpec{Kind: "disk_max"}, asleep, nil) {
		t.Error("without names the unassigned drive does not count")
	}
}

func TestUnassignedDriveShowsInItsBay(t *testing.T) {
	fakeSys(t)
	writeDevs(t, "[\"dev1\"]\ndevice=\"sdd\"\nid=\"WDC_WD40EFRX_A\"\ntemp=\"33\"\nspundown=\"0\"\nrotational=\"1\"\n"+
		"[\"dev2\"]\ndevice=\"sdf\"\nspundown=\"1\"\nrotational=\"1\"\n")
	hw := ReadHardware()
	// bay 2 is sdd, bay 4 is sdf (bay 1..6 = sdc, sdd, sde, sdf, sda, sdb)
	if b := hw.Bays[1]; b.Device != "sdd" || b.Temp == nil || *b.Temp != 33 || b.Standby || b.Role != "dev1" || b.ID != "WDC_WD40EFRX_A" {
		t.Errorf("bay 2 %+v", b)
	}
	if b := hw.Bays[3]; b.Device != "sdf" || b.Temp != nil || !b.Standby {
		t.Errorf("bay 4 %+v", b)
	}
	if b := hw.Bays[0]; b.Role != "disk1" || b.Temp == nil || *b.Temp != 36 {
		t.Errorf("an array drive is unchanged: %+v", b)
	}
}
