package ledctl

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control/internal/led/chip"
)

// tickClock is the daemon's clock under the test's control. It stands still until advance() and counts its reads: the
// daemon reads it once per 5 s round (device table) and once per tick while it waits out a rejected controller, so
// the count is the daemon's heartbeat.
type tickClock struct {
	mu    sync.Mutex
	t     time.Time
	reads int
}

func (k *tickClock) now() time.Time {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.reads++
	return k.t
}

func (k *tickClock) advance(d time.Duration) {
	k.mu.Lock()
	k.t = k.t.Add(d)
	k.mu.Unlock()
}

func (k *tickClock) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.reads
}

// settle returns once the daemon has gone through a full pass that started after the call: the first heartbeat may
// belong to a pass that read its files before the test changed them, the second starts a fresh one, the third proves
// it ended. Replaces sleeping "long enough".
func settle(t *testing.T, r *rig, k *tickClock) {
	t.Helper()
	target := k.count() + 3
	waitFor(t, r, "daemon completes a pass", func() bool { return k.count() >= target })
}

// startDaemon runs the status daemon on a fast tick; stop() cancels it like a SIGTERM and returns its exit code.
func startDaemon(t *testing.T, r *rig) (stop func() int, clock *tickClock) {
	t.Helper()
	r.c.Tick = 2 * time.Millisecond
	clock = &tickClock{t: time.Unix(1_700_000_000, 0)}
	r.c.Now = clock.now

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan int, 1)
	var once sync.Once
	go func() { done <- r.c.daemonRun(ctx) }()

	stopFn := func() int {
		cancel()
		select {
		case rc := <-done:
			return rc
		case <-time.After(5 * time.Second):
			t.Error("daemon did not stop")
			return -1
		}
	}
	t.Cleanup(func() { once.Do(func() { stopFn() }) })

	return func() (rc int) {
		once.Do(func() { rc = stopFn() })
		return rc
	}, clock
}

func waitFor(t *testing.T, r *rig, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s\ncalls: %v", what, r.chip.callList())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func countCalls(calls []string, prefix string) (n int) {
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeRunner) logged(substr string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c, "logger ") && strings.Contains(c, substr) {
			n++
		}
	}
	return n
}

// The SUB2 board: the controller answers a detect but rejects every command. The daemon says so once, stops writing
// and asks again only at growing intervals; when the controller answers again it starts over. The clock is the
// test's: the intervals are asserted exactly, not sampled from wall time.
func TestDaemonBacksOffWhenControllerRejects(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.chip.setRC(chip.ExitRejected)
	r.c.RejectBackoff, r.c.RejectBackoffMax = 40*time.Millisecond, 80*time.Millisecond
	stop, clock := startDaemon(t, r)

	waitFor(t, r, "rejection logged", func() bool { return r.run.logged("rejects every read and write") == 1 })
	probes := func() int { return countCalls(r.chip.callList(), "probe") }
	sets := countCalls(r.chip.callList(), "set ")

	// Waits: 40 ms, then doubled to the 80 ms cap and held there. Each wait ends exactly at its interval: one tick
	// short of it nothing is asked, at it exactly one probe goes out.
	for i, wait := range []time.Duration{40, 80, 80} {
		wait *= time.Millisecond
		asked := probes()
		settle(t, r, clock) // the daemon has computed the next retry time and ticks towards it
		clock.advance(wait - time.Millisecond)
		settle(t, r, clock)
		if n := probes(); n != asked {
			t.Fatalf("wait %d: asked again %v early (%d probes, had %d)", i+1, time.Millisecond, n, asked)
		}
		clock.advance(time.Millisecond)
		waitFor(t, r, "asked again", func() bool { return probes() == asked+1 })
	}

	if n := r.run.logged("rejects every read and write"); n != 1 {
		t.Errorf("message logged %d times, want once", n)
	}
	if n := countCalls(r.chip.callList(), "set "); n != sets {
		t.Errorf("%d writes since the first rejection: %v", n-sets, r.chip.callList())
	}

	// The controller comes back: the LEDs are written again from scratch.
	settle(t, r, clock)
	r.chip.setRC(0)
	clock.advance(80 * time.Millisecond)
	waitFor(t, r, "resumed", func() bool {
		return r.run.logged("answers again") == 1 && countCalls(r.chip.callList(), "set disk1 ") > 0
	})

	if rc := stop(); rc != 0 {
		t.Errorf("rc = %d", rc)
	}
}

// iDX6011 Pro at night: LAN 2 is outside the daemon loop, so a controller that comes back must get its night
// brightness again (issue 324).
func TestDaemonReappliesLAN2NightAfterControllerReturns(t *testing.T) {
	r := newRig(t, "iDX6011 Pro")
	r.config("mode=\"status\"\nnight_enabled=\"1\"\nnight_action=\"dim\"\nnight_brightness=\"20\"\nnetdev2_brightness=\"204\"\n")
	r.c.Env.Now = "2300"
	writeSystem(r)
	r.chip.setRC(chip.ExitRejected)
	r.c.RejectBackoff, r.c.RejectBackoffMax = 40*time.Millisecond, 80*time.Millisecond
	stop, clock := startDaemon(t, r)
	waitFor(t, r, "rejection logged", func() bool { return r.run.logged("rejects every read and write") == 1 })

	// The controller lost its state while it was away.
	lost := r.chip.get("netdev2")
	lost[0], lost[1] = "on", "255"
	r.chip.set("netdev2", lost)
	settle(t, r, clock)
	r.chip.setRC(0)
	clock.advance(80 * time.Millisecond)
	waitFor(t, r, "LAN 2 dimmed again", func() bool {
		return r.run.logged("answers again") == 1 && r.chip.get("netdev2")[1] == "20"
	})
	if rc := stop(); rc != 0 {
		t.Errorf("rc = %d", rc)
	}
}

func TestStatusReportsLPSSController(t *testing.T) {
	r := newRig(t, "DXP2800")
	r.chip.probeBus = "/dev/mem#lpss"

	if rc := r.ctl("status"); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	for _, field := range []string{`"i2c_probe": "ok"`, `"i2c_bus": "/dev/mem#lpss"`} {
		if !strings.Contains(r.out.String(), field) {
			t.Errorf("status lacks %s:\n%s", field, r.out.String())
		}
	}
	if bus := catState(r.env.BusCache); bus != `"/dev/mem#lpss"` {
		t.Errorf("cached bus = %q", bus)
	}
}

// ugreen-led-ctl status names the state in one field next to i2c_probe, and asks the chip tool only once.
func TestStatusReportsRejectedController(t *testing.T) {
	r := newRig(t, "DXP2800")
	r.chip.setRC(chip.ExitRejected)

	if rc := r.ctl("status"); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	out := r.out.String()
	for _, want := range []string{`"i2c_probe": "rejected"`, `"i2c_error": "` + chip.RejectedMessage + `"`, `"i2c_bus": null`} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %s:\n%s", want, out)
		}
	}
	if n := countCalls(r.chip.callList(), "probe"); n != 1 {
		t.Errorf("probe asked %d times, want 1", n)
	}

	// A command passes the chip tool's exit code on.
	if rc := r.ctl("on", "power"); rc != chip.ExitRejected {
		t.Errorf("on power: rc = %d, want %d", rc, chip.ExitRejected)
	}
}

// One missed answer from the controller must not turn the list empty (the LED page greys out its controls on []).
func TestListRetriesMissedAnswer(t *testing.T) {
	r := newRig(t, "DXP2800")
	r.chip.failN = 2
	if rc := r.ctl("list"); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if out := r.out.String(); !strings.Contains(out, `"power"`) {
		t.Errorf("list = %q, want the LEDs", out)
	}

	r = newRig(t, "DXP2800")
	r.chip.failN = 3
	r.ctl("list")
	if out := strings.TrimSpace(r.out.String()); out != "[]" {
		t.Errorf("list after three misses = %q, want []", out)
	}
}

func diskINI(spundown, temp string) string {
	return fmt.Sprintf("[disk1]\nname=\"disk1\"\ndevice=\"sda\"\nstatus=\"DISK_OK\"\nspundown=%q\ntemp=%q\nid=\"X_1\"\n[disk2]\nname=\"disk2\"\ndevice=\"sdb\"\nstatus=\"DISK_DSBL\"\n", spundown, temp)
}

func TestStandbyPulsesRestartTogetherOnJoin(t *testing.T) {
	r := newRig(t, "DXP4800 Plus")
	writeSystem(r)
	r.config("standby_mode=\"pulse\"\n")
	writeDisks := func(secondStandby string) {
		r.write("disks.ini", fmt.Sprintf("[disk1]\nname=\"disk1\"\ndevice=\"sda\"\nstatus=\"DISK_OK\"\nspundown=\"1\"\n"+
			"[disk2]\nname=\"disk2\"\ndevice=\"sdb\"\nstatus=\"DISK_OK\"\nspundown=%q\n", secondStandby))
	}
	writeDisks("0")
	stop, clock := startDaemon(t, r)
	pulses := func(led string) int {
		return countCalls(r.chip.callList(), "set "+led+" breath 3000 3000")
	}
	waitFor(t, r, "first bay in standby", func() bool {
		return pulses("disk1") == 1 && countCalls(r.chip.callList(), "set disk2 on") == 1
	})

	writeDisks("1")
	waitFor(t, r, "both bays restart together", func() bool {
		return pulses("disk1") >= 2 && pulses("disk2") >= 1
	})
	settle(t, r, clock)
	if first, second := pulses("disk1"), pulses("disk2"); first != 2 || second != 1 {
		t.Errorf("unchanged standby: got %d and %d pulse starts, want 2 and 1", first, second)
	}

	writeDisks("0")
	waitFor(t, r, "second bay leaves standby", func() bool { return r.chip.get("disk2")[0] == "on" })
	if rc := stop(); rc != 0 {
		t.Fatalf("stop: %d", rc)
	}
	if got := pulses("disk1"); got != 2 {
		t.Errorf("leaving standby restarted the first bay, got %d pulse starts", got)
	}
}

// A disk that goes to standby, is read by SMART while down, wakes and sleeps again: the bay is dimmed while down,
// full while awake, never off, never stuck in the other look, and a SMART read alone does not write anything.
func TestStandbyTransitionsAroundSmartRead(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.config("disk1_color=\"1 2 3\"\nstandby_mode=\"dim\"\nstandby_level=\"20\"\n")
	stop, clock := startDaemon(t, r)

	look := func(mode, brightness string) func() bool {
		return func() bool { s := r.chip.get("disk1"); return s[0] == mode && s[1] == brightness && s[2] == "1" }
	}

	waitFor(t, r, "awake", look("on", "255"))

	r.write("disks.ini", diskINI("1", "*"))
	waitFor(t, r, "standby look", look("on", "51"))
	settle(t, r, clock) // the write sequence of that look is complete
	before := countCalls(r.chip.callList(), "set ")

	// Unraid reads SMART of the sleeping disk: new smart file, new temperature, still spun down.
	r.write("smart/disk1", "ID# ATTRIBUTE_NAME FLAG VALUE WORST THRESH TYPE UPDATED WHEN_FAILED RAW_VALUE\n  5 Reallocated_Sector_Ct 0x0033 100 100 010 Pre-fail Always - 0\n")
	r.write("disks.ini", diskINI("1", "31"))
	settle(t, r, clock) // the daemon has read both files and decided
	if after := countCalls(r.chip.callList(), "set "); after != before {
		t.Errorf("a SMART read of a sleeping disk wrote to the LED: %v", r.chip.callList()[before:after])
	}

	// It wakes: full look at once, no stale standby.
	r.write("disks.ini", diskINI("0", "32"))
	waitFor(t, r, "awake again", look("on", "255"))
	settle(t, r, clock)

	// And sleeps again: standby look, no stuck blink or full brightness.
	r.write("disks.ini", diskINI("1", "*"))
	waitFor(t, r, "standby again", look("on", "51"))
	settle(t, r, clock)

	if rc := stop(); rc != 0 {
		t.Errorf("rc = %d", rc)
	}

	calls := r.chip.callList()
	for _, c := range calls {
		if strings.HasPrefix(c, "set disk1 off") {
			t.Errorf("disk1 went dark during the transitions: %v", calls)
			break
		}
	}
	// The look only ever changes between awake and standby, starting awake and ending in standby; how often the
	// daemon went round in between does not matter.
	var brightness []string
	for _, c := range calls {
		if f := strings.Fields(c); len(f) == 4 && f[0] == "set" && f[1] == "disk1" && f[2] == "brightness" {
			brightness = append(brightness, f[3])
		}
	}
	for i, b := range brightness {
		if want := []string{"255", "51"}[i%2]; b != want {
			t.Errorf("brightness writes %v: write %d is %s, want %s (alternating awake/standby)", brightness, i, b, want)
			break
		}
	}
	if n := len(brightness); n < 4 || n%2 != 0 {
		t.Errorf("brightness writes %v, want awake, standby, awake, standby", brightness)
	}
}

// Traffic while the disk wakes (the SMART read) must not leave the bay blinking once it sleeps again.
func TestStandbyAfterWakeEndsActivityBlink(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.config("disk1_color=\"1 2 3\"\nstandby_mode=\"dim\"\nstandby_level=\"20\"\n")
	stop, clock := startDaemon(t, r)

	look := func(mode, brightness string) func() bool {
		return func() bool { s := r.chip.get("disk1"); return s[0] == mode && s[1] == brightness && s[2] == "1" }
	}
	waitFor(t, r, "awake", look("on", "255"))

	n := 1
	waitFor(t, r, "blinks with traffic", func() bool {
		n++
		r.write("sys/block/sda/stat", fmt.Sprintf("%d 0 0 0 %d 0 0 0\n", n, n))
		return r.chip.get("disk1")[0] == "blink"
	})

	r.write("disks.ini", diskINI("1", "*"))
	waitFor(t, r, "standby look", look("on", "51"))
	settle(t, r, clock) // no traffic since: nothing may blink it again, and a last blink is released
	if s := r.chip.get("disk1"); s[0] != "on" || s[1] != "51" {
		t.Errorf("disk1 = %v", s)
	}
	stop()
}

// Stopping the daemon never leaves the network LED in an activity blink: it ends steady, and the saved settings
// (daemon stop) then apply to it like to every other LED.
func TestDaemonStopEndsNetdevActivityBlink(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.config("netdev_color=\"9 8 7\"\nnetdev_brightness=\"100\"\n")
	stop, _ := startDaemon(t, r)

	waitFor(t, r, "network LED set", func() bool { s := r.chip.get("netdev"); return s[1] == "100" && s[2] == "9" })

	n := 1
	waitFor(t, r, "network blinks with traffic", func() bool {
		n++
		r.write("sys/net/eth0/statistics/rx_bytes", fmt.Sprintf("%d\n", n))
		return r.chip.get("netdev")[0] == "blink"
	})

	if rc := stop(); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	if s := r.chip.get("netdev"); s[0] != "on" {
		t.Fatalf("netdev ends %v, want steady on", s)
	}

	// daemon stop: the saved manual look follows.
	r.silentApply(t)
	if s := r.chip.get("netdev"); s[0] != "on" || s[1] != "100" || s[2] != "9" {
		t.Errorf("netdev after the saved settings = %v", s)
	}
}

func (r *rig) silentApply(t *testing.T) {
	t.Helper()
	if rc := r.c.applyConfig(); rc != 0 {
		t.Fatalf("applyConfig rc = %d", rc)
	}
}

// With the network LED on manual the daemon never blinks it, so stopping leaves the saved effect alone.
func TestDaemonStopKeepsManualNetdev(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.config("netdev_status=\"manual\"\nnetdev_color=\"9 8 7\"\nnetdev_effect=\"breath\"\nnetdev_on=\"1200\"\nnetdev_off=\"900\"\n")
	stop, clock := startDaemon(t, r)

	waitFor(t, r, "manual look applied", func() bool { return r.chip.get("netdev")[0] == "breath" })
	r.write("sys/net/eth0/statistics/rx_bytes", "5000\n")
	settle(t, r, clock)
	stop()

	if s := r.chip.get("netdev"); s[0] != "breath" || s[2] != "9" {
		t.Errorf("manual netdev = %v, want the saved breath", s)
	}
}

func TestDaemonBundledHelper(t *testing.T) {
	r := newRig(t, "DXP4800 GT")
	r.c.Env.ToolFromEnv = false
	r.c.showLED("disk1", "breath|0 120 255|204")
	r.c.showLED("disk2", "pulse|255 160 0|204")
	r.c.showLED("disk3", "off")
	r.c.showLED("netdev", "steady|0 200 83|32")
	if !strings.HasSuffix(catState(r.env.PhasePrefix+"disk1"), " 1500 1500") || exists(r.env.PhasePrefix+"disk2") {
		t.Fatal("only the breathing LED should have a phase before standby pulses start")
	}
	applied := []string{"", "breath|0 120 255|204", "identify", "off", ""}
	for _, net := range []string{"manual", "steady|0 200 83|32"} {
		state, ok := r.c.ledsRead(applied, net)
		if !ok || state["disk1"] == "" || state["disk3"] == "" || (state["netdev"] == "") != (net == "manual") {
			t.Fatalf("managed LED state = %v, ok = %v", state, ok)
		}
	}
	if _, ok := r.c.ledsRead([]string{"", "identify"}, "manual"); !ok {
		t.Fatal("no managed LEDs should require no read")
	}
	want := "apply disk1 0 120 255 204 breath 1500 1500|apply disk2 255 160 0 204|set disk3 off|apply netdev 0 200 83 32 on|" +
		"--plain --partial get disk1,disk3|--plain --partial get netdev,disk1,disk3"
	if got := strings.Join(r.chip.callList(), "|"); got != want {
		t.Fatalf("helper calls = %q, want %q", got, want)
	}
	r.chip.setRC(chip.ExitRejected)
	r.c.showLED("disk4", "breath|0 120 255|204")
	if !r.c.rejected.Load() || exists(r.env.PhasePrefix+"disk4") {
		t.Fatal("a rejected group must back off without stamping a phase")
	}
}

func TestDaemonResumesActivityAfterIdle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, "DXP2800")
		writeSystem(r)
		r.config("activity_enabled=\"0\"\nnetdev_status=\"link\"\n")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan int, 1)
		go func() { done <- r.c.daemonRun(ctx) }()
		advance := func(d time.Duration) {
			time.Sleep(d)
			synctest.Wait()
		}

		synctest.Wait()
		advance(30 * time.Second)
		if n := countCalls(r.chip.callList(), "--plain get all"); n != 1 {
			t.Fatalf("idle controller checks at 30 s = %d, want 1", n)
		}
		for _, led := range []string{"disk1", "netdev"} {
			if countCalls(r.chip.callList(), "set "+led+" blink") != 0 {
				t.Fatalf("%s blinked while activity was disabled", led)
			}
		}
		r.write("leds.cfg", "activity_enabled=\"1\"\nnetdev_status=\"activity\"\n")
		advance(5 * time.Second) // settings and baseline
		r.write("run/identify-disk1", "active\n")
		r.write("sys/block/sda/stat", "1 0 0 0 2\n")
		r.write("sys/net/eth0/statistics/tx_bytes", "2\n")
		advance(r.c.Tick)
		if r.chip.get("netdev")[0] != "blink" || hasCall(r.chip.callList(), "set disk1 blink 100 100") {
			t.Fatal("only the network LED should blink during Identify")
		}
		if err := os.Remove(r.env.IdentifyPrefix + "disk1"); err != nil {
			t.Fatal(err)
		}
		r.write("sys/block/sda/stat", "1 0 0 0 3\n")
		advance(r.c.Tick)
		if r.chip.get("disk1")[0] != "blink" || r.chip.get("netdev")[0] != "on" {
			t.Fatal("disk and network activity did not update on the next tick")
		}
		cancel()
		if rc := <-done; rc != 0 {
			t.Fatal(rc)
		}
	})
}

// A bay whose brightness is 0 (night mode "off", or disk1_brightness="0") stays dark when its disk is in standby:
// the dimmed standby brightness must not turn 0 into 1.
func TestStandbyKeepsDarkBayDark(t *testing.T) {
	r := newRig(t, "DXP2800")
	writeSystem(r)
	r.config("disk1_brightness=\"0\"\nstandby_mode=\"dim\"\nstandby_level=\"20\"\n")
	r.write("disks.ini", diskINI("1", "*"))
	stop, clock := startDaemon(t, r)

	waitFor(t, r, "disk1 dark", func() bool { return r.chip.get("disk1")[0] == "off" })
	settle(t, r, clock)
	if s := r.chip.get("disk1"); s[0] != "off" {
		t.Errorf("disk1 = %v, want off", s)
	}
	stop()
}

// The DXP480T Plus has no controller at 0x3a: status asks the power LED chip at 0x26 through its own probe and says so.
func TestStatusProbesThePowerChipOnTheDXP480TPlus(t *testing.T) {
	r := newRig(t, "DXP480T Plus")
	if rc := r.ctl("status"); rc != 0 {
		t.Fatalf("rc = %d", rc)
	}
	out := r.out.String()
	for _, want := range []string{`"i2c_probe": "ok"`, `"i2c_address": "0x26"`, `"i2c_bus": 0`} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %s:\n%s", want, out)
		}
	}
	if calls := r.chip.callList(); countCalls(calls, "dxp480t probe") != 1 || countCalls(calls, "probe") != 0 {
		t.Errorf("calls %v", calls)
	}
}
