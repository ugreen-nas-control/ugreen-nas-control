package ledctl

import (
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control/internal/led/chip"
)

// Hardware blink while a disk or the network is busy.
const (
	activityOnMS  = "100"
	activityOffMS = "100"
)

// parseWanted splits "steady|R G B|brightness" (also breath|..., pulse|...) into its parts.
func parseWanted(w string) (kind, color, brightness string) {
	kind, rest, _ := strings.Cut(w, "|")
	if i := strings.LastIndexByte(rest, '|'); i >= 0 {
		color = rest[:i]
	} else {
		color = rest
	}
	_, brightness, _ = strings.Cut(rest, "|")
	return kind, color, brightness
}

// showLED sets one LED to a wanted look: "steady|R G B|brightness", "breath|...",
// "pulse|..." (slow breathing of a disk in standby) or "off".
func (c *Ctl) showLED(led, wanted string) {
	c.quiet(func() {
		if wanted == "off" {
			c.tool("set", led, "off")
			return
		}
		kind, color, brightness := parseWanted(wanted)
		mode := []string{"set", led, "on"}
		switch kind {
		case "breath":
			mode = []string{"set", led, "breath", "1500", "1500"}
		case "pulse":
			// Start standby pulses together after all the bays have been updated.
			mode = nil
		}
		rgb := strings.Fields(color)
		if c.Env.ToolFromEnv {
			// External tools only implement the individual set commands.
			c.tool(append([]string{"set", led, "color"}, rgb...)...)
			c.tool("set", led, "brightness", brightness)
			if mode != nil {
				c.tool(mode...)
			}
			return
		}
		args := make([]string, 0, 9)
		args = append(args, "apply", led)
		args = append(args, rgb...)
		args = append(args, brightness)
		if mode != nil {
			args = append(args, mode[2:]...)
		}
		if c.tool(args...) == 0 {
			c.stampPhase(mode)
		}
	})
}

// ledsRead checks only LEDs the daemon will compare. An absent line means that
// LED needs repair, even when the other LEDs answered.
func (c *Ctl) ledsRead(applied []string, netWanted string) (state map[string]string, ok bool) {
	names := make([]string, 0, len(applied))
	if netWanted != "" && netWanted != "manual" {
		names = append(names, "netdev")
	}
	for bay := 1; bay < len(applied); bay++ {
		if applied[bay] != "" && applied[bay] != "identify" {
			names = append(names, "disk"+strconv.Itoa(bay))
		}
	}
	if len(names) == 0 {
		return nil, true
	}
	args := []string{"--plain", "get", "all"}
	if !c.Env.ToolFromEnv {
		args = []string{"--plain", "--partial", "get", strings.Join(names, ",")}
	}
	out, rc := c.toolOut(false, args...)
	if rc != 0 {
		return nil, false
	}
	state = make(map[string]string, len(names))
	for line := range strings.SplitSeq(strings.TrimRight(out, "\n"), "\n") {
		f := splitRead(line, 2)
		if f[0] != "" {
			state[f[0]] = f[1]
		}
	}
	return state, len(state) > 0
}

// ledMatches: does the LED look like the wanted state? A running activity blink counts as
// right: it is the daemon's own doing.
func ledMatches(state map[string]string, led, wanted string, isBlinking bool) bool {
	st := state[led]
	if st == "" {
		return false
	}
	f := splitRead(st, 7)
	mode, brightness, color, on, off := f[0], f[1], f[2]+" "+f[3]+" "+f[4], f[5], f[6]

	if wanted == "off" {
		return mode == "off"
	}
	kind, wcolor, wbright := parseWanted(wanted)
	if color != wcolor || brightness != wbright {
		return false
	}
	if isBlinking && mode == "blink" {
		return kind == "steady" && on == activityOnMS && off == activityOffMS
	}
	switch kind {
	case "steady":
		return mode == "on"
	case "breath":
		return mode == "breath" && on == "1500" && off == "1500"
	case "pulse":
		return mode == "breath" && on == "3000" && off == "3000"
	}
	return false
}

// netProbe is the last link and gateway check, written by a goroutine, read by the loop.
type netProbe struct {
	mu    sync.Mutex
	ok    bool
	speed int64
	fails int // failed gateway probes in a row; only the probe goroutine touches it
}

func (p *netProbe) set(ok bool, speed int64) {
	p.mu.Lock()
	p.ok, p.speed = ok, speed
	p.mu.Unlock()
}

// probeNetwork runs the check, hands the verdict to the loop and writes it where `status` reads it.
func (c *Ctl) probeNetwork(p *netProbe, dev string) {
	ok, why := c.networkCheck(dev, &p.fails)
	p.set(ok, atoiOr(c.linkSpeed(dev, 0), 0))
	if ok {
		if why == "" {
			why = "ok"
		}
		writeState(c.Env.NetState, why)
	} else {
		writeState(c.Env.NetState, "fail: "+why)
	}
}

func (p *netProbe) get() (bool, int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ok, p.speed
}

// daemonRun is the status daemon: disk status and activity, network and effects on the LEDs
// until the context ends.
func (c *Ctl) daemonRun(ctx context.Context) int {
	if names := c.ledRivals(); names != "" {
		c.log(names + " controls the LEDs, status daemon exits")
		_ = os.Remove(c.Env.PidFile)
		c.cs201xRestore()
		return 0
	}

	bays := c.bays
	netDev := c.networkDevice()
	defer func() { _ = os.Remove(c.Env.NetState) }()
	probe := &netProbe{ok: true}

	applied := make([]string, bays+1)
	blinking := make([]bool, bays+1)
	counters := make([]activitySample, bays+1)
	devices := make([]string, bays+1)
	diskActivity := make([]activityReader, bays+1)
	var netRX, netTX activityReader
	var counterBuf [512]byte
	defer func() {
		for i := range diskActivity {
			diskActivity[i].close()
		}
		netRX.close()
		netTX.close()
	}()
	netWanted := ""
	var netCounter activitySample
	netBlinking := false
	netStatus := "activity"
	speedOn := false
	night := false
	var errorColor, syncColor, smartOn, errorOn, activityOn, smartColor, tempMode, standbyMode string

	// Link and speed right away, so the first 5 s don't show the wrong colour.
	if netDev != "" {
		c.probeNetwork(probe, netDev)
	}

	name := netDev
	if name == "" {
		name = "none"
	}
	c.log("status daemon started (bays: " + strconv.Itoa(bays) + ", network: " + name + ")")
	c.powerBoot()
	c.nightLAN2()

	// Every 30 s: link and gateway. The probe runs beside the LED loop.
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	if netDev != "" {
		wg.Go(func() {
			wait := c.Tick // the shell script probes at tick 1 (tick%150 == 1), then every 150 ticks
			for {
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
				c.probeNetwork(probe, netDev)
				wait = 150 * c.Tick
			}
		})
	}
	// Leave without waiting for a probe that is still out.
	defer func() {
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(500 * time.Millisecond):
		}
	}()
	defer cancel() // runs first: ends the probe loop, then the wait above

	ticker := time.NewTicker(c.Tick)
	defer ticker.Stop()

	// With no activity LEDs, wake only for the next settings and disk status refresh.
	// Keep counting in 200 ms units so the controller and rival checks stay on schedule.
	step := 1
	waitTick := func(ticks int) bool {
		if ticks != step {
			step = ticks
			ticker.Reset(time.Duration(step) * c.Tick)
		}
		select {
		case <-ctx.Done():
			c.log("status daemon stopped")
			c.releaseActivity(blinking, netBlinking)
			c.cs201xRestore()
			return false
		case <-ticker.C:
			return true
		}
	}

	// A controller that rejects every command (miskcoo#133): say so once, write nothing, ask again at growing intervals.
	rejectedSince := time.Time{}
	var retryAt time.Time
	retryIn := c.rejectBackoff()

	for tick := 0; ; tick += step {
		if c.rejected.Load() && rejectedSince.IsZero() {
			rejectedSince, retryAt = c.Now(), c.Now().Add(retryIn)
			c.log(chip.RejectedMessage + "; the status daemon asks again in " + retryIn.String())
		}
		if !rejectedSince.IsZero() {
			if remaining := retryAt.Sub(c.Now()); remaining > 0 {
				// No LED work can run until the next probe. Cancellation still wakes the loop.
				if !waitTick(max(1, int(remaining/c.Tick))) {
					return 0
				}
				continue
			}
			c.rejected.Store(false)
			if _, rc := c.toolOut(false, "probe"); rc == chip.ExitRejected {
				retryIn = min(2*retryIn, c.rejectBackoffMax())
				retryAt = c.Now().Add(retryIn)
				c.rejected.Store(true)
				continue
			}
			// Answers again: start over as after a fresh start.
			c.log("the LED controller answers again, status daemon resumes")
			// The loop below never writes LAN 2; a controller that lost its state would leave it at daytime brightness.
			c.nightLAN2()
			rejectedSince, retryIn = time.Time{}, c.rejectBackoff()
			applied = make([]string, bays+1)
			blinking = make([]bool, bays+1)
			netWanted, netBlinking = "", false
			tick = -1
		}

		if tick%25 == 0 {
			// Two monitors would overwrite each other forever; leave the LEDs to the other one.
			if tick%150 == 0 && c.foreignMonitorRunning() {
				c.log("ugreenleds-driver monitor is running, status daemon exits")
				_ = os.Remove(c.Env.PidFile)
				c.cs201xRestore()
				return 0
			}
			if tick%150 == 0 {
				if names := c.ledRivals(); names != "" {
					c.log(names + " controls the LEDs, status daemon exits")
					_ = os.Remove(c.Env.PidFile)
					c.cs201xRestore()
					return 0
				}
			}

			// Every 5 s: saved settings (parsed again only when the file changed), which disk is
			// where, Unraid's disk status. All of it from files and memory, no helper processes.
			c.cfgLoad()
			c.disksLoad()
			c.devpathsRefresh()
			c.dynLoaded = false

			errorColor = c.colorCfg("disk_error_color", defaultErrorColor)
			night = c.isNight()

			// Parity check / rebuild: array disks breathe in the sync colour.
			c.syncSt = syncState{}
			if c.cfg["sync_enabled"] != "0" {
				c.syncStateLoad()
			}
			syncColor = c.colorCfg("sync_color", defaultSyncColor)
			smartOn = c.get("smart_enabled", "1")
			errorOn = c.get("error_enabled", "1")
			activityOn = c.get("activity_enabled", "1")
			smartColor = c.colorCfg("smart_color", defaultSmartColor)
			tempMode = c.get("disk_color_mode", "own")
			standbyMode = c.get("standby_mode", "dim")
			netStatus = c.netdevStatus()
			speedOn = c.cfg["netdev_speed_enabled"] == "1"
			if netDev != "" && netStatus == "activity" {
				stats := c.Env.SysNet + "/" + netDev + "/statistics/"
				netRX.refresh(stats + "rx_bytes")
				netTX.refresh(stats + "tx_bytes")
			} else {
				netRX.refresh("")
				netTX.refresh("")
			}

			// Every 30 s the LEDs are compared with what the controller says and only the ones that
			// differ are written again (a manual Test, an effect, a controller reset). Writing
			// everything would restart the breathing of every standby bay each time.
			// A manual network LED is written once and then left alone (its effect may run).
			if tick%150 == 0 && tick > 0 {
				if state, ok := c.ledsRead(applied, netWanted); ok {
					for bay := 1; bay <= bays; bay++ {
						if applied[bay] != "" && applied[bay] != "identify" &&
							!ledMatches(state, "disk"+strconv.Itoa(bay), applied[bay], blinking[bay]) {
							applied[bay] = ""
						}
					}
					if netWanted != "" && netWanted != "manual" && !ledMatches(state, "netdev", netWanted, netBlinking) {
						netWanted = ""
					}
				} else {
					applied = make([]string, bays+1)
					if netWanted != "manual" {
						netWanted = ""
					}
				}
			}

			restartStandbyPulse := false
			for bay := 1; bay <= bays; bay++ {
				b := strconv.Itoa(bay)
				dev := c.bayDevice(bay)
				devices[bay] = dev
				stat := ""
				if dev != "" && activityOn != "0" {
					stat = c.Env.SysBlock + "/" + dev + "/stat"
				}
				diskActivity[bay].refresh(stat)

				// Being identified: hands off; once it ends, the next round writes it again.
				if exists(c.Env.IdentifyPrefix + "disk" + b) {
					applied[bay] = "identify"
					continue
				}

				brightness := c.effectiveBrightness(atoiOr(c.get("disk"+b+"_brightness", "255"), 255), night)
				look := "steady"
				var w []string
				if dev != "" {
					w = strings.Fields(c.disks[dev])
					if c.diskStandby(dev) {
						brightness = c.standbyBrightness(brightness)
						if standbyMode == "pulse" {
							look = "pulse"
						}
					}
				}

				// Error > SMART warning > parity check > temperature or own colour.
				slot := field(w, 1, "")
				var wanted string
				switch {
				case dev == "" || brightness == 0:
					wanted = "off"
				case errorOn == "1" && isErrorStatus(field(w, 2, "")):
					wanted = "steady|" + errorColor + "|" + itoa(brightness)
				case smartOn == "1" && slot != "" && c.smartBad(slot, field(w, 5, "0"), field(w, 9, "-")):
					wanted = "steady|" + smartColor + "|" + itoa(brightness)
				case c.syncSt.active && slot != "":
					wanted = "breath|" + syncColor + "|" + itoa(brightness)
				case tempMode == "temperature" && field(w, 4, "-") != "-":
					hot, maxT := c.tempLimits(field(w, 6, "1"), field(w, 7, "-"), field(w, 8, "-"))
					wanted = look + "|" + tempColor(atoiOr(field(w, 4, "-"), 0), atoiOr(hot, 45), atoiOr(maxT, 55)) + "|" + itoa(brightness)
				default:
					wanted = look + "|" + c.colorCfg("disk"+b+"_color", defaultDiskColor) + "|" + itoa(brightness)
				}

				if applied[bay] != wanted {
					c.showLED("disk"+b, wanted)
					applied[bay] = wanted
					blinking[bay] = false
					restartStandbyPulse = restartStandbyPulse || strings.HasPrefix(wanted, "pulse|")
				}
			}

			if restartStandbyPulse {
				c.quiet(func() {
					for bay := 1; bay <= bays; bay++ {
						if strings.HasPrefix(applied[bay], "pulse|") {
							c.tool("set", "disk"+strconv.Itoa(bay), "breath", "3000", "3000")
						}
					}
				})
			}

			if netStatus == "manual" {
				// Hand it back to the saved manual look once.
				if netWanted != "manual" {
					if netBlinking {
						c.quiet(func() { c.tool("set", "netdev", "on") })
					}
					c.quiet(func() { c.applyLED("netdev") })
					if night {
						c.applyNight("netdev")
					}
					netWanted = "manual"
					netBlinking = false
				}
			} else if netDev != "" {
				brightness := c.effectiveBrightness(atoiOr(c.get("netdev_brightness", "255"), 255), night)
				netOK, netSpeed := probe.get()

				var wanted string
				switch {
				case brightness == 0:
					wanted = "off"
				case netOK && speedOn && netSpeed > 0:
					wanted = "steady|" + c.speedColor(netSpeed) + "|" + itoa(brightness)
				case netOK:
					wanted = "steady|" + c.colorCfg("netdev_color", defaultNetdevColor) + "|" + itoa(brightness)
				default:
					wanted = "steady|" + errorColor + "|" + itoa(brightness)
				}

				if netWanted != wanted {
					c.showLED("netdev", wanted)
					netWanted = wanted
					netBlinking = false
				}

				// Switched from activity to link while it was blinking.
				if netStatus == "link" && netBlinking {
					c.quiet(func() { c.tool("set", "netdev", "on") })
					netBlinking = false
				}
			}
		}

		pollNetwork := netDev != "" && netStatus == "activity" && netWanted != "off" && netWanted != "manual"
		pollDisks := false
		for bay := 1; bay <= bays; bay++ {
			if devices[bay] == "" {
				continue
			}
			// Dark, breathing during a parity check or in standby, or being identified: no activity blink.
			if a := applied[bay]; a == "off" || a == "identify" || strings.HasPrefix(a, "breath|") || strings.HasPrefix(a, "pulse|") {
				continue
			}
			blink := false
			if activityOn != "0" {
				pollDisks = true
				line, ok := diskActivity[bay].line(counterBuf[:])
				if !ok {
					continue
				}
				reads, writes, ok := diskCounts(line)
				if !ok {
					continue
				}
				blink = counters[bay].changed(reads, writes)
			}
			if blink == blinking[bay] {
				continue
			}
			// Identify can start between refreshes. Check its marker just before a write.
			led := "disk" + strconv.Itoa(bay)
			if !exists(c.Env.IdentifyPrefix + led) {
				c.setActivity(led, blink)
				blinking[bay] = blink
			}
		}

		if pollNetwork {
			rx, ok1 := netRX.value(counterBuf[:])
			tx, ok2 := netTX.value(counterBuf[:])
			if ok1 && ok2 {
				if blink := netCounter.changed(rx, tx); blink != netBlinking {
					c.setActivity("netdev", blink)
					netBlinking = blink
				}
			}
		}

		ticks := 1
		if tick%25 == 0 && !pollDisks && !pollNetwork && !c.rejected.Load() {
			ticks = 25
		}
		if !waitTick(ticks) {
			return 0
		}
	}
}

// nightLAN2 dims the iDX6011 Pro's second LAN LED at night. The daemon loop does not drive that LED.
func (c *Ctl) nightLAN2() {
	if c.validLED("netdev2") && c.isNight() {
		c.applyNight("netdev2")
	}
}

func (c *Ctl) setActivity(led string, blink bool) {
	c.quiet(func() {
		if blink {
			c.tool("set", led, "blink", activityOnMS, activityOffMS)
		} else {
			c.tool("set", led, "on")
		}
	})
}

func (c *Ctl) rejectBackoff() time.Duration {
	if c.RejectBackoff > 0 {
		return c.RejectBackoff
	}

	return 30 * time.Second
}

func (c *Ctl) rejectBackoffMax() time.Duration {
	if c.RejectBackoffMax > 0 {
		return c.RejectBackoffMax
	}

	return 10 * time.Minute
}

// releaseActivity ends the activity blink of the bays and the network LED when the daemon stops, so none is left
// blinking at a moment of traffic; the steady look stays until the saved settings are applied (daemon stop).
func (c *Ctl) releaseActivity(blinking []bool, netBlinking bool) {
	c.quiet(func() {
		for bay, on := range blinking {
			if on {
				c.tool("set", "disk"+strconv.Itoa(bay), "on")
			}
		}
		if netBlinking {
			c.tool("set", "netdev", "on")
		}
	})
}
