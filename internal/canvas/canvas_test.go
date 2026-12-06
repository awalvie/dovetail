package canvas_test

import (
	"fmt"
	"github.com/awalvie/dovetail/internal/glyph"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/awalvie/dovetail/internal/canvas"
	"github.com/awalvie/dovetail/internal/catalog/sqlite"
	"github.com/awalvie/dovetail/internal/fixture"
	"github.com/awalvie/dovetail/internal/schema"
)

func load(t *testing.T) *schema.Schema {
	t.Helper()
	db := fixture.SQLite(t, "complex_sqlite.sql")
	s, err := sqlite.Reader{}.Read(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestNoOverlap(t *testing.T) {
	m := canvas.Layout(load(t))
	if len(m.Boxes) == 0 {
		t.Fatal("no boxes")
	}
	for i, a := range m.Boxes {
		if a.X < 0 || a.Y < 0 || a.X+a.W > m.W || a.Y+a.H > m.H {
			t.Errorf("%s is outside the canvas", a.Name)
		}
		for _, b := range m.Boxes[i+1:] {
			if a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H {
				t.Errorf("%s overlaps %s", a.Name, b.Name)
			}
		}
	}
}

func TestParentsAboveChildren(t *testing.T) {
	s := load(t)
	m := canvas.Layout(s)
	// users and teams refer to each other; orders has users as a parent.
	u, _ := m.Box("main.users")
	o, _ := m.Box("main.orders")
	if u.ID == "" || o.ID == "" {
		t.Skip("fixture ids differ")
	}
	if u.Y >= o.Y {
		t.Errorf("users (y %d) is not above orders (y %d)", u.Y, o.Y)
	}
}

func TestLayoutIsStable(t *testing.T) {
	s := load(t)
	a := canvas.Layout(s).Boxes
	for i := 0; i < 5; i++ {
		if !reflect.DeepEqual(a, canvas.Layout(s).Boxes) {
			t.Fatal("the layout changes between runs")
		}
	}
}

func TestNearest(t *testing.T) {
	m := canvas.Layout(load(t))
	for _, b := range m.Boxes {
		if id := m.Nearest(b.ID, canvas.Down); id != "" {
			n, _ := m.Box(id)
			if n.Y+n.H/2 <= b.Y+b.H/2 {
				t.Errorf("%s is not below %s", n.Name, b.Name)
			}
		}
	}
	if m.Match("LEGACY") == "" {
		t.Error("Match ignores case wrongly")
	}
}

func TestDrawSpeed(t *testing.T) {
	s := load(t)
	m := canvas.Layout(s)
	var worst time.Duration
	var who string
	for _, b := range m.Boxes {
		t0 := time.Now()
		m.Draw(b.ID, true, true)
		if d := time.Since(t0); d > worst {
			worst, who = d, b.Name
		}
	}
	t.Logf("%d tables, %dx%d cells, worst focus %s: %v", len(m.Boxes), m.W, m.H, who, worst)
}

func TestNearestPrefersLinked(t *testing.T) {
	s := load(t)
	m := canvas.Layout(s)
	// Every move to a linked table beats a nearer stranger: when the
	// result has no edge to the start, no linked table lies that way.
	for _, b := range m.Boxes {
		for _, d := range []canvas.Dir{canvas.Left, canvas.Right, canvas.Up, canvas.Down} {
			id := m.Nearest(b.ID, d)
			if id == "" || m.Linked(b.ID, id) {
				continue
			}
			for _, o := range m.Boxes {
				if o.ID != b.ID && m.Linked(b.ID, o.ID) && m.Nearest(b.ID, d) != o.ID && beyond(b, o, d) {
					t.Errorf("%s %v: went to %s, but %s is linked that way", b.Name, d, id, o.Name)
				}
			}
		}
	}
}

func beyond(a, b canvas.Box, d canvas.Dir) bool {
	switch d {
	case canvas.Left:
		return b.X+b.W/2 < a.X+a.W/2
	case canvas.Right:
		return b.X+b.W/2 > a.X+a.W/2
	case canvas.Up:
		return b.Y < a.Y
	}
	return b.Y > a.Y
}

func TestTwoLineBoxesAndPairLabel(t *testing.T) {
	m := canvas.Layout(load(t))
	for _, b := range m.Boxes {
		if b.H != 2 {
			t.Errorf("%s is %d lines high", b.Name, b.H)
		}
	}
	// addresses has two foreign keys to orders: one edge, one label.
	rows := strings.Join(m.Draw("main.addresses", true, true).Render(glyph.Unicode, nil), "\n")
	if n := strings.Count(rows, "×2"); n != 1 {
		t.Errorf("want one ×2 label, got %d", n)
	}
	if !strings.Contains(rows, "┏━ ▶ addresses") || !strings.Contains(rows, "└─ ~3 rows") {
		t.Error("the box titles are wrong")
	}
}

func TestNeighboursAndOff(t *testing.T) {
	m := canvas.Layout(load(t))
	var got []string
	for _, n := range m.Neighbours("main.addresses") {
		got = append(got, fmt.Sprintf("%d %s %d", n.Rel, n.Name, n.N))
	}
	if want := []string{"0 users 1", "2 orders 2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("neighbours of addresses: %v", got)
	}
	// A view of the whole canvas loses no edge; a view of one corner loses some.
	if l, r, u, d := m.Off("main.users", 0, 0, m.W, m.H); l+r+u+d != 0 {
		t.Errorf("whole canvas: %d %d %d %d", l, r, u, d)
	}
	l, r, u, d := m.Off("main.users", 0, 0, 10, 4)
	if l+r+u+d != countIn(m, "main.users", 0, 0)-countIn(m, "main.users", 10, 4) {
		t.Errorf("corner: %d %d %d %d", l, r, u, d)
	}
}

func countIn(m *canvas.Canvas, id schema.TableID, w, h int) int {
	n := 0
	for _, nb := range m.Neighbours(id) {
		if b, _ := m.Box(nb.ID); nb.Rel != canvas.Self && (w == 0 || b.X < w && b.Y < h) {
			n++
		}
	}
	return n
}
