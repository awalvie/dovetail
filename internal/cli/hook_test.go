package cli

import (
	"context"
	"io"

	"github.com/awalvie/dovetail/internal/schema"
)

// StubTUI replaces the TUI with f for one test and returns a restore func.
func StubTUI(f func(s *schema.Schema, title string) error) (restore func()) {
	old := runTUI
	runTUI = func(_ context.Context, _ io.Reader, _ io.Writer, s *schema.Schema, title string) error {
		return f(s, title)
	}
	return func() { runTUI = old }
}
