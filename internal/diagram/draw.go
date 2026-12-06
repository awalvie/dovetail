package diagram

import (
	"strings"

	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/mattn/go-runewidth"
)

// block draws one block of neighbours at x, w cells wide. It returns
// the row of the selection when the block holds it, else -1.
func (d *drawer) block(b *block, x, w int, sel Selection, side Side) int {
	on := sel.Side == side
	marker := ">"
	if d.o.Unicode {
		marker = "▶"
	}
	switch b.kind {
	case chipBlock:
		// A chip is as wide as its name, and ends where the box would.
		text := runewidth.Truncate(b.title, max(w-4, 0), d.lk.ell)
		if side == Parents {
			x += w - 4 - runewidth.StringWidth(text)
		}
		pad := ""
		open, st := " ", glyph.Style(0)
		row := -1
		if on && b.item == sel.Index {
			open, st, row = marker, Select, b.y
		}
		d.g.Put(x, b.y, "["+open+text+pad+" ]", st)
		return row
	case listBlock:
		return d.list(b, x, w, sel, on, marker)
	}
	k, st := plainBox, glyph.Style(0)
	row := -1
	if on && b.item == sel.Index {
		k, st, row = selectBox, Select, b.y
	}
	d.box(x, b.y, w, b.title, b.t, b.cols, b.sp, k, st)
	return row
}

// list draws a list box: one row per foreign key.
func (d *drawer) list(b *block, x, w int, sel Selection, on bool, marker string) int {
	d.frame(x, b.y, w, len(b.rows), b.title, plainBox, 0)
	nw, cw, rw := b.lw[0], b.lw[1], b.lw[2]
	over := 4 + nw + 2 + cw + 2 + rw - w
	cut := func(v *int, floor int) {
		n := min(max(over, 0), max(*v-floor, 0))
		*v -= n
		over -= n
	}
	cut(&nw, minFocus)
	cut(&cw, minFocus)
	cut(&nw, 5)
	cut(&cw, 5)
	selRow := -1
	for i, r := range b.rows {
		y := b.y + 1 + i
		st := glyph.Style(0)
		if on && i == sel.Index {
			d.g.Put(x+1, y, marker, Select)
			st, selRow = Select, y
		}
		d.g.Put(x+2, y, runewidth.Truncate(r.name, nw, d.lk.ell), st)
		d.g.Put(x+2+nw+2, y, runewidth.Truncate(r.cols, cw, d.lk.ell), Dim)
		rs := Dim
		switch r.e.fk.OnDelete {
		case schema.Cascade:
			rs = Cascade
		case schema.SetNull, schema.SetDefault:
			rs = SetNull
		}
		d.g.Put(x+2+nw+2+cw+2, y, r.rule, rs)
	}
	return selRow
}

// spec is the shape of the rows of one box.
type spec struct{ markW, nameW, typeW, flagW int }

func (sp spec) fixed() int {
	w := sp.flagW
	if sp.typeW > 0 {
		w += sp.typeW
		if sp.flagW > 0 {
			w++ // space between the type and the flags
		}
	}
	if sp.flagW > 0 || sp.typeW > 0 {
		w++ // space after the name
	}
	if sp.markW > 0 {
		w += sp.markW + 1
	}
	return w
}

// floor is the width of a box that cuts nothing from its rows.
func (sp spec) floor() int { return 4 + sp.fixed() + sp.nameW }

// width is the width of a box that holds the rows, with its borders and
// one space on each side.
func (sp spec) width(title string) int {
	return max(sp.floor(), runewidth.StringWidth(title)+5)
}

// column1 finds a column by name, ignoring case.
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
		if strings.TrimSpace(flags(t, c)) != "" {
			sp.flagW = flagWidth
		}
		if types {
			sp.typeW = max(sp.typeW, runewidth.StringWidth(c.Type))
		}
	}
	return sp
}

// frame draws the border and the title of a box with n rows inside.
func (d *drawer) frame(x, y, w, n int, title string, k boxKind, bs glyph.Style) chars {
	lk := charsFor(d.o.Unicode, k)
	tt := runewidth.Truncate(title, max(w-5, 0), lk.ell)
	fill := max(w-runewidth.StringWidth(tt)-5, 0)
	d.g.Put(x, y, lk.tl+lk.h+" ", bs)
	d.g.Put(x+3, y, tt, bs)
	d.g.Put(x+3+runewidth.StringWidth(tt), y, " "+strings.Repeat(lk.h, fill)+lk.tr, bs)
	for i := 0; i < n; i++ {
		d.g.Put(x, y+1+i, lk.v, bs)
		d.g.Put(x+w-1, y+1+i, lk.v, bs)
	}
	d.g.Put(x, y+1+n, lk.bl+strings.Repeat(lk.h, w-2)+lk.br, bs)
	return lk
}

// box draws a table box at (x, y) of width w. A column that the table
// lacks is skipped.
func (d *drawer) box(x, y, w int, title string, t *schema.Table, cols []string, sp spec, k boxKind, bs glyph.Style) {
	var have []*schema.Column
	for _, n := range cols {
		if c := d.column1(t, n); c != nil {
			have = append(have, c)
		}
	}
	lk := d.frame(x, y, w, len(have), title, k, bs)
	iw := w - 4
	for i, c := range have {
		ry := y + 1 + i
		cx := x + 2
		if sp.markW > 0 {
			d.g.Put(cx, ry, marks(t, c), Dim)
			cx += sp.markW + 1
		}
		nameW := iw - sp.fixed()
		d.g.Put(cx, ry, runewidth.Truncate(c.Name, max(nameW, 0), lk.ell), 0)
		if sp.typeW > 0 {
			tx := x + w - 2 - sp.flagW - sp.typeW
			if sp.flagW > 0 {
				tx--
			}
			d.g.Put(tx, ry, runewidth.Truncate(c.Type, sp.typeW, lk.ell), Dim)
		}
		if sp.flagW > 0 {
			d.g.Put(x+w-2-sp.flagW, ry, flags(t, c), Dim)
		}
	}
}
