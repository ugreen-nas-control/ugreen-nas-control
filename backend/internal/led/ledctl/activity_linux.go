//go:build linux

package ledctl

import (
	"os"
	"syscall"
)

func isSysfs(f *os.File) bool {
	const sysfsMagic = 0x62656572
	var st syscall.Statfs_t
	return syscall.Fstatfs(int(f.Fd()), &st) == nil && st.Type == sysfsMagic
}
