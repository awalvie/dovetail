package diagram_test

import (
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

func TestOrders(t *testing.T) {
	s := load(t)
	o := table(t, s, "orders")
	g := diagram.Layout(s, o, 90, 36, diagram.Options{Unicode: true})
	golden.Assert(t, "orders_90x36", draw(g, glyph.Unicode))
	g = diagram.Layout(s, o, 90, 36, diagram.Options{})
	golden.Assert(t, "orders_90x36_ascii", draw(g, glyph.ASCII))
}

func TestOrdersContent(t *testing.T) {
	s := load(t)
	got := draw(diagram.Layout(s, table(t, s, "orders"), 120, 36, diagram.Options{Unicode: true}), glyph.Unicode)
	for _, want := range []string{"users", "carts", "addresses", "×2", "order_items", "shipments", "NO ACTION", "CASCADE", "shipping_address_id"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	// cart_id is nullable and unique.
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, "cart_id") && !strings.Contains(l, "U?") {
			t.Errorf("cart_id row lacks U?: %q", l)
		}
	}
}

func TestWidthSafe(t *testing.T) {
	s := load(t)
	for _, name := range []string{"orders", "users", "order_items", "LegacyImport"} {
		for _, w := range []int{60, 78, 90, 120} {
			g := diagram.Layout(s, table(t, s, name), w, 20, diagram.Options{Unicode: true})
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
	g := diagram.Layout(s, table(t, s, "orders"), 90, 5, diagram.Options{Unicode: true})
	if g.H() < 9 {
		t.Fatalf("grid is %d rows: shorter than the table", g.H())
	}
}
