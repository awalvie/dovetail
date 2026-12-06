package tui

import (
	"context"
	"errors"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/conn"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/colorprofile"
)

// LoadFunc opens a saved connection and reads its schema. It returns the
// schema and the title, which has no password. pw is a password that the
// user typed, or "". If a password is needed and pw is empty, it fails with
// conn.ErrPasswordNeeded and the picker asks.
type LoadFunc func(ctx context.Context, s conn.Saved, pw string) (*schema.Schema, string, error)

// App starts at the connection picker. When you open a saved connection
// it loads the schema and hands the screen to the table view.
type App struct {
	ctx     context.Context
	load    LoadFunc
	profile colorprofile.Profile
	picker  picker
	table   *Model
	w, h    int
	canPick bool // ctrl+o returns to the picker from the table view
}

// NewApp builds the app at the picker.
func NewApp(ctx context.Context, load LoadFunc, profile colorprofile.Profile) App {
	colour := profile >= colorprofile.ANSI
	return App{ctx: ctx, load: load, profile: profile, picker: newPicker(newStyles(colour), newGlyphs(colour))}
}

type loadedMsg struct {
	s     *schema.Schema
	title string
	err   error
}

// NewAppOn builds the app on a schema that is already read. ctrl+o goes
// to the picker if load is set and there are saved connections.
func NewAppOn(ctx context.Context, load LoadFunc, profile colorprofile.Profile, s *schema.Schema, title string) App {
	a := NewApp(ctx, load, profile)
	saved, _ := conn.LoadSaved()
	a.canPick = load != nil && len(saved) > 0
	t := a.tableModel(s, title)
	a.table = &t
	return a
}

func (a App) tableModel(s *schema.Schema, title string) Model {
	return New(s, Options{Title: title, Profile: a.profile, CanPick: a.canPick})
}

// Init implements tea.Model.
func (a App) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (a App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		a.w, a.h = ws.Width, ws.Height
	}
	if _, ok := msg.(pickerMsg); ok && a.table != nil {
		// Back to the picker. It keeps the saved connections that it read
		// last; read them again, as they may have changed.
		a.table = nil
		a.picker.mode, a.picker.busy, a.picker.note = pickList, "", ""
		a.picker.w, a.picker.h = a.w, a.h
		a.picker.reload()
		return a, nil
	}
	if a.table != nil {
		n, cmd := a.table.Update(msg)
		t := n.(Model)
		a.table = &t
		return a, cmd
	}
	switch msg := msg.(type) {
	case openMsg:
		load, ctx := a.load, a.ctx
		return a, func() tea.Msg {
			s, title, err := load(ctx, msg.saved, msg.pw)
			return loadedMsg{s, title, err}
		}
	case loadedMsg:
		a.picker.busy = ""
		if errors.Is(msg.err, conn.ErrPasswordNeeded) {
			a.picker.mode, a.picker.pw = pickPassword, ""
			return a, nil
		}
		if msg.err != nil {
			a.picker.note = conn.Redact(msg.err.Error())
			return a, nil
		}
		a.canPick = true // it came from the picker
		t := a.tableModel(msg.s, msg.title)
		n, _ := t.Update(tea.WindowSizeMsg{Width: a.w, Height: a.h})
		tm := n.(Model)
		a.table = &tm
		return a, nil
	}
	var cmd tea.Cmd
	a.picker, cmd = a.picker.update(msg)
	return a, cmd
}

// View implements tea.Model.
func (a App) View() tea.View {
	if a.table != nil {
		return a.table.View()
	}
	v := tea.NewView(a.picker.view())
	v.AltScreen = true
	return v
}

// RunOn opens the table view on a schema. With a load function and saved
// connections, ctrl+o returns to the connection picker.
func RunOn(ctx context.Context, in io.Reader, out io.Writer, s *schema.Schema, title string, load LoadFunc) error {
	a := NewAppOn(ctx, load, colorprofile.Detect(out, os.Environ()), s, title)
	_, err := tea.NewProgram(a, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}

// RunPicker opens the connection picker and blocks until the user quits.
func RunPicker(ctx context.Context, in io.Reader, out io.Writer, load LoadFunc) error {
	a := NewApp(ctx, load, colorprofile.Detect(out, os.Environ()))
	_, err := tea.NewProgram(a, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)).Run()
	return err
}
