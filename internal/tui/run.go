package tui

import (
	"context"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/colorprofile"
)

// Run opens the TUI on a schema and blocks until the user quits.
// The title is the connection, already redacted.
func Run(ctx context.Context, in io.Reader, out io.Writer, s *schema.Schema, title string) error {
	m := New(s, Options{Title: title, Profile: colorprofile.Detect(out, os.Environ())})
	_, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}
