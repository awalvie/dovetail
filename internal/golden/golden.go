// Package golden compares test output with files in testdata/golden.
package golden

import (
	"os"
	"path/filepath"
	"testing"
)

// update is true when DOVETAIL_UPDATE is set to anything but "" or "0".
var update = os.Getenv("DOVETAIL_UPDATE") != "" && os.Getenv("DOVETAIL_UPDATE") != "0"

// Assert compares got with testdata/golden/<name>.golden in the test's
// package folder. With DOVETAIL_UPDATE=1 it writes the file instead.
func Assert(t *testing.T, name string, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".golden")
	if update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden file (run with DOVETAIL_UPDATE=1 to create it): %v", err)
	}
	if string(want) != got {
		t.Errorf("output differs from %s (run with DOVETAIL_UPDATE=1 to accept)\n--- want\n%s\n--- got\n%s", path, want, got)
	}
}
