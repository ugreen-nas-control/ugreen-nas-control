package ledctl

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDXP6800PlusBayDevices(t *testing.T) {
	r := newRig(t, "DXP6800 Plus")
	addSATA := func(pci, id string, first, n int, firstDisk rune) {
		t.Helper()
		r.write("sys/pci/"+pci+"/vendor", id+"\n")
		r.write("sys/pci/"+pci+"/device", "0x1164\n")
		for i := range n {
			ata := fmt.Sprintf("ata%d", first+i)
			dir := "sys/devices/pci0000:00/" + pci + "/" + ata
			r.write(dir+"/ata_port/"+ata+"/port_no", fmt.Sprintf("%d\n", i+1))
			if err := os.Symlink(filepath.Join(r.dir, dir, "ata_port", ata), filepath.Join(r.env.SysATA, ata)); err != nil {
				t.Fatal(err)
			}
			disk := filepath.Join(r.env.SysBlock, fmt.Sprintf("sd%c", firstDisk+rune(i)))
			if err := os.MkdirAll(disk, 0o755); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(r.dir, dir, "host0", "target0:0:0", "0:0:0:0")
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filepath.Join(disk, "device")); err != nil {
				t.Fatal(err)
			}
		}
	}
	addSATA("0000:00:17.0", "0x8086", 1, 2, 'b')
	addSATA("0000:0a:00.0", "0x1022", 3, 4, 'h')
	addSATA("0000:0f:00.0", "0x1b21", 9, 4, 'd')
	r.c.devpathsRefresh()

	devices := func() []string {
		var got []string
		for bay := 1; bay <= 6; bay++ {
			got = append(got, r.c.bayDevice(bay))
		}
		return got
	}
	if got, want := devices(), []string{"sdd", "sde", "sdf", "sdg", "sdb", "sdc"}; !slices.Equal(got, want) {
		t.Errorf("bay devices = %q, want %q", got, want)
	}

	// If another ASM1164 is installed, firmware provides no way to choose
	// between them. The Intel controller still maps to the last two bays.
	addSATA("0000:10:00.0", "0x1b21", 13, 4, 'l')
	r.c.bayPorts = nil // topology is rediscovered on daemon restart
	r.c.devpathsRefresh()
	if got, want := devices(), []string{"", "", "", "", "sdb", "sdc"}; !slices.Equal(got, want) {
		t.Errorf("bay devices with two ASM1164 controllers = %q, want %q", got, want)
	}
	r.write("sys/block/sdd/dev", "8:48\n")
	r.write("udev/b8:48", "E:ID_SERIAL_SHORT=known-disk\n")
	r.c.cfg = map[string]string{"bay1_serial": "known-disk"}
	if got := r.c.bayDevice(1); got != "sdd" {
		t.Errorf("explicit serial for unmapped bay picks %q, want sdd", got)
	}
}
