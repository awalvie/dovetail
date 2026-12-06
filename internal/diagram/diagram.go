// Package diagram lays out the table view: the focused table in the
// centre, its parents on the left and its children on the right.
//
// Layout is a pure function from the schema, the focused table and a
// size to a glyph grid. It holds no state.
package diagram

import (
	"strconv"
	"strings"

	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/mattn/go-runewidth"
)

// Styles that Layout puts on cells. The caller maps them to a look.
// Zero is plain.
const (
	Dim     glyph.Style = iota + 1 // lines, markers, types
	Focus                          // the focused table
	Cascade                        // ON DELETE CASCADE
	SetNull                        // ON DELETE SET NULL or SET DEFAULT
)

// Options set the drawing characters.
type Options struct {
	// Unicode draws box characters and arrows. Without it the diagram
	// uses ASCII only, and the focused table has a heavy border of
	// # and = because the terminal may show no colour.
	Unicode bool
}

const (
	margin    = 1
	minFocus  = 8  // least width of the name column of the focused table
	minNeigh  = 14 // least width of a neighbour box
	flagWidth = 2  // the U and ? marks
)

type chars struct {
	tl, tr, bl, br, h, v string
	arrow, times, ell    string
}

func charsFor(unicode bool, focus bool) chars {
	switch {
	case !unicode && focus:
		return chars{"#", "#", "#", "#", "=", "#", "<", "x", "~"}
	case !unicode:
		return chars{"+", "+", "+", "+", "-", "|", "<", "x", "~"}
	case focus:
		return chars{"┌", "┐", "└", "┘", "─", "│", "◄", "×", "…"}
	}
	return chars{"┌", "┐", "└", "┘", "─", "│", "◄", "×", "…"}
}

// edge is one foreign key between the focused table and a neighbour.
type edge struct {
	fk       *schema.ForeignKey
	entry    string // the column of the neighbour where the edge ends
	yF, yN   int    // rows: focused table side, neighbour side
	trunkIdx int
}

type neighbour struct {
	t     *schema.Table
	cols  []string // the columns that show in the box
	edges []*edge
	y     int // row of the title
}

func (n *neighbour) height() int { return len(n.cols) + 2 }

// spec is the shape of the rows of one box.
type spec struct{ markW, nameW, typeW int }

func (sp spec) fixed() int {
	w := 1 + flagWidth // space and flags
	if sp.markW > 0 {
		w += sp.markW + 1
	}
	if sp.typeW > 0 {
		w += sp.typeW + 1
	}
	return w
}

// width is the width of a box that holds the rows, with its borders and
// one space on each side.
func (sp spec) width(title string) int {
	return max(4+sp.fixed()+sp.nameW, runewidth.StringWidth(title)+5)
}

type drawer struct {
	s  *schema.Schema
	o  Options
	g  *glyph.Grid
	lk chars
}

// Layout draws the table view of t for a pane w cells wide and h rows
// high. The grid is at least h rows high, and taller when the diagram
// is: the caller scrolls it.
func Layout(s *schema.Schema, t *schema.Table, w, h int, o Options) *glyph.Grid {
	d := &drawer{s: s, o: o, lk: charsFor(o.Unicode, false)}

	parents := d.group(t, true)
	children := d.group(t, false)

	// Rows. The focused table starts under one blank row.
	fy := 1
	rowY := func(name string) int {
		for i, c := range t.Columns {
			if strings.EqualFold(c.Name, name) {
				return fy + 1 + i
			}
		}
		return fy + 1
	}
	stack := func(ns []*neighbour) int {
		y := 1
		for _, n := range ns {
			n.y = y
			y += n.height() + 1
			if len(n.edges) > 1 {
				y++ // room for the ×N note
			}
		}
		return y
	}
	bottom := max(stack(parents), stack(children))
	var pEdges []*edge
	for _, n := range parents {
		for _, e := range n.edges {
			e.yN = n.y + 1 + indexOf(n.cols, e.entry)
			e.yF = rowY(e.fk.Pairs[0].Child)
			pEdges = append(pEdges, e)
		}
	}
	for _, n := range children {
		for _, e := range n.edges {
			e.yN = n.y + 1 + indexOf(n.cols, e.entry)
		}
	}
	rankTrunks(pEdges)
	pkY := fy + 1
	for i, c := range t.Columns {
		if c.PKPos == 1 {
			pkY = fy + 1 + i
		}
	}

	// Widths.
	focusSpec := d.rowSpec(t, columnNames(t), true)
	title := render.Label(d.s, t)
	fw := focusSpec.width(title)
	lw := d.column(parents)
	rw := d.column(children)
	labelL, labelR := labelWidth(parents), labelWidth(children)
	gl, gr := 0, 0
	if len(parents) > 0 {
		gl = labelL + len(pEdges) + 4
	}
	if len(children) > 0 {
		gr = labelR + 4
	}
	total := margin + lw + gl + fw + gr + rw + margin
	cut := func(by *int, floor int) int {
		n := min(max(*by, 0), max(floor, 0))
		*by -= n
		return n
	}
	excess := total - w
	fw -= cut(&excess, fw-(focusSpec.width("")-focusSpec.nameW+min(focusSpec.nameW, minFocus)))
	rw -= cut(&excess, rw-minNeigh)
	lw -= cut(&excess, lw-minNeigh)

	fx := margin + lw + gl
	fr := fx + fw - 1
	cx := fr + 1 + gr

	height := max(h, bottom, fy+len(t.Columns)+3)
	notes := d.notes(t)
	height = max(height, fy+len(t.Columns)+2+len(notes)+1)
	d.g = glyph.New(max(w, fr+1+gr+rw+margin), height)

	// Lines first: text overwrites them.
	for _, e := range pEdges {
		tx := fx - 2 - e.trunkIdx
		pr := margin + lw - 1
		d.g.Line(Dim, glyph.Point{X: fx - 1, Y: e.yF}, glyph.Point{X: tx, Y: e.yF},
			glyph.Point{X: tx, Y: e.yN}, glyph.Point{X: pr + 2, Y: e.yN})
	}
	for _, n := range children {
		for _, e := range n.edges {
			d.g.Line(Dim, glyph.Point{X: fr + 2, Y: pkY}, glyph.Point{X: fr + 2, Y: e.yN},
				glyph.Point{X: cx - 1, Y: e.yN})
		}
	}
	if len(children) > 0 {
		d.g.Link(fr+2, pkY, glyph.W, Dim)
		d.g.Put(fr+1, pkY, d.lk.arrow, Dim)
	}

	// Boxes.
	d.box(fx, fy, fw, title, t, columnNames(t), focusSpec, true)
	for _, n := range parents {
		d.neighbour(n, margin, lw)
		pr := margin + lw - 1
		d.labels(n, pr+3, pr+1)
	}
	for _, n := range children {
		d.neighbour(n, cx, rw)
		d.labels(n, fr+4, -1)
	}
	for i, l := range notes {
		d.g.Put(fx, fy+len(t.Columns)+2+i, l, Dim)
	}
	return d.g
}

// labels writes the ON DELETE rule of each edge of n at x, and an arrow
// at arrowX when that is not negative.
func (d *drawer) labels(n *neighbour, x, arrowX int) {
	done := map[int]bool{}
	for _, e := range n.edges {
		if arrowX >= 0 {
			d.g.Put(arrowX, e.yN, d.lk.arrow, Dim)
		}
		if done[e.yN] {
			continue
		}
		done[e.yN] = true
		text, st := edgeLabel(n, e.yN)
		d.g.Put(x, e.yN, text, st)
	}
}

// edgeLabel is the rule of the edges that end at row y of n. Edges that
// end in the same row share one label.
func edgeLabel(n *neighbour, y int) (string, glyph.Style) {
	var rules []string
	st := Dim
	for _, e := range n.edges {
		if e.yN != y {
			continue
		}
		r := e.fk.OnDelete.String()
		if !contains(rules, r) {
			rules = append(rules, r)
		}
		switch e.fk.OnDelete {
		case schema.Cascade:
			st = Cascade
		case schema.SetNull, schema.SetDefault:
			if st != Cascade {
				st = SetNull
			}
		}
	}
	return strings.Join(rules, "/"), st
}

func labelWidth(ns []*neighbour) int {
	w := 0
	for _, n := range ns {
		for _, e := range n.edges {
			t, _ := edgeLabel(n, e.yN)
			w = max(w, runewidth.StringWidth(t))
		}
	}
	return w
}

// group collects the parents or the children of t, one entry per table,
// in the order the keys appear. Self references and broken keys are not
// edges: notes tell about them.
func (d *drawer) group(t *schema.Table, parents bool) []*neighbour {
	var out []*neighbour
	add := func(nt *schema.Table, fk *schema.ForeignKey, cols []string, entry string) {
		var n *neighbour
		for _, o := range out {
			if o.t.ID == nt.ID {
				n = o
			}
		}
		if n == nil {
			n = &neighbour{t: nt}
			out = append(out, n)
		}
		for _, c := range cols {
			if indexOf(n.cols, c) < 0 {
				n.cols = append(n.cols, c)
			}
		}
		n.edges = append(n.edges, &edge{fk: fk, entry: entry})
	}
	if parents {
		for i := range t.ForeignKeys {
			fk := &t.ForeignKeys[i]
			p := d.s.Tables[fk.Parent]
			if fk.Parent == "" || fk.Parent == t.ID || p == nil || len(fk.Pairs) == 0 {
				continue
			}
			add(p, fk, fk.ParentColumns(), fk.Pairs[0].Parent)
		}
		return out
	}
	for _, in := range d.s.Incoming(t.ID) {
		if in.Child.ID == t.ID || len(in.Key.Pairs) == 0 {
			continue
		}
		add(in.Child, in.Key, in.Key.ChildColumns(), in.Key.Pairs[0].Child)
	}
	return out
}

// notes are the lines under the focused table about keys that have no
// edge: self references and keys with a missing parent.
func (d *drawer) notes(t *schema.Table) []string {
	arrow := "->"
	if d.o.Unicode {
		arrow = "→"
	}
	var out []string
	for _, fk := range t.ForeignKeys {
		cols := "(" + strings.Join(fk.ChildColumns(), ", ") + ")"
		switch {
		case fk.Parent == "" && fk.ParentName != "":
			out = append(out, "missing parent "+fk.ParentName+" "+cols)
		case fk.Parent == t.ID:
			out = append(out, "self reference "+cols+" "+arrow+" ("+strings.Join(fk.ParentColumns(), ", ")+")  "+fk.OnDelete.String())
		}
	}
	return out
}

// rankTrunks gives each parent edge its own vertical line. The shortest
// edges go nearest the focused table, so long edges cross few others.
func rankTrunks(es []*edge) {
	order := append([]*edge(nil), es...)
	for i := 1; i < len(order); i++ { // stable insertion sort
		for j := i; j > 0 && span(order[j]) < span(order[j-1]); j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	for i, e := range order {
		e.trunkIdx = i
	}
}

func span(e *edge) int {
	if e.yF > e.yN {
		return e.yF - e.yN
	}
	return e.yN - e.yF
}

// column returns the width of a column of neighbour boxes.
func (d *drawer) column(ns []*neighbour) int {
	w := 0
	for _, n := range ns {
		w = max(w, d.rowSpec(n.t, n.cols, false).width(render.Label(d.s, n.t)))
	}
	return w
}

func (d *drawer) neighbour(n *neighbour, x, w int) {
	title := render.Label(d.s, n.t)
	d.box(x, n.y, w, title, n.t, n.cols, d.rowSpec(n.t, n.cols, false), false)
	if k := len(n.edges); k > 1 {
		d.g.Put(x+2, n.y+n.height(), d.lk.times+strconv.Itoa(k), Dim)
	}
}

func columnNames(t *schema.Table) []string {
	out := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = c.Name
	}
	return out
}

func (d *drawer) column1(t *schema.Table, name string) *schema.Column {
	for i := range t.Columns {
		if strings.EqualFold(t.Columns[i].Name, name) {
			return &t.Columns[i]
		}
	}
	return nil
}

// marks are the PK and FK marks of a column.
func marks(t *schema.Table, c *schema.Column) string {
	var m []string
	if c.PKPos > 0 {
		m = append(m, "PK")
	}
	for _, fk := range t.ForeignKeys {
		for _, p := range fk.Pairs {
			if strings.EqualFold(p.Child, c.Name) {
				m = append(m, "FK")
				return strings.Join(m, " ")
			}
		}
	}
	return strings.Join(m, " ")
}

// flags are U for a column that is unique alone, and ? for a column
// that may be null. A column in the primary key is already unique.
func flags(t *schema.Table, c *schema.Column) string {
	f := " "
	if c.PKPos == 0 && t.HasUniqueOn([]string{c.Name}) {
		f = "U"
	}
	if c.Nullable {
		return f + "?"
	}
	return f + " "
}

func (d *drawer) rowSpec(t *schema.Table, cols []string, types bool) spec {
	var sp spec
	for _, n := range cols {
		c := d.column1(t, n)
		if c == nil {
			continue
		}
		sp.markW = max(sp.markW, len(marks(t, c)))
		sp.nameW = max(sp.nameW, runewidth.StringWidth(c.Name))
		if types {
			sp.typeW = max(sp.typeW, runewidth.StringWidth(c.Type))
		}
	}
	return sp
}

// box draws a table box at (x, y) of width w. A column that the table
// lacks is skipped.
func (d *drawer) box(x, y, w int, title string, t *schema.Table, cols []string, sp spec, focus bool) {
	lk := charsFor(d.o.Unicode, focus)
	bs := glyph.Style(0)
	if focus {
		bs = Focus
	}
	iw := w - 4
	tt := runewidth.Truncate(title, max(w-5, 0), lk.ell)
	fill := max(w-runewidth.StringWidth(tt)-5, 0)
	d.g.Put(x, y, lk.tl+lk.h+" ", bs)
	d.g.Put(x+3, y, tt, bs)
	d.g.Put(x+3+runewidth.StringWidth(tt), y, " "+strings.Repeat(lk.h, fill)+lk.tr, bs)
	row := 0
	for _, n := range cols {
		c := d.column1(t, n)
		if c == nil {
			continue
		}
		ry := y + 1 + row
		row++
		d.g.Put(x, ry, lk.v, bs)
		d.g.Put(x+w-1, ry, lk.v, bs)
		cx := x + 2
		if sp.markW > 0 {
			d.g.Put(cx, ry, marks(t, c), Dim)
			cx += sp.markW + 1
		}
		nameW := iw - sp.fixed()
		d.g.Put(cx, ry, runewidth.Truncate(c.Name, max(nameW, 0), lk.ell), 0)
		if sp.typeW > 0 {
			d.g.Put(x+w-3-flagWidth-sp.typeW, ry, runewidth.Truncate(c.Type, sp.typeW, lk.ell), Dim)
		}
		d.g.Put(x+w-2-flagWidth, ry, flags(t, c), Dim)
	}
	by := y + 1 + row
	d.g.Put(x, by, lk.bl+strings.Repeat(lk.h, w-2)+lk.br, bs)
}

func indexOf(xs []string, s string) int {
	for i, x := range xs {
		if x == s {
			return i
		}
	}
	return -1
}

func contains(xs []string, s string) bool { return indexOf(xs, s) >= 0 }
