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
	parentEnd, parentOpt string
	childMany, childOpt  string
	one                  string
}

type boxKind int

const (
	plainBox boxKind = iota
	focusBox
	selectBox
)

func charsFor(unicode bool, k boxKind) chars {
	c := chars{"┌", "┐", "└", "┘", "─", "│", "…", "×", "┼", "○┼", "<", "○<", "┼"}
	if !unicode {
		c = chars{"+", "+", "+", "+", "-", "|", "~", "x", "|", "o|", "<", "o<", "|"}
	}
	switch {
	case k == focusBox && !unicode:
		c.tl, c.tr, c.bl, c.br, c.h, c.v = "#", "#", "#", "#", "=", "#"
	case k == selectBox && unicode:
		c.tl, c.tr, c.bl, c.br, c.h, c.v = "┏", "┓", "┗", "┛", "━", "┃"
	case k == selectBox:
		c.tl, c.tr, c.bl, c.br, c.h, c.v = "*", "*", "*", "*", "-", "!"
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
	loop     bool // self reference: ends on the focused table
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

// parentMark is the crow's foot at the parent end: a bar when the key
// is NOT NULL, a circle and a bar when it can be NULL.
func (e *edge) parentMark(c chars) string {
	if e.nullable() {
		return c.parentOpt
	}
	return c.parentEnd
}

// childMark is the crow's foot at the child end: a bar for a one-to-one
// key, else a foot, with a circle when the key can be NULL.
func (e *edge) childMark(c chars) string {
	switch {
	case e.fk.OneToOne:
		return c.one
	case e.nullable():
		return c.childOpt
	}
	return c.childMany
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
	edges []*edge
	item  int // for a box or chip: its item
	y, h  int
	w     int // natural width
	minW  int // width that cuts no column name
	hardW int // least width at all
	sp    spec
	lw    [3]int // list box: widths of the name, column and rule cells
}

type listRow struct {
	e                *edge
	t                *schema.Table
	name, cols, rule string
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
				rows = append(rows, listRow{e: e, t: n.t, name: render.Label(d.s, n.t), cols: cols, rule: e.fk.OnDelete.String()})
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
		if chips {
			for i, r := range rows {
				sd.blocks = append(sd.blocks, d.chip(r.name+"."+r.cols, []*edge{r.e}, i))
			}
			return sd
		}
		sd.blocks = []*block{d.listBox(rows, parents)}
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
		b.minW = max(sp.floor(), 8)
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

// ruleRank sorts the harshest ON DELETE rule first.
func ruleRank(r schema.Rule) int {
	switch r {
	case schema.Cascade:
		return 0
	case schema.SetNull:
		return 1
	case schema.SetDefault:
		return 2
	case schema.Restrict:
		return 3
	}
	return 4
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

func (d *drawer) listBox(rows []listRow, parents bool) *block {
	title := "children"
	if parents {
		title = "parents"
	}
	b := &block{kind: listBlock, rows: rows, h: len(rows) + 2}
	var nw, cw, rw int
	for i, r := range rows {
		nw = max(nw, runewidth.StringWidth(r.name))
		cw = max(cw, runewidth.StringWidth(r.cols))
		rw = max(rw, runewidth.StringWidth(r.rule))
		r.e.yN = i // made absolute by stack
		b.edges = append(b.edges, r.e)
	}
	b.title = title + " " + itoa(len(rows))
	b.lw = [3]int{nw, cw, rw}
	b.w = max(4+nw+2+cw+2+rw, runewidth.StringWidth(b.title)+5)
	b.minW = max(4+min(nw, minFocus)+2+min(cw, minFocus)+2+rw, runewidth.StringWidth(b.title)+5)
	b.minW = min(b.minW, b.w)
	b.hardW = min(b.minW, max(4+min(nw, 5)+2+min(cw, 5)+2+rw, runewidth.StringWidth(b.title)+5))
	return b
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

// labCells is the width of the label area: the label and a line cell
// on each side, or one line cell when there is no label.
func labCells(lab int) int {
	if lab > 0 {
		return lab + 2
	}
	return 1
}

// labelWidth returns the widest label of a side in three forms: the
// rule with the columns of a composite key, the rule alone, and the
// short rule.
func labelWidth(sd *sideData) (full, rule, short int) {
	if sd.list {
		return
	}
	for _, b := range sd.blocks {
		for _, e := range b.edges {
			f, r, a := labelTexts(b, e.yN)
			full = max(full, runewidth.StringWidth(f))
			rule = max(rule, runewidth.StringWidth(r))
			short = max(short, runewidth.StringWidth(a))
		}
	}
	return
}

// abbr is a short form of a rule, for a narrow pane.
func abbr(r schema.Rule) string {
	switch r {
	case schema.Restrict:
		return "RESTR"
	case schema.Cascade:
		return "CASC"
	case schema.SetDefault:
		return "SET DEF"
	case schema.SetNull:
		return "SET NULL"
	}
	return "NO ACT"
}

// labelTexts are the label of the edges that end in row y of b: the
// rule, with the columns of a composite key; the rule alone; and the
// short rule. Edges that end in the same row share one label.
func labelTexts(b *block, y int) (full, rule, short string) {
	var fs, rs, as []string
	for _, e := range b.edges {
		if e.yN != y {
			continue
		}
		r := e.fk.OnDelete.String()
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
		if a := abbr(e.fk.OnDelete); !contains(as, a) {
			as = append(as, a)
		}
	}
	return strings.Join(fs, "/"), strings.Join(rs, "/"), strings.Join(as, "/")
}

// edgeLabel is the longest form of the label for row y of b that fits
// in w cells, and its style.
func edgeLabel(b *block, y, w int) (string, glyph.Style) {
	full, rule, short := labelTexts(b, y)
	text := short
	for _, c := range []string{rule, full} {
		if runewidth.StringWidth(c) <= w {
			text = c
		}
	}
	text = runewidth.Truncate(text, w, "…")
	st := Dim
	for _, e := range b.edges {
		if e.yN != y {
			continue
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
	return text, st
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
	for _, in := range d.s.Incoming(t.ID) {
		if in.Child.ID == t.ID || len(in.Key.Pairs) == 0 {
			continue
		}
		add(in.Child, in.Child, in.Key, in.Key.ChildColumns(), in.Key.Pairs[0].Child)
	}
	return out
}
