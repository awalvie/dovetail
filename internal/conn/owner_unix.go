//go:build !windows

package conn

import (
	"errors"
	"os"
	"syscall"
)

// commandSupported reports whether password_command can run here.
func commandSupported() error { return nil }

// checkOwner fails unless the current user owns the file. If the system
// gives no owner id, it fails too.
func checkOwner(st os.FileInfo) error {
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("cannot tell who owns it")
	}
	if int(sys.Uid) != os.Getuid() {
		return errors.New("not owned by you")
	}
	return nil
}
