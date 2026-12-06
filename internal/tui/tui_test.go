package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/catalog/sqlite"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/golden"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

func loadSQLite(t *testing.T) *schema.Schema {
	t.Helper()
	db := fixture.SQLite(t, "complex_sqlite.sql")
	s, err := sqlite.Reader{}.Read(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// key turns a key name into a key press message.
func key(name string) tea.Msg {
	switch name {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	}
	r := []rune(name)
	return tea.KeyPressMsg{Code: r[0], Text: name}
}

// open builds a model at a size and sends it keys, one per word.
func open(s *schema.Schema, p colorprofile.Profile, w, h int, keys string) tea.Model {
	var m tea.Model = tui.New(s, tui.Options{Title: "test.db", Profile: p})
	m, _ = m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	for _, k := range strings.Fields(keys) {
		m, _ = m.Update(key(k))
	}
	return m
}

// typed sends a string as one key press per character.
func typed(m tea.Model, text string) tea.Model {
	for _, r := range text {
		m, _ = m.Update(key(string(r)))
	}
	return m
}

// plain is the view with the colour codes removed.
func plain(m tea.Model) string { return ansi.Strip(m.View().Content) + "\n" }

func TestSizes(t *testing.T) {
	s := loadSQLite(t)
	for _, sz := range [][2]int{{120, 40}, {99, 30}, {79, 23}} {
		name := fmt.Sprintf("%dx%d", sz[0], sz[1])
		t.Run(name, func(t *testing.T) {
			golden.Assert(t, "sqlite_"+name, plain(open(s, colorprofile.ANSI, sz[0], sz[1], "")))
		})
	}
}

func TestColourCodes(t *testing.T) {
	m := open(loadSQLite(t), colorprofile.ANSI, 120, 40, "")
	golden.Assert(t, "sqlite_120x40_ansi", m.View().Content+"\n")
}

func TestNoColour(t *testing.T) {
	m := open(loadSQLite(t), colorprofile.ASCII, 120, 40, "")
	got := m.View().Content
	if got != ansi.Strip(got) {
		t.Fatal("NO_COLOR view has colour codes")
	}
	golden.Assert(t, "sqlite_120x40_nocolor", got+"\n")
}

func TestFilter(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 120, 40, "/"), "ord")
	golden.Assert(t, "filter_typing", plain(m))
	m, _ = m.Update(key("enter"))
	golden.Assert(t, "filter_accepted", plain(m))
	m, _ = m.Update(key("/"))
	m, _ = m.Update(key("esc"))
	golden.Assert(t, "filter_cleared", plain(m))
}

func TestDetail(t *testing.T) {
	s := loadSQLite(t)
	for _, name := range []string{"users", "order_items", "LegacyImport", "seller_revenue"} {
		t.Run(name, func(t *testing.T) {
			m := typed(open(s, colorprofile.ANSI, 120, 40, "/"), name)
			m, _ = m.Update(key("enter"))
			m = typed(m, "c")
			golden.Assert(t, "detail_"+name, plain(m))
		})
	}
}

func TestFocusAndScroll(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 100, 24, "/"), "users")
	m, _ = m.Update(key("enter"))
	m = typed(m, "cd")
	golden.Assert(t, "focus_detail", plain(m))
	m = typed(m, "jjjjjjjjjj")
	golden.Assert(t, "focus_detail_scrolled", plain(m))
	m = typed(m, "t")
	golden.Assert(t, "focus_list", plain(m))
}

func TestToggleDetailMode(t *testing.T) {
	m := open(loadSQLite(t), colorprofile.ANSI, 120, 40, "")
	golden.Assert(t, "mode_diagram", plain(m))
	if strings.Contains(plain(m), "COLUMN") {
		t.Fatal("the diagram is not the default")
	}
	m, _ = m.Update(key("c"))
	if !strings.Contains(plain(m), "COLUMN") {
		t.Fatal("c did not bring detail mode")
	}
	m, _ = m.Update(key("c"))
	if strings.Contains(plain(m), "COLUMN") {
		t.Fatal("second c did not bring the diagram back")
	}
}

func TestToggleList(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "list_hidden_120", plain(open(s, colorprofile.ANSI, 120, 40, "[")))
	golden.Assert(t, "list_narrow_99", plain(open(s, colorprofile.ANSI, 99, 30, "")))
	golden.Assert(t, "list_narrow_80_shown", plain(open(s, colorprofile.ANSI, 80, 30, "[")))
}

func TestHelpAndMenu(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "help_list", plain(open(s, colorprofile.ANSI, 120, 40, "?")))
	golden.Assert(t, "help_detail", plain(open(s, colorprofile.ANSI, 120, 40, "d ?")))
	m := open(s, colorprofile.ANSI, 120, 40, "?")
	m, _ = m.Update(key("esc"))
	if strings.Contains(plain(m), "Keys") {
		t.Fatal("esc did not close help")
	}
	golden.Assert(t, "menu", plain(open(s, colorprofile.ANSI, 120, 40, "space")))
	// Run the second item of the menu: focus the detail pane.
	golden.Assert(t, "menu_ran", plain(open(s, colorprofile.ANSI, 120, 40, "space j enter")))
}

func TestQuit(t *testing.T) {
	m := open(loadSQLite(t), colorprofile.ANSI, 120, 40, "")
	_, cmd := m.Update(key("q"))
	if cmd == nil {
		t.Fatal("q gave no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("q did not quit")
	}
}

func TestSmallTerminalIgnoresKeys(t *testing.T) {
	m := open(loadSQLite(t), colorprofile.ANSI, 79, 23, "j ? space")
	golden.Assert(t, "too_small_keys", plain(m))
}

// mixed holds the list features that the SQLite fixture lacks: schemas,
// hubs, partitions, views, isolated tables and unknown row counts.
func mixed() *schema.Schema {
	s := schema.New()
	add := func(sch, name string, k schema.Kind, rows int64, known bool) *schema.Table {
		id := schema.TableID(sch + "." + name)
		t := &schema.Table{ID: id, Schema: sch, Name: name, Kind: k,
			Rows:    schema.RowEstimate{Count: rows, Known: known},
			Columns: []schema.Column{{Name: "id", Type: "bigint", PKPos: 1}}}
		s.Tables[id] = t
		return t
	}
	users := add("public", "users", schema.KindTable, 120000, true)
	users.Columns = append(users.Columns, schema.Column{Name: "state", Type: "status", Nullable: true},
		schema.Column{Name: "ids", Type: "status[]"})
	users.Checks = []schema.Check{{Name: "users_state_ok", Expr: "(state <> 'c')"}}
	users.DeleteTrigger = true
	for i := 0; i < 6; i++ {
		c := add("public", fmt.Sprintf("child_%d", i), schema.KindTable, int64(i*100), i != 5)
		c.ForeignKeys = []schema.ForeignKey{{Parent: users.ID, ParentName: "users",
			Pairs: []schema.ColumnPair{{Child: "id", Parent: "id"}}, Validated: true, Enforced: true}}
	}
	ev := add("audit", "events", schema.KindPartitioned, 2500000, true)
	ev.Partitions = 2
	for i := 0; i < 2; i++ {
		p := add("audit", fmt.Sprintf("events_p%d", i), schema.KindPartition, 10, true)
		p.Parent = ev.ID
	}
	add("public", "revenue", schema.KindView, 0, false)
	add("public", "mat_totals", schema.KindMaterializedView, 0, false)
	add("public", "flags", schema.KindTable, 0, false)
	add("audit", "lonely", schema.KindTable, 5, true)
	s.Enums = []schema.Enum{{Schema: "public", Name: "status", Values: []string{"a", "b"}}}
	return s
}

func TestMixedList(t *testing.T) {
	golden.Assert(t, "mixed_120x40", plain(open(mixed(), colorprofile.ANSI, 120, 40, "")))
	golden.Assert(t, "mixed_nocolor", open(mixed(), colorprofile.ASCII, 120, 40, "").View().Content+"\n")
}

func TestNoForeignKeys(t *testing.T) {
	s := schema.New()
	s.Tables["main.a"] = &schema.Table{ID: "main.a", Name: "a", Columns: []schema.Column{{Name: "id", Type: "int"}}}
	s.Tables["main.b"] = &schema.Table{ID: "main.b", Name: "b", Columns: []schema.Column{{Name: "id", Type: "int"}}}
	golden.Assert(t, "no_fks", plain(open(s, colorprofile.ANSI, 120, 30, "")))
}

func TestEmptySchema(t *testing.T) {
	golden.Assert(t, "empty", plain(open(schema.New(), colorprofile.ANSI, 120, 30, "j d k enter")))
}

func TestEnumsChecksTriggers(t *testing.T) {
	m := typed(open(mixed(), colorprofile.ANSI, 120, 40, "/"), "users")
	m, _ = m.Update(key("enter"))
	m = typed(m, "c")
	golden.Assert(t, "detail_enums_checks", plain(m))
}

// orders is the fixture table with four parent keys and four children.
func TestDiagramOrders(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 120, 40, "/"), "orders")
	m, _ = m.Update(key("enter"))
	golden.Assert(t, "diagram_orders_120x40", plain(m))
	golden.Assert(t, "diagram_orders_120x40_ansi", m.View().Content+"\n")
	m = open(s, colorprofile.ASCII, 120, 40, "/")
	m = typed(m, "orders")
	m, _ = m.Update(key("enter"))
	got := m.View().Content
	if got != ansi.Strip(got) {
		t.Fatal("NO_COLOR diagram has colour codes")
	}
	golden.Assert(t, "diagram_orders_nocolor", got+"\n")
}

func TestDiagramScrolls(t *testing.T) {
	s := schema.New()
	tall := &schema.Table{ID: "main.tall", Name: "tall"}
	for i := 0; i < 40; i++ {
		tall.Columns = append(tall.Columns, schema.Column{Name: fmt.Sprintf("col_%02d", i), Type: "int"})
	}
	s.Tables[tall.ID] = tall
	m := open(s, colorprofile.ANSI, 100, 24, "d")
	top := plain(m)
	golden.Assert(t, "diagram_tall_top", top)
	m = typed(m, "G")
	if plain(m) == top {
		t.Fatal("the diagram did not scroll")
	}
	golden.Assert(t, "diagram_tall_bottom", plain(m))
}
