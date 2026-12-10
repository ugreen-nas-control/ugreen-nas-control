//go:build !linux

package ledctl

import "errors"

func netlinkNeighbours(dev, gateway string) ([]string, error) {
	return nil, errors.New("rtnetlink needs Linux")
}
