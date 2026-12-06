//go:build windows

package conn

import "os"

// ownedByUser always reports true: Windows has no Unix owner id.
func ownedByUser(os.FileInfo) bool { return true }
