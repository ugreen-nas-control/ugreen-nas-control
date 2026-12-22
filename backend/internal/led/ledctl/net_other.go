//go:build !linux

package ledctl

import "errors"

func netlinkIPv6Route() (dev, gateway string) { return "", "" }

func netlinkNeighbours(dev, gateway string) ([]string, error) {
	return nil, errors.New("rtnetlink needs Linux")
}
