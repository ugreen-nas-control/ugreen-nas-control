package ledctl

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestUnassignedStandbySources(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"1\"\n[dev2]\ndevice=\"sdc\"\nspundown=\"1\"\n[dev3]\ndevice=\"sdd\"\nspundown=\"0\"\n[dev4]\ndevice=\"sde\"\nspundown=\"bad\"\n[dev5]\ndevice=\"sdf\"\nspundown=\"1\n[dev6]\nspundown=\"1\"\n")
	r.c.disksLoad()
	for dev, want := range map[string]bool{"sda": false, "sdc": true, "sdd": false, "sde": false, "sdf": false, "missing": false} {
		if got := r.c.diskStandby(dev); got != want {
			t.Errorf("%s standby = %t, want %t", dev, got, want)
		}
	}
	r.write("devs.ini", "[dev2]\ndevice=\"sdc\"\nspundown=\"0\"\n")
	r.c.disksLoad()
	if r.c.diskStandby("sdc") {
		t.Fatal("wake did not clear standby")
	}
	if err := os.Remove(filepath.Join(r.dir, "devs.ini")); err != nil {
		t.Fatal(err)
	}
	r.c.disksLoad()
	if r.c.diskStandby("sdc") {
		t.Fatal("missing file kept stale standby")
	}
	if err := os.Remove(filepath.Join(r.dir, "disks.ini")); err != nil {
		t.Fatal(err)
	}
	r.write("devs.ini", "[dev2]\ndevice=\"sdc\"\nspundown=\"1\"\n")
	r.c.disksLoad()
	if !r.c.diskStandby("sdc") {
		t.Fatal("missing disks.ini blocked unassigned state")
	}
}

func TestUnassignedStandbyLEDAndBays(t *testing.T) {
	for _, mode := range []string{"dim", "off", "pulse", "normal"} {
		t.Run(mode, func(t *testing.T) {
			r := newRig(t, "DXP2800")
			writeSystem(r)
			r.write("disks.ini", "")
			r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"1\"\n")
			r.config(fmt.Sprintf("disk1_color=\"1 2 3\"\nstandby_mode=%q\nstandby_level=\"20\"\n", mode))
			stop, clock := startDaemon(t, r)
			look, brightness := "on", "255"
			switch mode {
			case "dim":
				brightness = "51"
			case "off":
				look = "off"
			case "pulse":
				look = "breath"
			}
			waitFor(t, r, "unassigned standby", func() bool {
				s := r.chip.get("disk1")
				// The fake controller starts at "on" and 255, the same state as normal standby.
				return countCalls(r.chip.callList(), "set disk1 "+look) > 0 &&
					s[0] == look && (mode == "off" || s[1] == brightness)
			})
			settle(t, r, clock)
			before := countCalls(r.chip.callList(), "set disk1 ")
			settle(t, r, clock)
			if after := countCalls(r.chip.callList(), "set disk1 "); after != before {
				t.Error("unchanged standby rewrote the bay LED")
			}
			r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"0\"\n")
			waitFor(t, r, "unassigned awake", func() bool { s := r.chip.get("disk1"); return s[0] == "on" && s[1] == "255" })
			if rc := stop(); rc != 0 {
				t.Fatalf("stop: %d", rc)
			}
			r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"1\"\n")
			r.out.Reset()
			r.c.baysJSON()
			var bays []struct {
				Standby bool   `json:"standby"`
				Slot    string `json:"slot"`
			}
			if err := json.Unmarshal(r.out.Bytes(), &bays); err != nil {
				t.Fatal(err)
			}
			if len(bays) != 2 || !bays[0].Standby || bays[0].Slot != "" {
				t.Fatalf("bays = %+v", bays)
			}
			if r.run.called("hdparm") || r.run.called("smartctl") {
				t.Fatal("queried a drive")
			}
		})
	}
}

// A drive in a bay without an array or pool slot gets its temperature from devs.ini, like its standby state.
func TestUnassignedTemperatureInBays(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.write("disks.ini", "")
	r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"0\"\ntemp=\"33\"\n[dev2]\ndevice=\"sdb\"\nspundown=\"1\"\ntemp=\"*\"\n")
	read := func() []struct {
		Device  string `json:"device"`
		Standby bool   `json:"standby"`
		Temp    *int   `json:"temp"`
	} {
		r.out.Reset()
		r.c.baysJSON()
		var bays []struct {
			Device  string `json:"device"`
			Standby bool   `json:"standby"`
			Temp    *int   `json:"temp"`
		}
		if err := json.Unmarshal(r.out.Bytes(), &bays); err != nil {
			t.Fatal(err)
		}
		return bays
	}
	bays := read()
	if len(bays) != 2 || bays[0].Temp == nil || *bays[0].Temp != 33 || bays[0].Standby {
		t.Fatalf("awake unassigned drive: %+v", bays)
	}
	if bays[1].Temp != nil || !bays[1].Standby {
		t.Fatalf("a spun-down drive has no temperature: %+v", bays[1])
	}
	r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"0\"\ntemp=\"999\"\n")
	if bays = read(); bays[0].Temp != nil {
		t.Errorf("an implausible number is not a temperature: %+v", bays[0])
	}
	r.write("devs.ini", "[dev1]\ndevice=\"sda\"\nspundown=\"0\"\n")
	if bays = read(); bays[0].Temp != nil {
		t.Errorf("no temp field: %+v", bays[0])
	}
}
