package fan

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
)

const pwmSnapshotPrefix = "pwm:"

func pwmSnapshotKey(ch Channel) string {
	return fmt.Sprintf("%s%02x:%02x", pwmSnapshotPrefix, ch.Ctrl, ch.Duty)
}

func oldHeader4PWMKey(ch Channel) string {
	ch.Ctrl = 0x7f
	return pwmSnapshotKey(ch)
}

func hasPWMKeys(s Snapshot) bool {
	for key := range s {
		if strings.HasPrefix(key, pwmSnapshotPrefix) {
			return true
		}
	}
	return false
}

func readMappedBIOS() (Snapshot, error) {
	b, err := os.ReadFile(biosPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("invalid BIOS fan snapshot: %w", err)
	}
	return s, nil
}

func requireProbeRestored() error {
	_, err := os.Stat(probeRestorePath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return err
	default:
		return errors.New("fan probe restore is pending, wait for the probe to finish or recover it with probe-fans restore")
	}
}

// biosByPWM translates legacy IDs while the map they came from is still known.
// The control and duty register pair identifies a physical output across map changes.
func biosByPWM(s Snapshot, channels []Channel) (Snapshot, error) {
	out := Snapshot{}
	if hasPWMKeys(s) {
		for key, value := range s {
			if strings.HasPrefix(key, pwmSnapshotPrefix) {
				out[key] = value
			}
		}
		return out, nil
	}
	for _, ch := range channels {
		if value, ok := s[snapKey(ch)]; ok {
			out[pwmSnapshotKey(ch)] = value
		}
		if ch.Ctrl == iteCtrlHeader4 {
			if value, ok := s[ch.ID]; ok {
				out[oldHeader4PWMKey(ch)] = value
			}
		}
	}
	if len(out) != len(s) {
		return nil, errors.New("the saved BIOS fan settings do not match the fan map, reboot before changing fan control")
	}
	return out, nil
}

// saveMappedBIOS keeps already saved values and reads new outputs before the daemon or CLI can write them.
func (c *Chip) saveMappedBIOS() (Snapshot, error) {
	s, err := readMappedBIOS()
	if err != nil {
		return nil, err
	}
	out, err := biosByPWM(s, c.Channels)
	if err != nil {
		return nil, err
	}
	for _, ch := range c.Channels {
		value, ok, err := c.savedPWM(out, ch, true)
		if err != nil {
			return nil, err
		}
		if !ok {
			if err := requireProbeRestored(); err != nil {
				return nil, err
			}
			value, err = c.snapshotPWM(ch)
			if err != nil {
				return nil, fmt.Errorf("read BIOS settings for %s: %w", ch.ID, err)
			}
		}
		out[pwmSnapshotKey(ch)] = value
		if ch.Ctrl == iteCtrlHeader4 {
			delete(out, oldHeader4PWMKey(ch))
		}
		// The stable plugin can still restore the active map after switching channels in the same boot.
		out[snapKey(ch)] = value
	}
	if !maps.Equal(s, out) {
		if err := writeJSONAtomic(biosPath, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// pinMappedBIOS runs under the same lock as saveBIOS and before the map file changes.
func pinMappedBIOS(model string) error {
	s, err := readMappedBIOS()
	if err != nil || len(s) == 0 || hasPWMKeys(s) {
		return err
	}
	m, err := loadFanMap(model)
	if err != nil {
		return fmt.Errorf("cannot identify the saved BIOS outputs, reboot before changing the fan map: %w", err)
	}
	physical, err := biosByPWM(s, m.channels())
	if err != nil {
		return err
	}
	maps.Copy(s, physical)
	return writeJSONAtomic(biosPath, s)
}
