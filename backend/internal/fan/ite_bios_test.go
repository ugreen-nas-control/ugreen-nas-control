package fan

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func confirm480TFanMap(t *testing.T, choice map[string]string) {
	t.Helper()
	writeProposal(t, "DXP480T Plus", mapped("pwm2", "fan2"), mapped("pwm3", "fan3"), mapped("pwm4", "fan4"))
	if _, err := confirmProbe(choice); err != nil {
		t.Fatal(err)
	}
}

func startMappedFans(t *testing.T, f *fakeITE) (Fans, Snapshot) {
	t.Helper()
	chip, err := detectFans(f, "DXP480T Plus")
	if err != nil {
		t.Fatal(err)
	}
	bios, err := saveBIOS(chip)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range chip.Outputs() {
		if err := chip.SetPWM(ch, 200); err != nil {
			t.Fatal(err)
		}
	}
	return chip, bios
}

func TestMappedBIOSRestoresNewOutputAndPreservesPreviousValues(t *testing.T) {
	isolate(t, "DXP480T Plus")
	f := newFakeITE()
	f.hwm[0x16], f.hwm[0x6b] = 33, 60
	f.hwm[0x17], f.hwm[0x73] = 16, 127
	f.hwm[0x1e], f.hwm[0x7b] = 0, 60
	baseline := f.hwm

	confirm480TFanMap(t, map[string]string{"pwm3": "cpu", "pwm4": "case"})
	chip, first := startMappedFans(t, f)
	if f.hwm[0x6b] != 60 || f.hwm[0x73] != 200 || f.hwm[0x7b] != 200 {
		t.Fatal("first map did not leave PWM 2 under BIOS control")
	}
	if err := chip.Restore(first); err != nil || f.hwm != baseline {
		t.Fatalf("first stop did not restore the baseline: %v", err)
	}

	confirm480TFanMap(t, map[string]string{"pwm3": "cpu", "pwm2": "case", "pwm4": "case"})
	chip, second := startMappedFans(t, f)
	if f.hwm[0x6b] != 200 || second["fan3"] != [2]byte{33, 60} {
		t.Fatalf("PWM 2 did not get its own saved state before takeover: %v", second)
	}
	// A second caller saving the snapshot during control must keep the original BIOS values.
	second, err := saveBIOS(chip)
	if err != nil {
		t.Fatal(err)
	}
	if err := chip.Restore(second); err != nil || f.hwm != baseline {
		t.Fatalf("second stop did not restore the baseline: pwm2=%d pwm3=%d pwm4=%d, error %v",
			f.hwm[0x6b], f.hwm[0x73], f.hwm[0x7b], err)
	}
}

func TestLegacyMappedBIOSUsesOldMapBeforeAChange(t *testing.T) {
	isolate(t, "DXP480T Plus")
	f := newFakeITE()
	f.hwm[0x16], f.hwm[0x6b] = 33, 60
	f.hwm[0x17], f.hwm[0x73] = 16, 127
	f.hwm[0x1e], f.hwm[0x7b] = 0, 64
	baseline := f.hwm
	confirm480TFanMap(t, map[string]string{"pwm3": "cpu", "pwm2": "case", "pwm4": "case"})
	legacy := Snapshot{"fan1": {16, 127}, "fan3": {33, 60}, "fan4@1e": {0, 64}}
	if err := writeJSONAtomic(biosPath, legacy); err != nil {
		t.Fatal(err)
	}
	f.hwm[0x6b], f.hwm[0x73], f.hwm[0x7b] = 90, 90, 90
	confirm480TFanMap(t, map[string]string{"pwm2": "cpu", "pwm3": "case", "pwm4": "case"})
	chip, bios := startMappedFans(t, f)
	if err := chip.Restore(bios); err != nil || f.hwm != baseline {
		t.Fatalf("role change lost the original PWM association: pwm2=%d pwm3=%d, error %v", f.hwm[0x6b], f.hwm[0x73], err)
	}
	// Forgetting the map leaves the recovery command with physical output IDs and no role assignments.
	if err := replaceProbeMap("DXP480T Plus", nil); err != nil {
		t.Fatal(err)
	}
	recovery, err := detectFans(f, "DXP480T Plus")
	if err != nil {
		t.Fatal(err)
	}
	f.hwm[0x63], f.hwm[0x6b], f.hwm[0x73], f.hwm[0x7b] = 73, 200, 200, 200
	baseline[0x63] = 73 // PWM 1 was never part of either map.
	if err := recovery.Restore(bios); err != nil || f.hwm != baseline {
		t.Fatalf("restore without the map did not recover the saved outputs: %v", err)
	}
}

func TestMappedRestoreReportsAnIncompleteSnapshot(t *testing.T) {
	isolate(t, "DXP480T Plus")
	f := newFakeITE()
	f.hwm[0x73], f.hwm[0x7b] = 127, 60
	confirm480TFanMap(t, map[string]string{"pwm3": "cpu", "pwm4": "case"})
	chip, bios := startMappedFans(t, f)
	cpu := chip.Outputs()[0]
	delete(bios, pwmSnapshotKey(cpu))
	if err := chip.Restore(bios); err == nil || !strings.Contains(err.Error(), "no saved BIOS settings for fan1") {
		t.Fatalf("incomplete restoration error = %v", err)
	}
	if f.hwm[0x73] != 200 || f.hwm[0x7b] != 60 {
		t.Fatalf("restore used a logical alias or skipped another output: pwm3=%d pwm4=%d", f.hwm[0x73], f.hwm[0x7b])
	}
}

func TestMappedBIOSDoesNotCaptureProbeDuties(t *testing.T) {
	isolate(t, "DXP480T Plus")
	confirm480TFanMap(t, map[string]string{"pwm3": "cpu", "pwm4": "case"})
	f := newFakeITE()
	chip, err := detectFans(f, "DXP480T Plus")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(probeRestorePath, []byte(`{"pwm3":[16,127]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	f.hwm[0x73], f.hwm[0x7b] = 128, 204
	if _, err := saveBIOS(chip); err == nil || !strings.Contains(err.Error(), "probe restore is pending") {
		t.Fatalf("snapshot during probe restore: %v", err)
	}
	if _, err := os.Stat(biosPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a BIOS snapshot was saved during probe restore: %v", err)
	}
	if err := replaceProbeMap("DXP480T Plus", nil); err == nil {
		t.Fatal("map removed during probe restore")
	}
	if _, err := loadFanMap("DXP480T Plus"); err != nil {
		t.Fatal(err)
	}
}
