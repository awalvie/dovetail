package glyph_test

import (
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/mattn/go-runewidth"
)

func draw(g *glyph.Grid) string {
	return strings.Join(g.Render(glyph.Unicode, nil), "\n")
}

func TestJunctions(t *testing.T) {
	g := glyph.New(5, 5)
	g.Line(0, glyph.Point{X: 0, Y: 2}, glyph.Point{X: 4, Y: 2}) // across
	g.Line(0, glyph.Point{X: 2, Y: 0}, glyph.Point{X: 2, Y: 4}) // down: crosses
	g.Line(0, glyph.Point{X: 4, Y: 2}, glyph.Point{X: 4, Y: 4}) // corner at the end
	want := "  │  \n  │  \n──┼─┐\n  │ │\n  │ │"
	if got := draw(g); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func TestTeeJunctions(t *testing.T) {
	p := func(x, y int) glyph.Point { return glyph.Point{X: x, Y: y} }
	cases := []struct {
		want string
		a, b [2]glyph.Point // two lines that meet at (1, 1)
	}{
		{"├", [2]glyph.Point{p(1, 0), p(1, 2)}, [2]glyph.Point{p(1, 1), p(2, 1)}},
		{"┤", [2]glyph.Point{p(1, 0), p(1, 2)}, [2]glyph.Point{p(1, 1), p(0, 1)}},
		{"┬", [2]glyph.Point{p(0, 1), p(2, 1)}, [2]glyph.Point{p(1, 1), p(1, 2)}},
		{"┴", [2]glyph.Point{p(0, 1), p(2, 1)}, [2]glyph.Point{p(1, 1), p(1, 0)}},
	}
	for _, c := range cases {
		g := glyph.New(3, 3)
		g.Line(0, c.a[0], c.a[1])
		g.Line(0, c.b[0], c.b[1])
		if got := g.Render(glyph.Unicode, nil)[1]; !strings.Contains(got, c.want) {
			t.Errorf("want %q in row %q", c.want, got)
		}
	}
}

func TestTextBeatsLines(t *testing.T) {
	g := glyph.New(5, 1)
	g.Put(2, 0, "x", 0)
	g.Line(0, glyph.Point{X: 0, Y: 0}, glyph.Point{X: 4, Y: 0})
	if got := draw(g); got != "──x──" {
		t.Fatalf("got %q", got)
	}
}

func TestASCIIJunctions(t *testing.T) {
	g := glyph.New(3, 3)
	g.Line(0, glyph.Point{X: 0, Y: 1}, glyph.Point{X: 2, Y: 1})
	g.Line(0, glyph.Point{X: 1, Y: 0}, glyph.Point{X: 1, Y: 2})
	if got := strings.Join(g.Render(glyph.ASCII, nil), "\n"); got != " | \n-+-\n | " {
		t.Fatalf("got\n%s", got)
	}
}

func TestWideRunes(t *testing.T) {
	g := glyph.New(6, 1)
	if n := g.Put(1, 0, "日本", 0); n != 4 {
		t.Fatalf("width %d", n)
	}
	row := g.Render(glyph.Unicode, nil)[0]
	if row != " 日本 " || runewidth.StringWidth(row) != 6 {
		t.Fatalf("got %q", row)
	}
	// Overwrite the right half of the first rune: the left half goes.
	g.Put(2, 0, "a", 0)
	if row := g.Render(glyph.Unicode, nil)[0]; row != "  a本 " || runewidth.StringWidth(row) != 6 {
		t.Fatalf("got %q", row)
	}
	// A wide rune at the last cell does not fit and is left out.
	g.Put(5, 0, "日", 0)
	if row := g.Render(glyph.Unicode, nil)[0]; runewidth.StringWidth(row) != 6 {
		t.Fatalf("width of %q", row)
	}
}

func TestClipAndCombining(t *testing.T) {
	g := glyph.New(4, 1)
	g.Put(-2, 0, "abcdef", 0)
	if got := draw(g); got != "cdef" {
		t.Fatalf("got %q", got)
	}
	g = glyph.New(3, 1)
	g.Put(0, 0, "éx", 0) // e + combining acute
	if got := draw(g); got != "éx " {
		t.Fatalf("got %q", got)
	}
}

func TestStyleRuns(t *testing.T) {
	g := glyph.New(4, 1)
	g.Put(1, 0, "ab", 2)
	got := strings.Join(g.Render(glyph.Unicode, func(_ glyph.Style, t string) string { return "<" + t + ">" }), "")
	if got != " <ab> " {
		t.Fatalf("got %q", got)
	}
}
