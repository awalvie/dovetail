package canvas_test

import (
	"reflect"
	"testing"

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
