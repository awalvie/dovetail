package tui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/conn"
	"github.com/awalvie/dovetail/internal/golden"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/charmbracelet/colorprofile"
)

// openPicker starts the app at the picker, with an empty config folder
// that holds the given connections, and sends it keys.
func openPicker(t *testing.T, load tui.LoadFunc, saved []conn.Saved, keys string) tea.Model {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, s := range saved {
		if _, err := conn.AddSaved(s); err != nil {
			t.Fatal(err)
		}
	}
	var m tea.Model = tui.NewApp(context.Background(), load, colorprofile.ANSI)
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	for _, k := range strings.Fields(keys) {
		m, _ = m.Update(key(k))
	}
	return m
}

var two = []conn.Saved{
	{Name: "local", URL: "postgres://bob@localhost/app"},
	{Name: "vault", URL: "postgres://bob@db.example.com/prod", PasswordCommand: "op read x"},
	{Name: "scratch", URL: "/tmp/scratch.db"},
}

func TestPickerList(t *testing.T) {
	golden.Assert(t, "picker_list", plain(openPicker(t, nil, two, "j")))
	golden.Assert(t, "picker_empty", plain(openPicker(t, nil, nil, "")))
}

func TestPickerAddForm(t *testing.T) {
	m := openPicker(t, nil, two, "a")
	m = typed(m, "prod")
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(tea.PasteMsg{Content: "postgres://amy:hunter2@db.example.com/prod"})
	if strings.Contains(plain(m), "hunter2") {
		t.Fatal("the form shows the password")
	}
	golden.Assert(t, "picker_add", plain(m))
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("enter"))
	out := plain(m)
	golden.Assert(t, "picker_added", out)
	if strings.Contains(out, "hunter2") {
		t.Fatal("the screen shows the password")
	}
	saved, _ := conn.LoadSaved()
	last := saved[len(saved)-1]
	if last.Name != "prod" || last.URL != "postgres://amy@db.example.com/prod" {
		t.Fatalf("saved %+v", last)
	}
}

func TestPickerAddError(t *testing.T) {
	m := openPicker(t, nil, two, "a")
	m = typed(m, "local")
	m, _ = m.Update(key("enter"))
	m = typed(m, "x.db")
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("enter"))
	if out := plain(m); !strings.Contains(out, "Not saved") || !strings.Contains(out, "Add connection") {
		t.Fatalf("no error in the form:\n%s", out)
	}
	m, _ = m.Update(key("esc"))
	if strings.Contains(plain(m), "Add connection") {
		t.Fatal("esc did not close the form")
	}
}

func TestPickerDelete(t *testing.T) {
	m := openPicker(t, nil, two, "j d")
	golden.Assert(t, "picker_delete", plain(m))
	m, _ = m.Update(key("n"))
	if !strings.Contains(plain(m), "db.example.com") {
		t.Fatal("n deleted the connection")
	}
	m = typed(m, "d")
	m = typed(m, "y")
	out := plain(m)
	if strings.Contains(out, "db.example.com") {
		t.Fatalf("y did not delete:\n%s", out)
	}
	if saved, _ := conn.LoadSaved(); len(saved) != 2 {
		t.Fatalf("file has %d connections", len(saved))
	}
}

// run feeds a command's message back to the model.
func run(m tea.Model, cmd tea.Cmd) tea.Model {
	for cmd != nil {
		msg := cmd()
		if _, ok := msg.(tea.QuitMsg); ok {
			return m
		}
		m, cmd = m.Update(msg)
	}
	return m
}

func TestPickerOpensTableView(t *testing.T) {
	s := loadSQLite(t)
	var got conn.Saved
	load := func(_ context.Context, c conn.Saved, _ string) (*schema.Schema, string, error) {
		got = c
		return s, "scratch.db", nil
	}
	m := openPicker(t, load, two, "j j")
	m, cmd := m.Update(key("enter"))
	if !strings.Contains(plain(m), "Opening scratch") {
		t.Fatal("no loading note")
	}
	m = run(m, cmd)
	if got.Name != "scratch" {
		t.Fatalf("opened %q", got.Name)
	}
	out := plain(m)
	if !strings.Contains(out, "Tables") || !strings.Contains(out, "scratch.db") {
		t.Fatalf("not the table view:\n%s", out)
	}
}

func TestPickerLoadError(t *testing.T) {
	load := func(context.Context, conn.Saved, string) (*schema.Schema, string, error) {
		return nil, "", errors.New("connect postgres://bob:hunter2@localhost/app: refused")
	}
	m := openPicker(t, load, two, "")
	m, cmd := m.Update(key("enter"))
	out := plain(run(m, cmd))
	if !strings.Contains(out, "refused") || strings.Contains(out, "hunter2") {
		t.Fatalf("bad error line:\n%s", out)
	}
	if !strings.Contains(out, "Saved connections") {
		t.Fatal("left the picker")
	}
}

func TestPickerQuit(t *testing.T) {
	m := openPicker(t, nil, two, "")
	_, cmd := m.Update(key("q"))
	if cmd == nil {
		t.Fatal("no quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q did not quit")
	}
}

func TestPickerAsksForPassword(t *testing.T) {
	s := loadSQLite(t)
	var pws []string
	load := func(_ context.Context, _ conn.Saved, pw string) (*schema.Schema, string, error) {
		pws = append(pws, pw)
		if pw == "" {
			return nil, "", conn.ErrPasswordNeeded
		}
		return s, "local", nil
	}
	m := openPicker(t, load, two, "")
	m, cmd := m.Update(key("enter"))
	m = run(m, cmd)
	m = typed(m, "hunter2")
	out := plain(m)
	if strings.Contains(out, "hunter2") {
		t.Fatal("the popup shows the password")
	}
	golden.Assert(t, "picker_password", out)
	m, cmd = m.Update(key("enter"))
	m = run(m, cmd)
	if len(pws) != 2 || pws[1] != "hunter2" {
		t.Fatalf("load calls %q", pws)
	}
	if !strings.Contains(plain(m), "Tables") {
		t.Fatal("not the table view")
	}
}
