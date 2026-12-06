package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/awalvie/dovetail/internal/schema"

	"github.com/awalvie/dovetail/internal/golden"
	"github.com/charmbracelet/colorprofile"
)

func TestCanvas(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "canvas_120x40", plain(open(s, colorprofile.ANSI, 120, 40, "v")))
	golden.Assert(t, "canvas_120x40_ansi", open(s, colorprofile.ANSI, 120, 40, "v").View().Content+"\n")
	golden.Assert(t, "canvas_nocolor", open(s, colorprofile.ASCII, 120, 40, "v").View().Content+"\n")
}

func TestCanvasKeepsFocus(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 120, 40, "/"), "orders")
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("v"))
	golden.Assert(t, "canvas_orders", plain(m))
	m, _ = m.Update(key("v"))
	if !strings.Contains(plain(m), "orders") || strings.Contains(plain(m), "Canvas") {
		t.Fatal("tab did not return to the table view on orders")
	}
}

func TestCanvasMoveAndOpen(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "v")
	before := plain(m)
	m = typed(m, "j")
	if plain(m) == before {
		t.Fatal("j did not move the focus")
	}
	golden.Assert(t, "canvas_moved", plain(m))
	m = typed(m, "l")
	m, _ = m.Update(key("enter"))
	golden.Assert(t, "canvas_enter", plain(m))
}

func TestCanvasJumpAndPan(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "v")
	first := plain(m)
	m = typed(m, "/")
	m = typed(m, "LegacyImport")
	golden.Assert(t, "canvas_jump_typing", plain(m))
	m, _ = m.Update(key("enter"))
	if plain(m) == first {
		t.Fatal("the canvas did not pan to the table")
	}
	golden.Assert(t, "canvas_jump_pan", plain(m))
	m, _ = m.Update(key("/"))
	m = typed(m, "ord")
	m, _ = m.Update(key("esc"))
	if !strings.Contains(plain(m), "LegacyImport") {
		t.Fatal("esc did not restore the focus")
	}
}

func TestCanvasSmall(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "canvas_80x24", plain(open(s, colorprofile.ANSI, 80, 24, "v")))
}

func TestCanvasHelp(t *testing.T) {
	golden.Assert(t, "canvas_help", plain(open(loadSQLite(t), colorprofile.ANSI, 120, 40, "v ?")))
}

func TestCanvasMixedAndEmpty(t *testing.T) {
	golden.Assert(t, "canvas_mixed", plain(open(mixed(), colorprofile.ANSI, 120, 40, "v")))
	golden.Assert(t, "canvas_empty", plain(open(schema.New(), colorprofile.ANSI, 120, 30, "v j / x l enter")))
}

func TestCanvasBackAndForth(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "v")
	for _, pair := range [][2]string{{"j", "k"}, {"l", "h"}, {"h", "l"}, {"k", "j"}} {
		start := title(m)
		m2 := typed(m, pair[0])
		if title(m2) == start {
			continue // no table that way
		}
		if got := title(typed(m2, pair[1])); got != start {
			t.Errorf("%s then %s: got %q, want %q", pair[0], pair[1], got, start)
		}
	}
}

// title is the focused table in the canvas title.
// title is the name of the focused box: the word after its marker.
func title(m tea.Model) string {
	f := strings.Fields(plain(m))
	for i, w := range f {
		if w == "▶" && i+1 < len(f) {
			return f[i+1]
		}
	}
	return ""
}

func TestCanvasPanKeepsFocus(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "v")
	before := title(m)
	m = typed(m, "L")
	m = typed(m, "J")
	if title(typed(m, "0")) != before { // 0 brings the focused box back
		t.Fatal("panning changed the focus")
	}
	golden.Assert(t, "canvas_panned", plain(m))
	m = typed(m, "0")
	golden.Assert(t, "canvas_centred", plain(m))
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	if title(typed(m, "0")) != before {
		t.Fatal("shift+left changed the focus")
	}
}

func TestCanvasKeys(t *testing.T) {
	s := loadSQLite(t)
	for _, c := range []struct{ name, keys, want string }{
		{"x", "v x", "Delete impact"},
		{"c", "v c", "Columns"},
		{"esc", "v esc", "Tables"},
	} {
		got := plain(open(s, colorprofile.ANSI, 120, 40, c.keys))
		if strings.Contains(got, "Canvas") || !strings.Contains(got, c.want) {
			t.Errorf("%s: want the table view with %q:\n%s", c.name, c.want, got)
		}
	}
	golden.Assert(t, "canvas_jump_nomatch", plain(typed(open(s, colorprofile.ANSI, 120, 40, "v /"), "zzz")))
}

func TestCanvasMouse(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "v")
	before := title(m)
	wheel := func(m tea.Model, b tea.MouseButton, mod tea.KeyMod) tea.Model {
		m, _ = m.Update(tea.MouseWheelMsg{Button: b, Mod: mod, X: 50, Y: 10})
		return m
	}
	m2 := wheel(m, tea.MouseWheelDown, 0)
	if plain(m2) == plain(m) || title(m2) != before {
		t.Fatal("wheel did not pan alone")
	}
	m3 := wheel(m, tea.MouseWheelDown, tea.ModShift)
	if plain(m3) == plain(m) || plain(m3) == plain(m2) {
		t.Fatal("shift+wheel did not pan sideways")
	}
	if plain(wheel(m, tea.MouseWheelRight, 0)) != plain(m3) {
		t.Fatal("wheel right differs from shift+wheel")
	}
	// Drag.
	d, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 70, Y: 20})
	d, _ = d.Update(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 60, Y: 15})
	d, _ = d.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 60, Y: 15})
	if plain(d) == plain(m) || title(typed(d, "0")) != before {
		t.Fatal("drag did not pan alone")
	}
	golden.Assert(t, "canvas_dragged", plain(d))
	// Click on a box: find its name in the screen.
	for y, line := range strings.Split(plain(m), "\n") {
		// Skip the left pane: look right of its border.
		_, right, ok := strings.Cut(line, "┃")
		x := strings.Index(right, "orders")
		if y < 2 || !ok || x < 0 || title(m) == "orders" {
			continue
		}
		x += len(line) - len(right)
		x = len([]rune(line[:x])) // byte offset to column
		c, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
		c, _ = c.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: x + 1, Y: y})
		if title(c) == before {
			t.Fatalf("click at %d,%d did not focus", x, y)
		}
		return
	}
	t.Fatal("no box found to click")
}

func TestTableMouse(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "")
	w, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 5, Y: 6})
	if plain(w) == plain(m) {
		t.Fatal("wheel did not move the cursor")
	}
	golden.Assert(t, "list_wheel", plain(w))
	c, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: 7})
	c, _ = c.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 5, Y: 7})
	golden.Assert(t, "list_click", plain(c))
	if plain(c) == plain(m) {
		t.Fatal("click did not select")
	}
}

// find returns the row and column of the first cell of word on screen.
func find(m tea.Model, word string) (int, int) {
	for y, line := range strings.Split(plain(m), "\n") {
		if x := strings.Index(line, word); x >= 0 {
			return y, len([]rune(line[:x]))
		}
	}
	return -1, -1
}

func TestCanvasScrolloff(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "v")
	y0, x0 := find(m, "carts")
	// A move between boxes far from the edge does not pan.
	m2 := typed(m, "l")
	if y, x := find(m2, "carts"); y != y0 || x != x0 {
		t.Fatalf("the view moved: carts was at %d,%d and is at %d,%d", x0, y0, x, y)
	}
	golden.Assert(t, "canvas_scrolloff", plain(m2))
}

func TestCanvasNarrowTitle(t *testing.T) {
	m := open(loadSQLite(t), colorprofile.ANSI, 99, 30, "v")
	if l := titleLine(m); !strings.Contains(l, "▶ addresses") || !strings.Contains(l, "1 parent") || strings.Contains(l, "Canvas") {
		t.Fatalf("title: %q", l)
	}
	golden.Assert(t, "canvas_99x30", plain(m))
}

func TestCanvasLeftPane(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "canvas_pane_addresses", plain(open(s, colorprofile.ANSI, 120, 36, "v")))
	users := typed(open(s, colorprofile.ANSI, 120, 36, "/"), "users")
	users, _ = users.Update(key("enter"))
	users = press(users, "esc v")
	golden.Assert(t, "canvas_pane_users", plain(users))
	golden.Assert(t, "canvas_pane_users_ansi", users.View().Content+"\n")
}

func TestCanvasTabCycle(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 36, "v tab") // Canvas -> Tables
	golden.Assert(t, "canvas_pane_tables", plain(m))
	m = press(m, "tab") // Neighbours
	golden.Assert(t, "canvas_pane_neighbours", plain(m))
	if !strings.Contains(footer(m), "enter focus") {
		t.Fatalf("footer of Neighbours: %q", footer(m))
	}
	if !strings.Contains(footer(press(m, "tab")), "h/j/k/l") {
		t.Fatal("tab did not return to the canvas")
	}
	if !strings.Contains(footer(press(m, "tab tab")), "enter canvas") {
		t.Fatal("tab did not cycle to Tables")
	}
}

func TestCanvasListFollowsAndEnter(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 36, "v tab j j")
	f := title(m)
	if f == "addresses" {
		t.Fatal("the canvas did not follow the list")
	}
	// Enter in Tables gives the keyboard to the canvas.
	m = press(m, "enter")
	if !strings.Contains(footer(m), "h/j/k/l") || title(m) != f {
		t.Fatalf("enter in Tables: %q %q", footer(m), title(m))
	}
	// Enter in Neighbours focuses the neighbour.
	m = press(m, "tab tab j enter")
	if title(m) == f || !strings.Contains(footer(m), "h/j/k/l") {
		t.Fatalf("enter in Neighbours: %q", title(m))
	}
	// Enter on the canvas opens the table view.
	if m = press(m, "enter"); strings.Contains(plain(m), "Canvas") {
		t.Fatal("enter on the canvas did not open the table view")
	}
}

func TestCanvasFilterKeepsCanvas(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 36, "v tab /")
	m = typed(m, "zzz")
	p := plain(m)
	if !strings.Contains(p, "No table matches") || !strings.Contains(p, "┏━ ") || strings.Contains(p, "No table to show") {
		t.Fatalf("a filter with no match changed the canvas:\n%s", p)
	}
}

func TestCanvasClickLists(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 36, "v")
	c, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: 7})
	c, _ = c.Update(tea.MouseReleaseMsg{Button: tea.MouseLeft, X: 5, Y: 7})
	if title(c) == title(m) || !strings.Contains(footer(c), "enter canvas") {
		t.Fatalf("click in Tables: %q", footer(c))
	}
	nb := strings.Index(plain(c), "Neighbours")
	row := strings.Count(plain(c)[:nb], "\n") + 1
	n, _ := c.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 5, Y: row + 1})
	if !strings.Contains(footer(n), "enter focus") {
		t.Fatalf("click in Neighbours: %q", footer(n))
	}
}

func TestCanvasNarrowTables(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 80, 24, "v")
	golden.Assert(t, "canvas_80x24_title", plain(m))
	m = press(m, "t")
	golden.Assert(t, "canvas_80x24_tables", plain(m))
	m = press(m, "tab")
	golden.Assert(t, "canvas_80x24_neighbours", plain(m))
	m = press(m, "enter") // focus the neighbour, back to the canvas
	if strings.Contains(plain(m), "Neighbours") || !strings.Contains(footer(m), "h/j/k/l") {
		t.Fatal("enter did not return to the canvas")
	}
}

func TestCanvasBorderCounts(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 120, 36, "/"), "users")
	m, _ = m.Update(key("enter"))
	p := plain(press(m, "esc v"))
	if !strings.Contains(p, "▸") && !strings.Contains(p, "▾") {
		t.Fatalf("no count in the border:\n%s", p)
	}
	if !strings.Contains(p, "+") {
		t.Fatalf("no count:\n%s", p)
	}
}
