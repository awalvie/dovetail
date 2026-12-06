package diagram

import (
	"sort"
	"strings"

	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/mattn/go-runewidth"
)

type chars struct {
	tl, tr, bl, br, h, v string
	ell, times           string
}

type boxKind int

const (
	plainBox boxKind = iota
	focusBox
	selectBox
)

func charsFor(unicode bool, k boxKind) chars {
	set := glyph.SetFor(unicode)
	f := set.Light
	if k == focusBox && !unicode {
		f = set.Heavy
	}
	c := chars{ell: set.Ellipsis, times: set.Times,
		tl: f.TL, tr: f.TR, bl: f.BL, br: f.BR, h: f.H, v: f.V}
	if k == selectBox {
		if unicode {
			c.tl, c.tr, c.bl, c.br, c.h, c.v = set.Heavy.TL, set.Heavy.TR, set.Heavy.BL, set.Heavy.BR, set.Heavy.H, set.Heavy.V
		} else {
			c.tl, c.tr, c.bl, c.br, c.h, c.v = "*", "*", "*", "*", "-", "!"
		}
	}
	return c
}

// edge is one foreign key between the focused table and a neighbour.
type edge struct {
	fk       *schema.ForeignKey
	child    *schema.Table // the table that owns the key
	entry    string        // the column of the neighbour where the edge ends
	item     int           // index of the item that holds the edge
	yF, yN   int           // rows: focused table side, neighbour side
	trunkIdx int
}

// nullable is true when the key can be NULL: any column may be.
func (e *edge) nullable() bool {
	for _, p := range e.fk.Pairs {
		for _, c := range e.child.Columns {
			if strings.EqualFold(c.Name, p.Child) && c.Nullable {
				return true
			}
		}
	}
	return false
}

type blockKind int

const (
	boxBlock blockKind = iota
	chipBlock
	listBlock
)

// block is one box, chip or list box in a column of neighbours.
type block struct {
	kind  blockKind
	t     *schema.Table
	cols  []string // the columns that show in a box
	title string
	rows  []listRow // the rows of a list box
	more  int       // list box: rows cut, told by a last line
	edges []*edge
	item  int // for a box or chip: its item
	y, h  int
	w     int // natural width
	minW  int // width that cuts no column name
	hardW int // least width at all
	sp    spec
	lw    [3]int // list box: widths of the name, column and rule cells
	ow    int    // list box: width of the 1:1 cell, 0 when no row has one
	lmin  [4]int // list box: least widths of the name and column cells, soft then hard
}

type listRow struct {
	e                     *edge
	t                     *schema.Table
	name, cols, one, rule string
}

type sideData struct {
	list   bool
	blocks []*block
	items  []Item
}

// neighbour is a table on one side with the keys that join it.
type neighbour struct {
	t     *schema.Table
	cols  []string
	edges []*edge
}

// side builds the blocks and the items of one side of t.
func (d *drawer) side(t *schema.Table, parents, chips bool) *sideData {
	ns := d.group(t, parents)
	sd := &sideData{}
	if len(ns) > listMax {
		sd.list = true
		var rows []listRow
		for _, n := range ns {
			for _, e := range n.edges {
				cols := columnsText(e.fk.ChildColumns())
				if e.nullable() {
					cols += " ?"
				}
				one := ""
				if e.fk.OneToOne {
					one = "1:1"
				}
				rows = append(rows, listRow{e: e, t: n.t, name: render.Label(d.s, n.t), cols: cols,
					one: one, rule: render.DeleteWord(e.fk)})
			}
		}
		sort.SliceStable(rows, func(i, j int) bool {
			a, b := rows[i], rows[j]
			if ra, rb := ruleRank(a.e.fk.OnDelete), ruleRank(b.e.fk.OnDelete); ra != rb {
				return ra < rb
			}
			if a.name != b.name {
				return a.name < b.name
			}
			return a.cols < b.cols
		})
		for i, r := range rows {
			r.e.item = i
			sd.items = append(sd.items, Item{Table: r.t, Key: r.e.fk})
		}
		// A box taller than the pane cuts its last rows, but never the
		// selected one.
		shown := len(rows)
		if d.cap > 0 && shown > d.cap {
			shown = d.cap - 1 // the last line tells how many are cut
			if (parents && d.sel.Side == Parents) || (!parents && d.sel.Side == Children) {
				shown = max(shown, d.sel.Index+1)
			}
			if shown >= len(rows)-1 {
				shown = len(rows)
			}
		}
		sd.blocks = []*block{d.listBox(rows[:shown], len(rows)-shown, len(ns), parents)}
		return sd
	}
	for i, n := range ns {
		for _, e := range n.edges {
			e.item = i
		}
		sd.items = append(sd.items, Item{Table: n.t, Key: n.edges[0].fk})
		title := render.Label(d.s, n.t)
		if len(n.edges) > 1 {
			title += " " + d.lk.times + itoa(len(n.edges))
		}
		if chips {
			sd.blocks = append(sd.blocks, d.chip(title, n.edges, i))
			continue
		}
		sp := d.rowSpec(n.t, n.cols, false)
		b := &block{kind: boxBlock, t: n.t, cols: n.cols, title: title, edges: n.edges, item: i, sp: sp}
		b.h = len(n.cols) + 2
		b.w = sp.width(title)
		b.minW = max(sp.floor(), 8, runewidth.StringWidth(title)+5) // keep the title
		b.hardW = min(b.minW, max(4+sp.fixed()+3, 8))
		for _, e := range n.edges {
			e.yN = max(indexOf(n.cols, e.entry), 0) // made absolute by stack
		}
		sd.blocks = append(sd.blocks, b)
	}
	return sd
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func columnsText(cols []string) string {
	if len(cols) == 1 {
		return cols[0]
	}
	return "(" + strings.Join(cols, ", ") + ")"
}

// ruleRank sorts the harshest ON DELETE rule first. NO ACTION and RESTRICT
// both block.
func ruleRank(r schema.Rule) int {
	switch r {
	case schema.Cascade:
		return 0
	case schema.SetNull:
		return 1
	case schema.SetDefault:
		return 2
	}
	return 3
}

func (d *drawer) chip(text string, edges []*edge, item int) *block {
	b := &block{kind: chipBlock, title: text, edges: edges, item: item, h: 1}
	b.w = runewidth.StringWidth(text) + 4
	b.minW = min(b.w, 9)
	b.hardW = min(b.w, 7)
	for _, e := range edges {
		e.yN = 0 // made absolute by stack
	}
	return b
}

// listBox builds a list box of rows. more rows are cut, and n is the
// number of tables in the whole list.
func (d *drawer) listBox(rows []listRow, more, n int, parents bool) *block {
	title := "children"
	if parents {
		title = "parents"
	}
	b := &block{kind: listBlock, rows: rows, more: more, h: len(rows) + 2}
	if more > 0 {
		b.h++
	}
	var nw, cw, ow, rw int
	for i, r := range rows {
		nw = max(nw, runewidth.StringWidth(r.name))
		cw = max(cw, runewidth.StringWidth(r.cols))
		ow = max(ow, runewidth.StringWidth(r.one))
		rw = max(rw, runewidth.StringWidth(r.rule))
		r.e.yN = i // made absolute by stack
		b.edges = append(b.edges, r.e)
	}
	b.title = title + " " + itoa(n)
	titleW := runewidth.StringWidth(b.title) + 5
	if more > 0 {
		titleW = max(titleW, runewidth.StringWidth(d.moreText(more))+4)
	}
	// Names come first. Cut the cols, then drop the 1:1 marks, then cut
	// the names. The rule stays whole.
	cwMin, nwMin := listFloors(rows, nw, cw, minFocus)
	cwHard, nwHard := listFloors(rows, nw, cw, 5)
	b.lw = [3]int{nw, cw, rw}
	b.ow = ow
	b.lmin = [4]int{nwMin, cwMin, nwHard, cwHard}
	b.w = max(listNeed(nw, cw, ow, rw), titleW)
	b.minW = min(max(listNeed(nwMin, cwMin, 0, rw), titleW), b.w)
	b.hardW = min(max(listNeed(nwHard, cwHard, 0, rw), titleW), b.minW)
	return b
}

// moreText is the last line of a list box that cuts rows.
func (d *drawer) moreText(n int) string {
	arrow := "v"
	if d.o.Unicode {
		arrow = "↓"
	}
	return arrow + " " + itoa(n) + " more"
}

// listNeed is the width of a list box with the given cells: borders and
// a space inside each, and two spaces between the cells.
func listNeed(nw, cw, ow, rw int) int {
	w := 4 + nw + 2 + cw + 2 + rw
	if ow > 0 {
		w += ow + 2
	}
	return w
}

// listFloors returns the least widths of the cols cell and the name cell
// at which no two rows look the same. A cell is cut to floor, and
// further only if rows stay apart.
func listFloors(rows []listRow, nw, cw, floor int) (cwMin, nwMin int) {
	apart := func(nw, cw int) bool {
		seen := map[string]bool{}
		for _, r := range rows {
			k := runewidth.Truncate(r.name, nw, "…") + "\x00" + runewidth.Truncate(r.cols, cw, "…")
			if seen[k] {
				return false
			}
			seen[k] = true
		}
		return true
	}
	cwMin = cw
	for w := min(cw, floor); w < cw; w++ {
		if apart(nw, w) {
			cwMin = w
			break
		}
	}
	nwMin = nw
	for w := min(nw, floor); w < nw; w++ {
		if apart(w, cwMin) {
			nwMin = w
			break
		}
	}
	return
}

// listWidths returns the widths of the name, cols, 1:1 and rule cells of
// a list box w cells wide. A 1:1 width of 0 means the marks are dropped.
// The rule is never cut.
func listWidths(b *block, w int) (nw, cw, ow, rw int) {
	nw, cw, ow, rw = b.lw[0], b.lw[1], b.ow, b.lw[2]
	over := listNeed(nw, cw, ow, rw) - w
	if over > 0 {
		n := min(over, cw-b.lmin[1])
		cw, over = cw-n, over-n
	}
	if over > 0 && ow > 0 {
		over, ow = over-(ow+2), 0
	}
	if over > 0 {
		n := min(over, nw-b.lmin[0])
		nw, over = nw-n, over-n
	}
	if over > 0 { // still too wide: cut to the hard floors
		n := min(over, cw-b.lmin[3])
		cw, over = cw-n, over-n
	}
	if over > 0 {
		n := min(over, nw-b.lmin[2])
		nw, over = nw-n, over-n
	}
	if over > 0 { // as a last resort, cut the names
		nw = max(nw-over, 1)
	}
	return
}

// stack gives the blocks of a side their rows, and returns the bottom.
func stack(sd *sideData) int {
	y := 1
	for _, b := range sd.blocks {
		b.y = y
		for _, e := range b.edges {
			switch b.kind {
			case chipBlock:
				e.yN = y
			default:
				e.yN += y + 1 // yN held the row inside the box
			}
		}
		y += b.h
		if b.kind != chipBlock {
			y++
		}
	}
	return y
}

// column returns the natural width of a column of blocks, the width that
// cuts no key name, and the width at which it cuts most.
func column(sd *sideData) (nat, least, hard int) {
	for _, b := range sd.blocks {
		nat, least, hard = max(nat, b.w), max(least, b.minW), max(hard, b.hardW)
	}
	return
}

// labelArea is the width of the label area: the label and a line cell
// on each side, or one line cell when there is no label.
func labelArea(lab int) int {
	if lab > 0 {
		return lab + 2
	}
	return 1
}

// labelWidth returns the widest label of a side in two forms: the rule
// with the columns of a composite key, and the rule alone.
func labelWidth(sd *sideData) (full, rule int) {
	if sd.list {
		return
	}
	for _, b := range sd.blocks {
		for _, e := range b.edges {
			f, r := labelTexts(b, e.yN)
			full = max(full, runewidth.StringWidth(f))
			rule = max(rule, runewidth.StringWidth(r))
		}
	}
	return
}

// labelTexts are the label of the edges that end in row y of b: the
// rule, with the columns of a composite key; and the rule alone. Edges
// that end in the same row share one label. A rule is never shortened:
// when there is no room, the label goes, and the status line of the
// selected edge tells the rule.
func labelTexts(b *block, y int) (full, rule string) {
	var fs, rs []string
	for _, e := range b.edges {
		if e.yN != y {
			continue
		}
		r := render.DeleteWord(e.fk)
		if e.fk.OneToOne {
			r = "1:1 " + r
		}
		f := r
		if len(e.fk.Pairs) > 1 {
			f = columnsText(e.fk.ChildColumns()) + " " + r
		}
		if !contains(fs, f) {
			fs = append(fs, f)
		}
		if !contains(rs, r) {
			rs = append(rs, r)
		}
	}
	return strings.Join(fs, "/"), strings.Join(rs, "/")
}

// edgeLabel is the longest form of the label for row y of b that fits
// in w cells, and its style. It is empty when no form fits.
func edgeLabel(b *block, y, w int) (string, glyph.Style) {
	full, rule := labelTexts(b, y)
	text := ""
	for _, c := range []string{rule, full} {
		if runewidth.StringWidth(c) <= w {
			text = c
		}
	}
	st := Dim
	for _, e := range b.edges {
		if e.yN != y {
			continue
		}
		if rs := ruleStyle(e.fk.OnDelete); rs == Cascade || (rs == SetNull && st != Cascade) {
			st = rs
		}
	}
	return text, st
}

// ruleStyle is the style of an ON DELETE rule: removes is red, nulls and
// sets default are yellow, blocks is dim.
func ruleStyle(r schema.Rule) glyph.Style {
	switch r {
	case schema.Cascade:
		return Cascade
	case schema.SetNull, schema.SetDefault:
		return SetNull
	}
	return Dim
}

// group collects the parents or the children of t, one entry per table,
// in the order the keys appear. Self references and broken keys are not
// edges: notes tell about them.
func (d *drawer) group(t *schema.Table, parents bool) []*neighbour {
	var out []*neighbour
	add := func(nt, child *schema.Table, fk *schema.ForeignKey, cols []string, entry string) {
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
		n.edges = append(n.edges, &edge{fk: fk, child: child, entry: entry})
	}
	if parents {
		for i := range t.ForeignKeys {
			fk := &t.ForeignKeys[i]
			p := d.s.Tables[fk.Parent]
			if fk.Parent == "" || fk.Parent == t.ID || p == nil || len(fk.Pairs) == 0 {
				continue
			}
			add(p, t, fk, fk.ParentColumns(), fk.Pairs[0].Parent)
		}
		return out
	}
	for _, in := range d.s.Children(t.ID) {
		if len(in.Key.Pairs) == 0 {
			continue
		}
		add(in.Child, in.Child, in.Key, in.Key.ChildColumns(), in.Key.Pairs[0].Child)
	}
	return out
}
