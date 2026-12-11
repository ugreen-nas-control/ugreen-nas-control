package chip

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type fakePowerRegs struct {
	wrongID bool
	writes  [][2]byte
	failOn  byte
	fail    bool
}

func (f *fakePowerRegs) readByte(register byte) (byte, error) {
	if f.fail {
		return 0, errors.New("no such device or address")
	}
	if f.wrongID {
		return 0x11, nil
	}
	if register == regChipID+1 {
		return 0xb5, nil
	}
	return 0xa5, nil
}

func (f *fakePowerRegs) writeByteData(register, value byte) error {
	if f.fail || (f.failOn != 0 && register == f.failOn) {
		return errors.New("write failed")
	}
	f.writes = append(f.writes, [2]byte{register, value})
	return nil
}
func (f *fakePowerRegs) close()          {}
func (f *fakePowerRegs) busPath() string { return "/dev/i2c-0" }

func newPowerBus(t *testing.T) (*powerBus, *fakePowerRegs) {
	t.Helper()
	powerStateOverride = filepath.Join(t.TempDir(), "state.json")
	powerWriteDelay = func(byte) {}
	t.Cleanup(func() { powerStateOverride = "" })
	f := &fakePowerRegs{}
	return &powerBus{regs: f}, f
}

func (f *fakePowerRegs) take() [][2]byte {
	w := f.writes
	f.writes = nil
	return w
}

func TestPowerChipColor(t *testing.T) {
	for _, c := range []struct {
		r, g, b byte
		want    byte
	}{
		{255, 255, 255, bitWhite}, {200, 210, 205, bitWhite}, {0, 0, 0, bitWhite},
		{255, 59, 48, bitOrange}, {255, 140, 0, bitOrange}, {0, 120, 255, bitOrange}, {0, 200, 83, bitOrange},
	} {
		if got := powerChipColor(c.r, c.g, c.b); got != c.want {
			t.Errorf("%d %d %d: %d, want %d", c.r, c.g, c.b, got, c.want)
		}
	}
}

// A steady white look: orange off and its mode none, white on, brightness to both registers, in the driver's order.
func TestPowerSteadyWhite(t *testing.T) {
	p, f := newPowerBus(t)
	if err := p.change(0, cmdOnOff, [4]byte{1}); err != nil {
		t.Fatal(err)
	}
	want := [][2]byte{
		{regModeOrange, modeNone}, {regClearBits, bitOrange}, {regSetBits, bitWhite}, {regModeWhite, modeNone},
		{regBrightWhite, 255}, {regBrightOrange, 255},
	}
	if got := f.take(); !slices.Equal(got, want) {
		t.Errorf("writes %x, want %x", got, want)
	}
	st, err := p.status("power")
	if err != nil || st.Mode != "on" || st.Brightness != 255 || st.Color != "255 255 255" {
		t.Errorf("status %+v %v", st, err)
	}
}

func TestPowerOrangeAndBrightness(t *testing.T) {
	p, f := newPowerBus(t)
	if err := p.change(0, cmdColor, [4]byte{255, 59, 48}); err != nil {
		t.Fatal(err)
	}
	f.take()
	if err := p.change(0, cmdBrightness, [4]byte{128}); err != nil {
		t.Fatal(err)
	}
	want := [][2]byte{
		{regModeWhite, modeNone}, {regClearBits, bitWhite}, {regSetBits, bitOrange}, {regModeOrange, modeNone},
		{regBrightWhite, 128}, {regBrightOrange, 128},
	}
	if got := f.take(); !slices.Equal(got, want) {
		t.Errorf("writes %x, want %x", got, want)
	}
	if st, _ := p.status("power"); st.Color != "255 59 48" || st.Brightness != 128 {
		t.Errorf("status %+v", st)
	}
}

func TestPowerOffClearsBothAndModes(t *testing.T) {
	p, f := newPowerBus(t)
	if err := p.change(0, cmdOnOff, [4]byte{0}); err != nil {
		t.Fatal(err)
	}
	want := [][2]byte{{regModeWhite, modeNone}, {regModeOrange, modeNone}, {regClearBits, bitWhite | bitOrange}}
	if got := f.take(); !slices.Equal(got, want) {
		t.Errorf("writes %x, want %x", got, want)
	}
	if st, _ := p.status("power"); st.Mode != "off" {
		t.Errorf("status %+v", st)
	}
	// on again: steady
	if err := p.change(0, cmdOnOff, [4]byte{1}); err != nil {
		t.Fatal(err)
	}
	if st, _ := p.status("power"); st.Mode != "on" {
		t.Errorf("status %+v", st)
	}
}

// blink 500/500: the whole cycle 1000 ms, on 500 ms; white delays at 0xc0/0xc1 and 0xd0/0xd1, timer mode on white.
func TestPowerBlinkWhite(t *testing.T) {
	p, f := newPowerBus(t)
	if err := p.change(0, cmdBlink, periodParams(cmdBlink, 500, 500)); err != nil {
		t.Fatal(err)
	}
	want := [][2]byte{
		{regModeOrange, modeNone}, {regClearBits, bitOrange}, {regSetBits, bitWhite},
		{0xc0, 0xf4}, {0xc1, 0x01}, {0xd0, 0xf4}, {0xd1, 0x01}, {regModeWhite, modeTimer},
		{regBrightWhite, 255}, {regBrightOrange, 255},
	}
	if got := f.take(); !slices.Equal(got, want) {
		t.Errorf("writes %x, want %x", got, want)
	}
	st, _ := p.status("power")
	if st.Mode != "blink" || st.OnMs != 500 || st.OffMs != 500 {
		t.Errorf("status %+v", st)
	}
}

func TestPowerBlinkOrangeUsesTheOrangeRegisters(t *testing.T) {
	p, f := newPowerBus(t)
	_ = p.change(0, cmdColor, [4]byte{255, 140, 0})
	f.take()
	if err := p.change(0, cmdBlink, periodParams(cmdBlink, 300, 700)); err != nil {
		t.Fatal(err)
	}
	got := f.take()
	for _, w := range [][2]byte{{0xc2, 0x2c}, {0xc3, 0x01}, {0xd2, 0xbc}, {0xd3, 0x02}, {regModeOrange, modeTimer}} {
		if !slices.Contains(got, w) {
			t.Errorf("missing write %x in %x", w, got)
		}
	}
	if slices.Contains(got, [2]byte{regModeWhite, modeTimer}) {
		t.Errorf("white put into timer mode: %x", got)
	}
}

// Breathing is white only, whatever colour was set.
func TestPowerBreathIsWhiteOnly(t *testing.T) {
	p, f := newPowerBus(t)
	_ = p.change(0, cmdColor, [4]byte{255, 59, 48})
	f.take()
	if err := p.change(0, cmdBreath, periodParams(cmdBreath, 1200, 1200)); err != nil {
		t.Fatal(err)
	}
	got := f.take()
	if !slices.Contains(got, [2]byte{regModeWhite, modeBreath}) || !slices.Contains(got, [2]byte{regSetBits, bitWhite}) || !slices.Contains(got, [2]byte{regClearBits, bitOrange}) {
		t.Errorf("writes %x", got)
	}
	if st, _ := p.status("power"); st.Mode != "breath" {
		t.Errorf("status %+v", st)
	}
}

// The mode reset of the iDX (blink with no timing) is a steady on here.
func TestPowerResetIsSteadyOn(t *testing.T) {
	p, f := newPowerBus(t)
	_ = p.change(0, cmdBlink, periodParams(cmdBlink, 500, 500))
	f.take()
	if err := p.change(0, cmdBlink, [4]byte{}); err != nil {
		t.Fatal(err)
	}
	if st, _ := p.status("power"); st.Mode != "on" || st.OnMs != 0 {
		t.Errorf("status %+v", st)
	}
	if got := f.take(); !slices.Contains(got, [2]byte{regModeWhite, modeNone}) {
		t.Errorf("writes %x", got)
	}
}

func TestPowerOnlyKnowsThePowerLED(t *testing.T) {
	p, _ := newPowerBus(t)
	if err := p.change(1, cmdOnOff, [4]byte{1}); err == nil {
		t.Error("netdev must be refused")
	}
	if _, err := p.status("netdev"); err == nil || !strings.Contains(err.Error(), "power LED only") {
		t.Errorf("status of netdev: %v", err)
	}
	if err := p.change(0, 0x77, [4]byte{}); err == nil {
		t.Error("unknown command must be refused")
	}
}

// A failed write is reported and leaves the saved look as it was.
func TestPowerWriteFailureKeepsTheState(t *testing.T) {
	p, f := newPowerBus(t)
	_ = p.change(0, cmdColor, [4]byte{255, 140, 0})
	f.fail = true
	if err := p.change(0, cmdBrightness, [4]byte{10}); err == nil {
		t.Fatal("expected an error")
	}
	f.fail = false
	if st, _ := p.status("power"); st.Brightness != 255 || st.Color != "255 140 0" {
		t.Errorf("state changed after a failed write: %+v", st)
	}
	if _, err := (&powerBus{regs: &fakePowerRegs{fail: true}}).status("power"); err == nil {
		t.Error("a chip that does not answer must fail the status")
	}
}

func TestDXP480TLayout(t *testing.T) {
	if detectLayout("DXP480T Plus") != layoutDXP480T || detectLayout("DXP4800 Plus") == layoutDXP480T {
		t.Error("layout detection")
	}
	SetLayout(layoutDXP480T)
	t.Cleanup(func() { SetLayout("") })
	if got := allLeds(); len(got) != 1 || got[0] != "power" {
		t.Errorf("leds %v", got)
	}
	if _, err := ledID("netdev"); err == nil {
		t.Error("netdev is not an LED of this model")
	}
	if id, err := ledID("power"); err != nil || id != 0 {
		t.Errorf("power %d %v", id, err)
	}
}

// Nothing is written to another device that answers at 0x26.
func TestAnotherChipAt0x26IsNeverWritten(t *testing.T) {
	powerStateOverride = filepath.Join(t.TempDir(), "state.json")
	t.Cleanup(func() { powerStateOverride = "" })
	f := &fakePowerRegs{wrongID: true}
	if _, err := newVerifiedPowerBus(f); err == nil || !strings.Contains(err.Error(), "chip id") {
		t.Errorf("accepted: %v", err)
	}
	if err := powerWhiteInit(f); err == nil || len(f.writes) != 0 {
		t.Errorf("init wrote %v, err %v", f.writes, err)
	}
}

// The steady-white init brings the cache in line with the chip: a state from before must not be reported or reused.
func TestWhiteInitSyncsTheCachedState(t *testing.T) {
	p, f := newPowerBus(t)
	if err := p.change(0, cmdColor, [4]byte{255, 59, 48}); err != nil {
		t.Fatal(err)
	}
	if err := p.change(0, cmdBlink, periodParams(cmdBlink, 500, 500)); err != nil {
		t.Fatal(err)
	}
	if err := powerWhiteInit(f); err != nil {
		t.Fatal(err)
	}
	st, err := p.status("power")
	if err != nil || st.Mode != "on" || st.Color != "255 255 255" || st.Brightness != 255 {
		t.Fatalf("status after the init: %+v, %v", st, err)
	}
	f.take()
	if err := p.change(0, cmdBrightness, [4]byte{100}); err != nil {
		t.Fatal(err)
	}
	for _, w := range f.take() {
		if w[0] == regModeOrange && w[1] == modeTimer {
			t.Errorf("the old blink came back: %x", w)
		}
	}
}

// `get all` stays keyed by LED name on a model with one LED, `get power` is the bare object.
func TestGetAllIsKeyedByNameOnTheDXP480TPlus(t *testing.T) {
	oldBus, oldLayout := openLedBus, getLayout()
	t.Cleanup(func() { openLedBus = oldBus; SetLayout(oldLayout) })
	SetLayout(layoutDXP480T)
	p, _ := newPowerBus(t)
	openLedBus = func(string, bool) (ledBus, error) { return p, nil }
	var out, errw bytes.Buffer
	if rc := Run([]string{"get", "all"}, &out, &errw); rc != 0 || !strings.Contains(out.String(), `"power": {`) {
		t.Fatalf("get all: rc %d %q %q", rc, out.String(), errw.String())
	}
	out.Reset()
	if rc := Run([]string{"get", "power"}, &out, &errw); rc != 0 || !strings.Contains(out.String(), `"name": "power"`) || strings.Contains(out.String(), `"power": {`) {
		t.Fatalf("get power: rc %d %q", rc, out.String())
	}
}
