// Package diagram lays out the table view: the focused table in the
// centre, its parents on the left and its children on the right.
//
// Layout is a pure function from the schema, the focused table, a
// selection and a size to a glyph grid. It holds no state.
package diagram

import (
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
	Select                         // the selected neighbour and its edge
)

// Options set the drawing characters.
type Options struct {
	// Unicode draws box characters and crow's-foot marks. Without it
	// the diagram uses ASCII only, and the focused table has a heavy
	// border of # and = because the terminal may show no colour.
	Unicode bool
}

const (
	margin     = 1
	minFocus   = 8  // least width of the name column of the focused table
	flagWidth  = 2  // the U and ? marks
	listMax    = 5  // a side with more neighbours than this is a list box
	chipsBelow = 90 // below this width neighbours are one-line chips
)

// Side is a side of the diagram.
type Side int

const (
	NoSide   Side = iota // the focused table itself
	Parents              // the left side
	Children             // the right side
)

// Selection is the selected neighbour. The zero value selects nothing.
type Selection struct {
	Side  Side
	Index int // index into the Items of the side
}

// Item is one selectable neighbour. A side with a list box has one item
// per foreign key; any other side has one item per table.
type Item struct {
	Table *schema.Table
	Key   *schema.ForeignKey
}

// Items returns the neighbours of t that h/j/k/l can select, in the
// order that Layout draws them, top to bottom.
func Items(s *schema.Schema, t *schema.Table) (parents, children []Item) {
	d := &drawer{s: s}
	return d.side(t, true, false).items, d.side(t, false, false).items
}

// Hub reports whether t has so many children that the diagram folds them
// into a list box: a hub table. Count its children with Schema.Children.
func Hub(s *schema.Schema, t *schema.Table) bool {
	d := &drawer{s: s}
	return len(d.group(t, false)) > listMax
}

// Describe says in one line what the selected edge is: the key, from the
// child columns to the parent columns, and its ON DELETE rule. The rule
// shows nowhere else when the pane is too narrow for edge labels. arrow
// goes between the two ends. It returns "" with no selection.
func Describe(s *schema.Schema, t *schema.Table, sel Selection, arrow string) string {
	parents, children := Items(s, t)
	items := parents
	if sel.Side == Children {
		items = children
	}
	if sel.Side == NoSide || sel.Index < 0 || sel.Index >= len(items) {
		return ""
	}
	fk := items[sel.Index].Key
	child, parent := t, items[sel.Index].Table
	if sel.Side == Children {
		child, parent = parent, child
	}
	return render.Label(s, child) + "." + columnsText(fk.ChildColumns()) + " " + arrow + " " +
		render.Label(s, parent) + "." + columnsText(fk.ParentColumns()) + "  ON DELETE " + fk.OnDelete.String()
}

type drawer struct {
	s  *schema.Schema
	o  Options
	g  *glyph.Grid
	lk chars
}

// Layout draws the table view of t for a pane w cells wide and h rows
// high. The grid is at least h rows high, and taller when the diagram
// is: the caller scrolls it. It also returns the row of the selected
// neighbour, or -1.
func Layout(s *schema.Schema, t *schema.Table, sel Selection, w, h int, o Options) (*glyph.Grid, int) {
	d := &drawer{s: s, o: o, lk: charsFor(o.Unicode, plainBox)}
	chips := w < chipsBelow
	P := d.side(t, true, chips)
	C := d.side(t, false, chips)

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
	pkY := fy + 1
	for i, c := range t.Columns {
		if c.PKPos == 1 {
			pkY = fy + 1 + i
		}
	}
	bottom := max(stack(P), stack(C))

	var pEdges []*edge // edges that end left of the focused table
	for _, b := range P.blocks {
		for _, e := range b.edges {
			e.yF = rowY(e.fk.Pairs[0].Child)
			pEdges = append(pEdges, e)
		}
	}
	for i := range t.ForeignKeys {
		fk := &t.ForeignKeys[i]
		if fk.Parent == t.ID && len(fk.Pairs) > 0 {
			pEdges = append(pEdges, &edge{fk: fk, child: t, loop: true, item: -1,
				yF: rowY(fk.Pairs[0].Child), yN: rowY(fk.Pairs[0].Parent)})
		}
	}
	// A self reference gets the lines nearest the focused table, and the
	// other edges start after them: no edge shares a line with a loop.
	var loops, others []*edge
	for _, e := range pEdges {
		if e.loop {
			loops = append(loops, e)
		} else {
			others = append(others, e)
		}
	}
	rankTrunks(loops)
	rankTrunks(others)
	nloop := 0
	for _, e := range loops {
		nloop = max(nloop, e.trunkIdx+1)
	}
	if nloop > 0 {
		nloop++ // one blank column between loops and the other edges
	}
	for _, e := range others {
		e.trunkIdx += nloop
	}
	ntr := 0
	for _, e := range pEdges {
		ntr = max(ntr, e.trunkIdx+1)
	}

	// Widths. The focused table gets its natural width first. When the
	// pane is too narrow, edge labels shrink, then neighbours, then
	// the focused table.
	focusSpec := d.rowSpec(t, columnNames(t), !chips)
	title := render.Label(d.s, t)
	fw := focusSpec.width(title)
	fwMin := focusSpec.floor() - focusSpec.nameW + min(focusSpec.nameW, minFocus)
	fwHard := focusSpec.floor() - focusSpec.nameW + min(focusSpec.nameW, 3)
	lw, lwMin, lwHard := column(P)
	rw, rwMin, rwHard := column(C)
	labL, labLs := labelWidth(P)
	labR, labRs := labelWidth(C)

	// The marks at the ends of the edges: 1 cell for a bar or a foot,
	// 2 with a circle.
	var pmL, cmL, pmR, cmR int
	for _, e := range pEdges {
		cmL = max(cmL, runewidth.StringWidth(e.childMark(d.lk)))
		if e.loop {
			cmL = max(cmL, runewidth.StringWidth(e.parentMark(d.lk)))
		} else {
			pmL = max(pmL, runewidth.StringWidth(e.parentMark(d.lk)))
		}
	}
	for _, b := range C.blocks {
		for _, e := range b.edges {
			pmR = max(pmR, runewidth.StringWidth(e.parentMark(d.lk)))
			cmR = max(cmR, runewidth.StringWidth(e.childMark(d.lk)))
		}
	}

	gaps := func() (gl, gr int) {
		if ntr > 0 {
			gl = cmL + ntr
		}
		if len(P.blocks) > 0 {
			gl += 1 + pmL + labelArea(labL)
		}
		if len(C.blocks) > 0 {
			gr = 3 + pmR + labelArea(labR) + cmR
		}
		return
	}
	excess := func() int {
		gl, gr := gaps()
		return margin + lw + gl + fw + gr + rw + margin - w
	}
	shrink := func(by *int, floor int) {
		n := min(max(excess(), 0), max(*by-floor, 0))
		*by -= n
	}
	shrink(&labL, labLs) // drop the columns of a composite key
	shrink(&labR, labRs)
	for _, lab := range []*int{&labR, &labL} { // then drop the rules: never cut one
		if excess() > 0 {
			*lab = 0
		}
	}
	shrink(&rw, rwMin) // then the neighbours, up to the key names
	shrink(&lw, lwMin)
	shrink(&fw, fwMin) // then the focused table
	shrink(&rw, rwHard)
	shrink(&lw, lwHard)
	shrink(&fw, fwHard)

	gl, gr := gaps()
	fx := margin + lw + gl
	fr := fx + fw - 1
	cx := fr + 1 + gr
	pr := margin + lw - 1 // right border of the parent boxes
	sx := fr + 2          // the stem of the child edges

	height := max(h, bottom, fy+len(t.Columns)+3)
	notes := d.notes(t)
	height = max(height, fy+len(t.Columns)+2+len(notes)+1)
	d.g = glyph.New(max(w, cx+rw+margin), height)

	// Lines first: text overwrites them. The selected edge goes last
	// so that its style wins where lines cross.
	selRow := -1
	parentLine := func(e *edge, st glyph.Style) {
		tx := fx - cmL - 1 - e.trunkIdx
		x1 := pr + 1
		if e.loop {
			x1 = fx - 1
		}
		d.g.Line(st, glyph.Point{X: fx - 1, Y: e.yF}, glyph.Point{X: tx, Y: e.yF},
			glyph.Point{X: tx, Y: e.yN}, glyph.Point{X: x1, Y: e.yN})
	}
	childLine := func(e *edge, st glyph.Style) {
		d.g.Line(st, glyph.Point{X: sx, Y: pkY}, glyph.Point{X: sx, Y: e.yN}, glyph.Point{X: cx - 1, Y: e.yN})
	}
	selected := func(e *edge, side Side) bool {
		return sel.Side == side && e.item == sel.Index && !e.loop
	}
	for _, e := range pEdges {
		parentLine(e, Dim)
	}
	for _, b := range C.blocks {
		for _, e := range b.edges {
			childLine(e, Dim)
		}
	}
	for _, e := range pEdges {
		if selected(e, Parents) {
			parentLine(e, Select)
		}
	}
	for _, b := range C.blocks {
		for _, e := range b.edges {
			if selected(e, Children) {
				childLine(e, Select)
			}
		}
	}
	if len(C.blocks) > 0 {
		d.g.Line(Dim, glyph.Point{X: fr + 1, Y: pkY}, glyph.Point{X: sx, Y: pkY})
	}

	// Boxes.
	d.box(fx, fy, fw, title, t, columnNames(t), focusSpec, focusBox, Focus)
	for _, b := range P.blocks {
		if y := d.block(b, margin, lw, sel, Parents); y >= 0 {
			selRow = y
		}
	}
	for _, b := range C.blocks {
		if y := d.block(b, cx, rw, sel, Children); y >= 0 {
			selRow = y
		}
	}

	// Marks and labels.
	for _, e := range pEdges {
		st := Dim
		if selected(e, Parents) {
			st = Select
		}
		d.g.Put(fx-1-runewidth.StringWidth(e.childMark(d.lk))+1, e.yF, e.childMark(d.lk), st)
		if e.loop {
			d.g.Put(fx-1-runewidth.StringWidth(e.parentMark(d.lk))+1, e.yN, e.parentMark(d.lk), st)
		}
	}
	d.parentSide(P, pr+2, pmL, labL, sel)
	d.childSide(C, sx+2, pmR, cx, labR, sel)
	for i, l := range notes {
		d.g.Put(fx, fy+len(t.Columns)+2+i, runewidth.Truncate(l, fw, d.lk.ell), Dim)
	}
	return d.g, selRow
}

// parentSide writes the marks and labels at the parent boxes. The
// marks start at px, pm cells wide.
func (d *drawer) parentSide(sd *sideData, px, pm, lab int, sel Selection) {
	for _, b := range sd.blocks {
		d.ends(b, px, px+pm+1, lab, sel.Side == Parents, sel)
	}
}

// childSide writes the marks and labels at the child boxes.
func (d *drawer) childSide(sd *sideData, px, pm, cx, lab int, sel Selection) {
	for _, b := range sd.blocks {
		d.ends(b, px, px+pm+1, lab, sel.Side == Children, sel)
		for _, e := range b.edges {
			st := Dim
			if sel.Side == Children && e.item == sel.Index {
				st = Select
			}
			m := e.childMark(d.lk)
			d.g.Put(cx-runewidth.StringWidth(m), e.yN, m, st)
		}
	}
}

// ends writes the parent mark at px and the label at lx for the edges
// of a block. Edges that end in one row share the label.
func (d *drawer) ends(b *block, px, lx, lab int, onSide bool, sel Selection) {
	done := map[int]bool{}
	for _, e := range b.edges {
		st := Dim
		if onSide && e.item == sel.Index {
			st = Select
		}
		d.g.Put(px, e.yN, rowParentMark(b, e.yN, d.lk), st)
		if lab == 0 || done[e.yN] {
			continue
		}
		done[e.yN] = true
		text, rst := edgeLabel(b, e.yN, lab)
		if st == Select {
			rst = Select
		}
		d.g.Put(lx, e.yN, text, rst)
	}
}

// rowParentMark is the mark at the parent end of the edges that end in
// row y. A key that can be NULL wins.
func rowParentMark(b *block, y int, c chars) string {
	m := ""
	for _, e := range b.edges {
		if e.yN != y {
			continue
		}
		if mk := e.parentMark(c); m == "" || e.nullable() {
			m = mk
		}
	}
	return m
}

// rankTrunks gives each left edge a vertical line. The shortest edges
// go nearest the focused table, so long edges cross few others. Edges
// that share no row share a line.
func rankTrunks(es []*edge) {
	order := append([]*edge(nil), es...)
	for i := 1; i < len(order); i++ { // stable insertion sort
		for j := i; j > 0 && span(order[j]) < span(order[j-1]); j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	var placed [][]*edge // the edges on each line
	for _, e := range order {
		idx := -1
		for i, on := range placed {
			free := true
			for _, o := range on {
				if min(e.yF, e.yN) <= max(o.yF, o.yN) && min(o.yF, o.yN) <= max(e.yF, e.yN) {
					free = false
				}
			}
			if free {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = len(placed)
			placed = append(placed, nil)
		}
		placed[idx] = append(placed[idx], e)
		e.trunkIdx = idx
	}
}

func span(e *edge) int {
	if e.yF > e.yN {
		return e.yF - e.yN
	}
	return e.yN - e.yF
}

// notes are the lines under the focused table about keys that the
// edges do not tell: self references and keys with a missing parent.
func (d *drawer) notes(t *schema.Table) []string {
	loop := ""
	if d.o.Unicode {
		loop = "↺ "
	}
	var out []string
	for _, fk := range t.ForeignKeys {
		switch {
		case fk.Parent == "" && fk.ParentName != "":
			out = append(out, "missing parent "+fk.ParentName+" ("+strings.Join(fk.ChildColumns(), ", ")+")")
		case fk.Parent == t.ID:
			out = append(out, loop+"self "+columnsText(fk.ChildColumns())+"  "+fk.OnDelete.String())
		}
	}
	return out
}

func columnNames(t *schema.Table) []string {
	out := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = c.Name
	}
	return out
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
