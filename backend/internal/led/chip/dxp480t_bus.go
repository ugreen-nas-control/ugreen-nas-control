package chip

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ugreen-nas-control/ugreen-nas-control/internal/fsx"
	"github.com/ugreen-nas-control/ugreen-nas-control/internal/testenv"
)

// DXP480T Plus: the one power LED is a white and an orange LED on an N76E003 MCU at 0x26, driven through the register
// set of UGREEN's driver (dxp480t/leds-mcu-n76e003.c@c75c5ab): bit 0 (white) and bit 1 (orange) of the set (0xa0)
// and clear (0xb1) registers switch a colour, the mode registers 0x50 (white) and 0x51 (orange) hold none, timer
// blink (1) or breath (2), the blink delays are 16-bit milliseconds at 0xc0/0xc1 (white on), 0xd0/0xd1 (white off)
// and +2 for orange, the brightness 0xe0 (white) and 0xe1 (orange). Breathing exists for white only.
//
// The set and clear registers do not read back what the LED shows, so the state this bus reports (on, colour,
// brightness, effect) is the last one it wrote, kept in a file under /var/run: a reboot clears it like the MCU.
// The chip has no RGB: a colour becomes white when it is nearly grey, orange otherwise.
const (
	layoutDXP480T = "dxp480t"

	regDelayOnWhite  = 0xc0
	regDelayOffWhite = 0xd0
	regBrightWhite   = 0xe0
	regBrightOrange  = 0xe1

	modeTimer  = 1
	modeBreath = 2

	powerLEDName = "power"
)

// powerRegs is the chip as the bus needs it; the SMBus *bus is one, tests use a fake.
type powerRegs interface {
	readByte(register byte) (byte, error)
	writeByteData(register, value byte) error
	close()
	busPath() string
}

// powerWriteDelay follows the driver: 10 ms after a register write, 2 ms after a set or clear (smbus_write8).
var powerWriteDelay = func(register byte) {
	if register == regSetBits || register == regClearBits {
		time.Sleep(2 * time.Millisecond)
		return
	}
	time.Sleep(10 * time.Millisecond)
}

type powerState struct {
	On         bool   `json:"on"`
	R          byte   `json:"r"`
	G          byte   `json:"g"`
	B          byte   `json:"b"`
	Brightness byte   `json:"brightness"`
	Mode       string `json:"mode"` // on, blink or breath
	OnMs       int    `json:"on_ms"`
	OffMs      int    `json:"off_ms"`
}

// powerDefault is what the MCU shows after the steady-white init.
var powerDefault = powerState{On: true, R: 255, G: 255, B: 255, Brightness: 255, Mode: "on"}

// powerStateOverride is set by tests.
var powerStateOverride string

func powerStatePath() string {
	if powerStateOverride != "" {
		return powerStateOverride
	}
	if p := testenv.Get("UGREEN_LED_480_STATE"); p != "" {
		return p
	}
	return "/var/run/ugreen-led-i2c.dxp480t.json"
}

func loadPowerState() powerState {
	data, err := os.ReadFile(powerStatePath())
	if err != nil {
		return powerDefault
	}
	var s powerState
	if json.Unmarshal(data, &s) != nil || (s.Mode != "on" && s.Mode != "blink" && s.Mode != "breath") {
		return powerDefault
	}
	return s
}

func savePowerState(s powerState) {
	data, _ := json.Marshal(s)
	_ = fsx.WriteFile(powerStatePath(), data, 0o644)
}

// powerChipColor picks the LED the colour is shown on: white for a nearly grey colour, orange otherwise.
func powerChipColor(r, g, b byte) byte {
	mx, mn := max(r, g, b), min(r, g, b)
	if mx == 0 || int(mx-mn)*100/int(mx) < 35 {
		return bitWhite
	}
	return bitOrange
}

type powerBus struct{ regs powerRegs }

func openDXP480TBus(path string, force bool) (ledBus, error) {
	b, err := openBusAt(path, dxp480tAddr, force)
	if err != nil {
		return nil, err
	}
	p, err := newVerifiedPowerBus(b)
	if err != nil {
		b.close()
		return nil, err
	}
	return p, nil
}

// newVerifiedPowerBus refuses a chip without the id 0xa5b5: nothing is written to another device at 0x26.
func newVerifiedPowerBus(regs powerRegs) (*powerBus, error) {
	if _, err := verifyPowerChip(regs); err != nil {
		return nil, err
	}
	return &powerBus{regs: regs}, nil
}

// powerWhiteInit is the steady-white init after a power-on. The chip is then in the state the cache says, so the
// cache follows it: an older off or blink state would otherwise be reported (and reused by the next change).
func powerWhiteInit(regs powerRegs) error {
	if _, err := verifyPowerChip(regs); err != nil {
		return err
	}
	for _, w := range dxp480tWhite {
		if err := regs.writeByteData(w[0], w[1]); err != nil {
			return fmt.Errorf("0x26 register 0x%02x: %w", w[0], err)
		}
	}
	savePowerState(powerDefault)
	return nil
}

func (p *powerBus) close()          { p.regs.close() }
func (p *powerBus) busPath() string { return p.regs.busPath() }
func (p *powerBus) address() string { return "0x26" }

func powerLEDOnly(name string) error {
	if name != powerLEDName {
		return fmt.Errorf("the DXP480T Plus has the power LED only, not %q", name)
	}
	return nil
}

func (p *powerBus) status(name string) (ledStatus, error) {
	if err := powerLEDOnly(name); err != nil {
		return ledStatus{}, err
	}
	// The chip must answer; its chip id register is the cheapest read.
	if _, err := p.regs.readByte(regChipID); err != nil {
		return ledStatus{}, fmt.Errorf("%s: %w", name, err)
	}
	s := loadPowerState()
	st := ledStatus{Name: name, Mode: s.Mode, Brightness: int(s.Brightness), Color: fmt.Sprintf("%d %d %d", s.R, s.G, s.B)}
	if !s.On {
		st.Mode = "off"
	}
	if s.On && s.Mode != "on" {
		st.OnMs, st.OffMs = s.OnMs, s.OffMs
	}
	return st, nil
}

func (p *powerBus) change(id, command byte, params [4]byte) error {
	if id != 0 {
		return fmt.Errorf("the DXP480T Plus has the power LED only (LED id %d)", id)
	}
	s := loadPowerState()
	switch command {
	case cmdColor:
		s.R, s.G, s.B = params[0], params[1], params[2]
	case cmdBrightness:
		s.Brightness = params[0]
	case cmdOnOff:
		s.On = params[0]&1 == 1
		if s.On {
			s.Mode = "on"
		}
	case cmdBlink, cmdBreath:
		cycle := int(params[0])<<8 | int(params[1])
		on := int(params[2])<<8 | int(params[3])
		if cycle == 0 && on == 0 { // the reset an iDX needs: back to steady on
			s.On, s.Mode, s.OnMs, s.OffMs = true, "on", 0, 0
			break
		}
		s.On, s.Mode, s.OnMs, s.OffMs = true, "blink", on, max(cycle-on, 0)
		if command == cmdBreath {
			s.Mode = "breath"
		}
	default:
		return fmt.Errorf("unknown command 0x%02x", command)
	}
	if err := p.apply(s); err != nil {
		return err
	}
	savePowerState(s)
	return nil
}

// apply writes the whole look every time, in the order of the driver: modes, the other colour off, this colour on,
// delays, brightness.
func (p *powerBus) apply(s powerState) error {
	var errs []error
	w := func(register, value byte) {
		if err := p.regs.writeByteData(register, value); err != nil {
			errs = append(errs, fmt.Errorf("0x26 register 0x%02x: %w", register, err))
			return
		}
		powerWriteDelay(register)
	}
	modeReg := func(color byte) byte {
		if color == bitWhite {
			return regModeWhite
		}
		return regModeOrange
	}

	if !s.On || s.Brightness == 0 {
		w(regModeWhite, modeNone)
		w(regModeOrange, modeNone)
		w(regClearBits, bitWhite|bitOrange)
		return errors.Join(errs...)
	}

	color := powerChipColor(s.R, s.G, s.B)
	if s.Mode == "breath" {
		color = bitWhite // the chip breathes white only (leds-mcu-n76e003.c, breath trigger)
	}
	other := (bitWhite | bitOrange) &^ color

	w(modeReg(other), modeNone)
	w(regClearBits, other)
	w(regSetBits, color)
	switch s.Mode {
	case "blink":
		delay := byte(regDelayOnWhite)
		off := byte(regDelayOffWhite)
		if color == bitOrange {
			delay, off = regDelayOnWhite+2, regDelayOffWhite+2
		}
		on, offMs := clampDelay(s.OnMs), clampDelay(s.OffMs)
		w(delay, byte(on))
		w(delay+1, byte(on>>8))
		w(off, byte(offMs))
		w(off+1, byte(offMs>>8))
		w(modeReg(color), modeTimer)
	case "breath":
		w(modeReg(color), modeBreath)
	default:
		w(modeReg(color), modeNone)
	}
	w(regBrightWhite, s.Brightness)
	w(regBrightOrange, s.Brightness)
	return errors.Join(errs...)
}

// clampDelay keeps a blink delay in what the driver accepts: below 20 ms it uses 500.
func clampDelay(ms int) int {
	if ms < 20 {
		return 500
	}
	return min(ms, 0xffff)
}

func isDXP480TProduct(product string) bool { return strings.HasPrefix(product, "DXP480T") }
