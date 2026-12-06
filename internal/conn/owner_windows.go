//go:build windows

package conn

import (
	"errors"
	"os"
)

// commandSupported fails: Windows has no Unix owner id to check, and no sh.
func commandSupported() error {
	return errors.New("password_command is not supported on Windows")
}

// checkOwner fails: see commandSupported.
func checkOwner(os.FileInfo) error { return commandSupported() }
