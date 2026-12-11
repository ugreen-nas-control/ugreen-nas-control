//go:build !linux

package ledctl

import "os"

func isSysfs(*os.File) bool { return false }
