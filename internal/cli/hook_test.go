package cli

import (
	"context"
	"io"

	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
)

// StubTUI replaces the TUI with f for one test and returns a restore func.
func StubTUI(f func(s *schema.Schema, title string) error) (restore func()) {
	old := runTUI
	runTUI = func(_ context.Context, _ io.Reader, _ io.Writer, s *schema.Schema, title string, _ tui.LoadFunc) error {
		return f(s, title)
	}
	return func() { runTUI = old }
}

// StubPicker replaces the picker and the terminal check for one test.
func StubPicker(terminal bool, f func(load tui.LoadFunc) error) (restore func()) {
	oldRun, oldTerm := runPicker, isTerminal
	runPicker = func(_ context.Context, _ io.Reader, _ io.Writer, load tui.LoadFunc) error { return f(load) }
	isTerminal = func() bool { return terminal }
	return func() { runPicker, isTerminal = oldRun, oldTerm }
}
