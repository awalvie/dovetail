package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/golden"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/colorprofile"
)

// onTable filters to one table, focuses it and moves the keys to the
// diagram.
func onTable(s *schema.Schema, p colorprofile.Profile, w, h int, name string) tea.Model {
	m := typed(open(s, p, w, h, "/"), name)
	m, _ = m.Update(key("enter"))
	return typed(m, "d")
}

func press(m tea.Model, keys string) tea.Model {
	for _, k := range strings.Fields(keys) {
		m, _ = m.Update(key(k))
	}
	return m
}

// titleLine is the top border of the right pane.
func titleLine(m tea.Model) string {
	return strings.Split(plain(m), "\n")[0]
}

func footer(m tea.Model) string {
	lines := strings.Split(strings.TrimRight(plain(m), "\n"), "\n")
	return lines[len(lines)-1]
}

func TestFollowKeysAndGoBack(t *testing.T) {
	s := loadSQLite(t)
	m := onTable(s, colorprofile.ANSI, 120, 40, "refunds")
	golden.Assert(t, "nav_refunds_select", plain(press(m, "h")))
	// refunds -> payments -> invoices -> orders -> users
	path := []string{"payments", "invoices", "orders", "users"}
	for i, want := range path {
		m = press(m, "h enter")
		if !strings.Contains(titleLine(m), want) {
			t.Fatalf("step %d: want %q in the title, got %q", i, want, titleLine(m))
		}
	}
	if want := "refunds → payments → invoices → orders → users"; !strings.Contains(titleLine(m), want) {
		t.Fatalf("breadcrumb: want %q in %q", want, titleLine(m))
	}
	golden.Assert(t, "nav_users_at_end", plain(m))
	for i := len(path) - 1; i >= 0; i-- {
		m = press(m, "backspace")
		want := "refunds"
		if i > 0 {
			want = path[i-1]
		}
		if !strings.Contains(titleLine(m), want) || strings.Contains(titleLine(m), "→ "+path[i]) {
			t.Fatalf("back to %q: title %q", want, titleLine(m))
		}
	}
	if strings.Contains(titleLine(m), "→") {
		t.Fatalf("breadcrumb is not empty at the start: %q", titleLine(m))
	}
	golden.Assert(t, "nav_refunds_back", plain(m))
}

func TestSelectChildrenAndSides(t *testing.T) {
	s := loadSQLite(t)
	m := onTable(s, colorprofile.ANSI, 120, 40, "orders")
	golden.Assert(t, "nav_orders_child_1", plain(press(m, "l j")))
	if plain(press(m, "l j l")) != plain(press(m, "l j")) {
		t.Fatal("l on the children moved the selection")
	}
	if plain(press(m, "l j h")) != plain(m) {
		t.Fatal("h did not clear the selection")
	}
	golden.Assert(t, "nav_orders_parent_2", plain(press(m, "h j j")))
}

func TestEnterAndBackspaceDoNothingAtRest(t *testing.T) {
	m := press(onTable(loadSQLite(t), colorprofile.ANSI, 120, 40, "orders"), "esc") // esc clears the filter
	if plain(press(m, "enter")) != plain(m) {
		t.Fatal("enter moved with nothing selected")
	}
	if plain(press(m, "backspace")) != plain(m) {
		t.Fatal("backspace moved with no path")
	}
}

func TestHubListBox(t *testing.T) {
	s := loadSQLite(t)
	m := onTable(s, colorprofile.ANSI, 120, 40, "users")
	golden.Assert(t, "nav_users_hub_120x40", plain(m))
	golden.Assert(t, "nav_users_hub_selected", plain(press(m, "l j j j")))
	// Enter on a row of the list box goes to that table.
	m = press(m, "l enter")
	if !strings.Contains(titleLine(m), "users → addresses") {
		t.Fatalf("title %q", titleLine(m))
	}
}

func TestCompositeAndLoop(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "nav_shipment_items_120x40", plain(onTable(s, colorprofile.ANSI, 120, 40, "shipment_items")))
	golden.Assert(t, "nav_employees_120x40", plain(onTable(s, colorprofile.ANSI, 120, 40, "employees")))
	golden.Assert(t, "nav_employees_nocolor", plain(onTable(s, colorprofile.ASCII, 120, 40, "employees")))
}

func TestNarrowChips(t *testing.T) {
	s := loadSQLite(t)
	m := onTable(s, colorprofile.ANSI, 89, 30, "orders")
	golden.Assert(t, "nav_orders_89x30", plain(m))
	golden.Assert(t, "nav_orders_89x30_selected", plain(press(m, "l j enter")))
	golden.Assert(t, "nav_users_89x30", plain(onTable(s, colorprofile.ANSI, 89, 30, "users")))
}

func TestOrders120(t *testing.T) {
	golden.Assert(t, "nav_orders_120x40", plain(onTable(loadSQLite(t), colorprofile.ANSI, 120, 40, "orders")))
}

func TestFilterIsClearedWhenNavigating(t *testing.T) {
	m := onTable(loadSQLite(t), colorprofile.ANSI, 120, 40, "refunds")
	m = press(m, "h enter")
	if strings.Contains(plain(m), "/ refunds") {
		t.Fatalf("filter stayed:\n%s", plain(m))
	}
}

func TestMovingInTheListStartsANewPath(t *testing.T) {
	m := onTable(loadSQLite(t), colorprofile.ANSI, 120, 40, "refunds")
	m = press(m, "h enter t j")
	if strings.Contains(titleLine(m), "→") {
		t.Fatalf("path survived a move in the list: %q", titleLine(m))
	}
}

// No label shows twice in the footer.
func TestFooterLabelsAreUnique(t *testing.T) {
	s := loadSQLite(t)
	a := colorprofile.ANSI
	states := map[string]tea.Model{
		"list":     open(s, a, 160, 40, ""),
		"diagram":  onTable(s, a, 160, 40, "orders"),
		"selected": press(onTable(s, a, 160, 40, "orders"), "l"),
		"path":     press(onTable(s, a, 160, 40, "refunds"), "h enter"),
		"detail":   press(onTable(s, a, 160, 40, "orders"), "c"),
		"detail-t": press(open(s, a, 160, 40, ""), "c"),
		"impact":   press(onTable(s, a, 160, 40, "orders"), "x"),
		"impact-t": press(open(s, a, 160, 40, ""), "x"),
		"filter":   typed(open(s, a, 160, 40, "/"), "ord"),
		"hidden":   press(onTable(s, a, 160, 40, "orders"), "["),
	}
	for name, m := range states {
		seen := map[string]bool{}
		for _, h := range strings.Split(strings.TrimSpace(footer(m)), "  ") {
			h = strings.TrimSpace(h)
			if h == "" {
				continue
			}
			label := h[strings.Index(h+" ", " ")+1:]
			if seen[label] {
				t.Errorf("%s: label %q twice in %q", name, label, footer(m))
			}
			seen[label] = true
		}
	}
}

func TestFooterNamesKeys(t *testing.T) {
	s := loadSQLite(t)
	a := colorprofile.ANSI
	list := footer(open(s, a, 160, 40, ""))
	if !strings.Contains(list, "d diagram") || strings.Contains(list, "d detail") || !strings.Contains(list, "c detail") {
		t.Errorf("list footer: %q", list)
	}
	d := onTable(s, a, 160, 40, "orders")
	if f := footer(d); !strings.Contains(f, "h/j/k/l select") || strings.Contains(f, "enter") || strings.Contains(f, "backspace") {
		t.Errorf("diagram footer: %q", f)
	}
	if f := footer(press(d, "l")); !strings.Contains(f, "enter go to") {
		t.Errorf("selected footer: %q", f)
	}
	if f := footer(press(onTable(s, a, 160, 40, "refunds"), "h enter")); !strings.Contains(f, "esc back") {
		t.Errorf("path footer: %q", f)
	}
}
