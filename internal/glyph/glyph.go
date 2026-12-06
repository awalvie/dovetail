// Package glyph is a grid of terminal cells. It holds one style per
// cell, places text by display width, and merges crossing lines into
// junctions. Every diagram draws on it.
package glyph

import (
	"strings"

	"github.com/mattn/go-runewidth"
)

// Style is a number the caller maps to a look. Zero is plain.
type Style uint8

// Dir is a direction of a line. Values combine as a bitmask.
type Dir uint8

const (
	N Dir = 1 << iota
	E
	S
	W
)

// Charset gives the glyph for each combination of directions.
type Charset [16]string

// Unicode draws lines with light box characters.
var Unicode = Charset{
	N: "│", S: "│", N | S: "│",
	E: "─", W: "─", E | W: "─",
	S | E: "┌", S | W: "┐", N | E: "└", N | W: "┘",
	N | S | E: "├", N | S | W: "┤", E | W | S: "┬", E | W | N: "┴",
	N | E | S | W: "┼",
}

// ASCII draws lines with - | and +.
var ASCII = Charset{
	N: "|", S: "|", N | S: "|",
	E: "-", W: "-", E | W: "-",
	S | E: "+", S | W: "+", N | E: "+", N | W: "+",
	N | S | E: "+", N | S | W: "+", E | W | S: "+", E | W | N: "+",
	N | E | S | W: "+",
}

type cell struct {
	text  string // set when the cell holds text; empty when it holds lines
	width int    // 2 for the left half of a wide rune; 0 for the right half
	style Style
	mask  Dir
}

// Grid is a w by h grid of cells.
type Grid struct {
	w, h  int
	cells []cell
}

// New returns an empty grid.
func New(w, h int) *Grid {
	return &Grid{w: w, h: h, cells: make([]cell, w*h)}
}

// W and H are the size of the grid in cells.
func (g *Grid) W() int { return g.w }
func (g *Grid) H() int { return g.h }

func (g *Grid) at(x, y int) *cell {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return nil
	}
	return &g.cells[y*g.w+x]
}

// clear empties a cell. If it is half of a wide rune, the other half
// goes too, so a half rune never stays.
func (g *Grid) clear(x, y int) {
	c := g.at(x, y)
	if c == nil {
		return
	}
	switch {
	case c.width == 2:
		if o := g.at(x+1, y); o != nil {
			*o = cell{}
		}
	case c.text != "" && c.width == 0: // right half
		if o := g.at(x-1, y); o != nil && o.width == 2 {
			*o = cell{}
		}
	}
	*c = cell{}
}

// Put writes text from (x, y) to the right. Text beats lines. Text
// outside the grid is cut; a wide rune that does not fit whole is left
// out. It returns the display width of the text it placed.
func (g *Grid) Put(x, y int, s string, st Style) int {
	start := x
	last := -1 // x of the last cell written, for combining marks
	for _, r := range s {
		rw := runewidth.RuneWidth(r)
		if rw == 0 {
			if c := g.at(last, y); c != nil && c.text != "" {
				c.text += string(r)
			}
			continue
		}
		if x >= 0 && x+rw <= g.w && y >= 0 && y < g.h {
			for i := 0; i < rw; i++ {
				g.clear(x+i, y)
			}
			*g.at(x, y) = cell{text: string(r), width: rw, style: st}
			if rw == 2 {
				*g.at(x+1, y) = cell{text: " ", width: 0, style: st}
			}
			last = x
		}
		x += rw
	}
	return x - start
}

// Link adds a line direction to a cell. It does nothing on a text cell.
func (g *Grid) Link(x, y int, d Dir, st Style) {
	if c := g.at(x, y); c != nil && c.text == "" {
		c.mask |= d
		c.style = st
	}
}

// Point is a cell position.
type Point struct{ X, Y int }

// Line draws a path of horizontal and vertical segments.
func (g *Grid) Line(st Style, pts ...Point) {
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		switch {
		case a.Y == b.Y:
			for x := min(a.X, b.X); x < max(a.X, b.X); x++ {
				g.Link(x, a.Y, E, st)
				g.Link(x+1, a.Y, W, st)
			}
		case a.X == b.X:
			for y := min(a.Y, b.Y); y < max(a.Y, b.Y); y++ {
				g.Link(a.X, y, S, st)
				g.Link(a.X, y+1, N, st)
			}
		}
	}
}

// Render returns one string per row. paint wraps a run of text that
// shares a style; it may be nil. Every row has the width of the grid.
func (g *Grid) Render(cs Charset, paint func(Style, string) string) []string {
	out := make([]string, g.h)
	for y := range out {
		var row, run strings.Builder
		var runStyle Style
		flush := func() {
			if run.Len() == 0 {
				return
			}
			if paint != nil && runStyle != 0 {
				row.WriteString(paint(runStyle, run.String()))
			} else {
				row.WriteString(run.String())
			}
			run.Reset()
		}
		for x := 0; x < g.w; x++ {
			c := g.cells[y*g.w+x]
			s, st := " ", Style(0)
			switch {
			case c.text != "":
				if c.width == 0 {
					continue // right half of a wide rune
				}
				s, st = c.text, c.style
			case c.mask != 0:
				s, st = cs[c.mask], c.style
			}
			if st != runStyle {
				flush()
				runStyle = st
			}
			run.WriteString(s)
		}
		flush()
		out[y] = row.String()
	}
	return out
}
