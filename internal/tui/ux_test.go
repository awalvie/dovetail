package tui_test

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/conn"
	"github.com/awalvie/dovetail/internal/golden"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/charmbracelet/colorprofile"
)

func TestUnknownRowsShowNothing(t *testing.T) {
	a := colorprofile.ANSI
	m := open(mixed(), a, 120, 40, "/")
	m = typed(m, "flags")
	m, _ = m.Update(key("enter"))
	for _, k := range []string{"", "c"} {
		out := plain(press(m, k))
		if strings.Contains(out, "rows") {
			t.Errorf("detail of a table with unknown rows names rows:\n%s", out)
		}
	}
	list := plain(open(mixed(), a, 120, 40, ""))
	for _, l := range strings.Split(list, "\n") {
		if strings.Contains(l, "child_5") && strings.Contains(l, "?") {
			t.Errorf("list row shows ?: %q", l)
		}
	}
	if c := plain(open(mixed(), a, 120, 40, "v")); strings.Contains(c, "rows ?") {
		t.Errorf("canvas shows rows ?:\n%s", c)
	}
}

func TestFooterKeepsHelpAndQuit(t *testing.T) {
	s := loadSQLite(t)
	a := colorprofile.ANSI
	for name, m := range map[string]tea.Model{
		"list":    open(s, a, 80, 24, ""),
		"diagram": onTable(s, a, 80, 24, "refunds"),
		"path":    press(onTable(s, a, 80, 24, "refunds"), "h enter"),
		"filter":  press(onTable(s, a, 80, 24, "orders"), "d"),
	} {
		f := footer(m)
		if !strings.Contains(f, "? help  q quit") || !strings.HasSuffix(f, "dovetail · test.db ") || len([]rune(f)) > 80 {
			t.Errorf("%s: footer %q", name, f)
		}
	}
	// The low-value hints go first.
	f := footer(open(s, a, 80, 24, ""))
	if strings.Contains(f, "v canvas") || strings.Contains(f, "[ ") {
		t.Errorf("footer keeps low hints: %q", f)
	}
}

func TestFooterOneEscHint(t *testing.T) {
	s := loadSQLite(t)
	f := footer(press(onTable(s, colorprofile.ANSI, 160, 40, "orders"), "x"))
	if strings.Count(f, "esc") != 1 || !strings.Contains(f, "esc close") {
		t.Errorf("impact footer: %q", f)
	}
}

func TestEmptySchemaHidesDeadHints(t *testing.T) {
	f := footer(open(schema.New(), colorprofile.ANSI, 120, 30, ""))
	for _, dead := range []string{"impact", "detail", "filter", "canvas", "j/k"} {
		if strings.Contains(f, dead) {
			t.Errorf("footer of an empty schema shows %q: %q", dead, f)
		}
	}
}

func TestListEnterAndLFocusTheDiagram(t *testing.T) {
	s := loadSQLite(t)
	for _, k := range []string{"enter", "l"} {
		m := press(open(s, colorprofile.ANSI, 120, 40, ""), k)
		if f := footer(m); !strings.Contains(f, "h/j/k/l select") {
			t.Errorf("%s: diagram not focused: %q", k, f)
		}
	}
}

func TestHLeavesTheDiagramForTheList(t *testing.T) {
	s := loadSQLite(t)
	m := onTable(s, colorprofile.ANSI, 120, 40, "roles")
	if !strings.Contains(footer(m), "h/j/k/l select") {
		t.Fatal("the diagram has no focus")
	}
	if f := footer(press(m, "h")); !strings.Contains(f, "d diagram") {
		t.Errorf("h did not go back to the list: %q", f)
	}
	// With a parent, h selects it first.
	m = onTable(s, colorprofile.ANSI, 120, 40, "refunds")
	if f := footer(press(m, "h")); !strings.Contains(f, "enter go to") {
		t.Errorf("h did not select the parent: %q", f)
	}
}

func TestNarrowListTakesTheScreen(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 80, 24, "[")
	golden.Assert(t, "list_only_80", plain(m))
	if strings.Contains(plain(m), " parent") {
		t.Fatal("the right pane shows beside a list that is 80 wide")
	}
	m = press(m, "enter")
	out := plain(m)
	if strings.Contains(out, "Tables") || !strings.Contains(out, " parent") {
		t.Fatalf("enter did not close the list:\n%s", out)
	}
}

func TestBackStepsEverywhere(t *testing.T) {
	s := loadSQLite(t)
	a := colorprofile.ANSI
	for _, back := range []string{"esc", "backspace"} {
		m := onTable(s, a, 120, 40, "refunds")
		m = press(m, "esc") // the filter
		m = press(m, "h enter")
		if !strings.Contains(titleLine(m), "refunds → payments") {
			t.Fatalf("%s: no path: %q", back, titleLine(m))
		}
		// The canvas shares the path.
		m = press(m, "v")
		m = press(m, back)
		if strings.Contains(plain(m), "Canvas") || !strings.Contains(titleLine(m), "refunds → payments") {
			t.Fatalf("%s: leaving the canvas lost the path: %q", back, titleLine(m))
		}
		m = press(m, "v k")
		m = press(m, back)
		if !strings.Contains(titleLine(m), "refunds → payments →") {
			t.Fatalf("%s: a canvas move left no step: %q", back, titleLine(m))
		}
		m = press(m, back)
		if !strings.Contains(titleLine(m), "payments") || strings.Contains(titleLine(m), "→ payments →") {
			t.Fatalf("%s: did not step back: %q", back, titleLine(m))
		}
		// Impact, help and menu close.
		for _, k := range []string{"x", "?", "space"} {
			out := plain(press(press(m, k), back))
			if strings.Contains(out, "Delete impact") || strings.Contains(out, "Keys") || strings.Contains(out, "Commands") {
				t.Errorf("%s did not close after %s:\n%s", back, k, out)
			}
		}
	}
}

func TestQClosesTheImpactAndLeavesTheCanvas(t *testing.T) {
	s := loadSQLite(t)
	m := press(open(s, colorprofile.ANSI, 120, 40, ""), "x")
	m2, cmd := m.Update(key("q"))
	if cmd != nil || strings.Contains(plain(m2), "Delete impact") {
		t.Fatal("q did not close the impact")
	}
	m3, cmd := press(open(s, colorprofile.ANSI, 120, 40, ""), "v").Update(key("q"))
	if cmd != nil || strings.Contains(plain(m3), "Canvas") {
		t.Fatal("q did not leave the canvas")
	}
}

func TestBackspaceEndsAnEmptyFilter(t *testing.T) {
	m := press(open(loadSQLite(t), colorprofile.ANSI, 120, 40, "/"), "backspace")
	if strings.Contains(footer(m), "type filter") {
		t.Fatal("backspace on an empty filter did not leave it")
	}
}

func TestCtrlOReturnsToThePicker(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := conn.AddSaved(conn.Saved{Name: "scratch", URL: "/tmp/scratch.db"}); err != nil {
		t.Fatal(err)
	}
	load := func(context.Context, conn.Saved, string) (*schema.Schema, string, error) { return nil, "", nil }
	var m tea.Model = tui.NewAppOn(context.Background(), load, colorprofile.ANSI, loadSQLite(t), "test.db")
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	if !strings.Contains(footer(m), "ctrl+o connections") {
		t.Fatalf("no hint: %q", footer(m))
	}
	m, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	m = run(m, cmd)
	if out := plain(m); !strings.Contains(out, "Saved connections") || !strings.Contains(out, "scratch") {
		t.Fatalf("not the picker:\n%s", out)
	}
	// No saved connection: no key.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m = tui.NewAppOn(context.Background(), load, colorprofile.ANSI, loadSQLite(t), "test.db")
	m, _ = m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	if strings.Contains(footer(m), "ctrl+o") {
		t.Fatal("hint with nothing to return to")
	}
}

func TestPickerEdit(t *testing.T) {
	m := openPicker(t, nil, two, "j e")
	golden.Assert(t, "picker_edit", plain(m))
	m = typed(m, "2")
	for range 3 {
		m, _ = m.Update(key("enter"))
	}
	saved, _ := conn.LoadSaved()
	if len(saved) != 3 || saved[1].Name != "vault2" || saved[1].PasswordCommand != "op read x" ||
		saved[1].URL != "postgres://bob@db.example.com/prod" {
		t.Fatalf("saved %+v", saved)
	}
	if !strings.Contains(plain(m), "Saved \"vault2\"") {
		t.Fatalf("no note:\n%s", plain(m))
	}
}
