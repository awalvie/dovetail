package diagram_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/catalog/sqlite"
	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/golden"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/mattn/go-runewidth"
)

func load(t *testing.T) *schema.Schema {
	t.Helper()
	s, err := sqlite.Reader{}.Read(t.Context(), fixture.SQLite(t, "complex_sqlite.sql"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func table(t *testing.T, s *schema.Schema, name string) *schema.Table {
	t.Helper()
	ts := s.Find(name)
	if len(ts) != 1 {
		t.Fatalf("want one table %q, got %d", name, len(ts))
	}
	return ts[0]
}

func draw(g *glyph.Grid, cs glyph.Charset) string {
	rows := g.Render(cs, nil)
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	return strings.Join(rows, "\n") + "\n"
}

// lay draws the table view of a table as text.
func lay(t *testing.T, s *schema.Schema, name string, sel diagram.Selection, w int, unicode bool) string {
	t.Helper()
	g, _ := diagram.Layout(s, table(t, s, name), sel, w, 30, diagram.Options{Unicode: unicode})
	if unicode {
		return draw(g, glyph.Unicode)
	}
	return draw(g, glyph.ASCII)
}

func TestOrders(t *testing.T) {
	s := load(t)
	golden.Assert(t, "orders_90", lay(t, s, "orders", diagram.Selection{}, 90, true))
	golden.Assert(t, "orders_90_ascii", lay(t, s, "orders", diagram.Selection{}, 90, false))
	golden.Assert(t, "orders_120", lay(t, s, "orders", diagram.Selection{}, 120, true))
}

func TestOrdersContent(t *testing.T) {
	s := load(t)
	got := lay(t, s, "orders", diagram.Selection{}, 120, true)
	for _, want := range []string{"users", "carts", "addresses ×2", "order_items", "shipments", "blocks", "removes", "shipping_address_id"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "\n  ×2") {
		t.Errorf("the count floats under a box:\n%s", got)
	}
	// cart_id is nullable and unique.
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, "cart_id") && !(strings.Contains(l, "uniq") && strings.Contains(l, "?")) {
			t.Errorf("cart_id row lacks uniq and ?: %q", l)
		}
	}
}

// The focused table keeps its names and types while labels and
// neighbours can still shrink.
func TestFocusedTableIsNotCut(t *testing.T) {
	s := load(t)
	for _, w := range []int{120, 110} {
		got := lay(t, s, "orders", diagram.Selection{}, w, true)
		for _, want := range []string{"shipping_address_id", "billing_address_id", "bigint"} {
			if !strings.Contains(got, want) {
				t.Errorf("w=%d: missing %q in\n%s", w, want, got)
			}
		}
		if strings.Contains(got, "…") && strings.Contains(got, "address…") {
			t.Errorf("w=%d: a column is cut\n%s", w, got)
		}
	}
}

func TestNeighbourKeysAreNotCut(t *testing.T) {
	s := load(t)
	got := lay(t, s, "orders", diagram.Selection{}, 120, true)
	if !strings.Contains(got, "order_id") || strings.Contains(got, "orde…") {
		t.Errorf("a neighbour key is cut:\n%s", got)
	}
}

func TestHubListBox(t *testing.T) {
	s := load(t)
	got := lay(t, s, "users", diagram.Selection{}, 120, true)
	golden.Assert(t, "users_120", got)
	if !strings.Contains(got, "children ") {
		t.Errorf("no list box:\n%s", got)
	}
	// One row per FK, harshest rule first.
	ix := func(s string) int { return strings.Index(got, s) }
	if !(ix("addresses ") < ix("lead_id") && ix("lead_id") < ix("uploader_id")) {
		t.Errorf("rows not sorted by rule:\n%s", got)
	}
	golden.Assert(t, "users_120_selected", lay(t, s, "users", diagram.Selection{Side: diagram.Children, Index: 2}, 120, true))
}

func TestCompositeKey(t *testing.T) {
	s := load(t)
	got := lay(t, s, "shipment_items", diagram.Selection{}, 120, true)
	golden.Assert(t, "shipment_items_120", got)
	if n := strings.Count(got, "(order_id, line_no)"); n != 1 {
		t.Errorf("composite label shows %d times:\n%s", n, got)
	}
}

func TestSelfReferenceLoop(t *testing.T) {
	s := load(t)
	got := lay(t, s, "employees", diagram.Selection{}, 120, true)
	golden.Assert(t, "employees_120", got)
	golden.Assert(t, "employees_120_ascii", lay(t, s, "employees", diagram.Selection{}, 120, false))
	if !strings.Contains(got, "↻ self") {
		t.Errorf("no loop:\n%s", got)
	}
}

func TestChipsBelow90(t *testing.T) {
	s := load(t)
	got := lay(t, s, "orders", diagram.Selection{}, 89, true)
	golden.Assert(t, "orders_89_chips", got)
	if !strings.Contains(got, "[ users ]") || strings.Contains(got, "bigint") {
		t.Errorf("want chips and no type column:\n%s", got)
	}
	golden.Assert(t, "orders_89_chips_selected", lay(t, s, "orders", diagram.Selection{Side: diagram.Parents, Index: 1}, 89, true))
	golden.Assert(t, "users_89_chips", lay(t, s, "users", diagram.Selection{}, 89, true))
}

// Lines join boxes: no crow's feet, no circles, no arrowheads.
func TestNoEdgeMarks(t *testing.T) {
	s := load(t)
	for _, name := range []string{"orders", "users", "employees", "shipment_items"} {
		for _, w := range []int{89, 120} {
			got := lay(t, s, name, diagram.Selection{}, w, true)
			if strings.ContainsAny(got, "○<▶▼◀▲↺") {
				t.Errorf("%s at %d has an edge mark:\n%s", name, w, got)
			}
		}
	}
	asc := lay(t, s, "orders", diagram.Selection{}, 120, false)
	if strings.ContainsAny(asc, "○┼×…◄") {
		t.Errorf("ASCII diagram holds Unicode:\n%s", asc)
	}
}

// 1:1 shows for a full unique key only; a partial index does not count.
func TestOneToOneMark(t *testing.T) {
	s := load(t)
	got := lay(t, s, "orders", diagram.Selection{}, 120, true)
	if !strings.Contains(got, "1:1 blocks") {
		t.Errorf("invoices lacks 1:1:\n%s", got)
	}
	if n := strings.Count(got, "1:1"); n != 2 { // invoices and carts
		t.Errorf("%d 1:1 marks, want 2:\n%s", n, got)
	}
	users := lay(t, s, "users", diagram.Selection{}, 120, true)
	golden.Assert(t, "orders_marks", got)
	for _, l := range strings.Split(users, "\n") {
		if strings.Contains(l, "user_profiles") && !strings.Contains(l, "1:1") {
			t.Errorf("user_profiles row lacks 1:1: %q", l)
		}
		if strings.Contains(l, "addresses") && strings.Contains(l, "1:1") {
			t.Errorf("addresses row has 1:1: %q", l)
		}
	}
}

// The children box counts tables, not keys: messages holds two keys.
func TestChildrenCountsTables(t *testing.T) {
	s := load(t)
	got := lay(t, s, "users", diagram.Selection{}, 120, true)
	n := s.ChildTables(table(t, s, "users").ID)
	if n >= len(s.Children(table(t, s, "users").ID)) {
		t.Fatal("fixture has no table with two keys to users")
	}
	if !strings.Contains(got, "children "+itoa(n)+" ") {
		t.Errorf("want children %d:\n%s", n, got)
	}
}

// A box taller than the pane cuts its last rows and says how many.
func TestListBoxCut(t *testing.T) {
	s := load(t)
	u := table(t, s, "users")
	g, _ := diagram.Layout(s, u, diagram.Selection{}, 120, 12, diagram.Options{Unicode: true})
	got := draw(g, glyph.Unicode)
	rows := len(s.Incoming(u.ID)) - len(selfKeys(u))
	if !strings.Contains(got, "↓ ") || !strings.Contains(got, " more") {
		t.Fatalf("no more line:\n%s", got)
	}
	golden.Assert(t, "users_120_cut", got)
	// The selected row stays in view.
	g, row := diagram.Layout(s, u, diagram.Selection{Side: diagram.Children, Index: rows - 1}, 120, 12, diagram.Options{Unicode: true})
	got = draw(g, glyph.Unicode)
	if row < 0 || strings.Contains(got, " more") {
		t.Fatalf("row %d, selection last:\n%s", row, got)
	}
}

func selfKeys(t *schema.Table) []int {
	var out []int
	for i, fk := range t.ForeignKeys {
		if fk.Parent == t.ID {
			out = append(out, i)
		}
	}
	return out
}

func itoa(n int) string { return strconv.Itoa(n) }

// A narrow list box cuts the column name, never the rule.
func TestListBoxKeepsRule(t *testing.T) {
	s := load(t)
	for w := 70; w <= 120; w += 2 {
		got := lay(t, s, "users", diagram.Selection{}, w, true)
		for _, l := range strings.Split(got, "\n") {
			if strings.Contains(l, "uploader") || strings.Contains(l, "attachments") {
				if !strings.Contains(l, "blocks") {
					t.Fatalf("w=%d: rule dropped: %q\n%s", w, l, got)
				}
			}
		}
	}
}

func TestItems(t *testing.T) {
	s := load(t)
	p, c := diagram.Items(s, table(t, s, "orders"))
	if len(p) != 3 || len(c) != 4 { // addresses holds two keys in one item
		t.Fatalf("orders: %d parents, %d children", len(p), len(c))
	}
	p, c = diagram.Items(s, table(t, s, "users"))
	if len(c) < 6 {
		t.Fatalf("users: %d children, want a list box", len(c))
	}
	_ = p
}

func TestWidthSafe(t *testing.T) {
	s := load(t)
	for _, name := range []string{"orders", "users", "order_items", "LegacyImport", "employees", "shipment_items"} {
		for _, w := range []int{60, 78, 89, 90, 120} {
			g, _ := diagram.Layout(s, table(t, s, name), diagram.Selection{Side: diagram.Children, Index: 0}, w, 20, diagram.Options{Unicode: true})
			for _, row := range g.Render(glyph.Unicode, nil) {
				if got := runewidth.StringWidth(row); got != g.W() {
					t.Fatalf("%s at %d: row width %d, grid %d", name, w, got, g.W())
				}
			}
		}
	}
}

func TestTallTableGrowsGrid(t *testing.T) {
	s := load(t)
	g, _ := diagram.Layout(s, table(t, s, "orders"), diagram.Selection{}, 90, 5, diagram.Options{Unicode: true})
	if g.H() < 9 {
		t.Fatalf("grid is %d rows: shorter than the table", g.H())
	}
}

func TestSelectionRow(t *testing.T) {
	s := load(t)
	_, row := diagram.Layout(s, table(t, s, "orders"), diagram.Selection{}, 120, 30, diagram.Options{Unicode: true})
	if row != -1 {
		t.Fatalf("row %d with no selection", row)
	}
	_, row = diagram.Layout(s, table(t, s, "orders"), diagram.Selection{Side: diagram.Children, Index: 1}, 120, 30, diagram.Options{Unicode: true})
	if row < 0 {
		t.Fatal("no row for the selection")
	}
}

// A rule is whole or absent: never CASC, NO ACT and the like.
func TestRulesAreNeverShortened(t *testing.T) {
	s := load(t)
	for _, name := range []string{"orders", "users", "addresses"} {
		for w := 70; w <= 130; w += 3 {
			got := lay(t, s, name, diagram.Selection{}, w, true)
			for _, bad := range []string{"remov ", "remov─", "block ", "block─", "block…", "null ", "nulls…", "sets ", "sets─"} {
				if strings.Contains(got, bad) {
					t.Fatalf("%s at %d has %q:\n%s", name, w, bad, got)
				}
			}
		}
	}
}

// The status line of the selected edge says the rule, whatever the width.
func TestDescribe(t *testing.T) {
	s := load(t)
	u := table(t, s, "users")
	_, children := diagram.Items(s, u)
	if len(children) < 4 {
		t.Fatal("users has too few children")
	}
	got := diagram.Describe(s, u, diagram.Selection{Side: diagram.Children, Index: 3}, "->")
	if !strings.Contains(got, "ON DELETE ") || !strings.Contains(got, "-> users.id") {
		t.Fatalf("got %q", got)
	}
	if diagram.Describe(s, u, diagram.Selection{}, "->") != "" {
		t.Fatal("text with no selection")
	}
}
