//go:build !windows

package conn

import (
	"os"
	"syscall"
)

// ownedByUser reports whether the current user owns the file.
func ownedByUser(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return !ok || int(sys.Uid) == os.Getuid()
}
