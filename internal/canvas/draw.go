package canvas

import (
	"container/heap"
	"sort"

	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/schema"
)

// Draw draws the whole canvas on a grid. Only the focused table gets
// edges. A table that is not a neighbour of the focused table is dim.
func (m *Canvas) Draw(focus schema.TableID, unicode bool) *glyph.Grid {
	g := glyph.New(m.W, m.H)
	edges := m.edgesOf(focus)
	near := map[schema.TableID]bool{focus: true}
	for _, e := range edges {
		near[e.parent], near[e.child] = true, true
	}
	obstacle := make([]bool, m.W*m.H)
	for _, b := range m.Boxes {
		st := diagram.Dim
		switch {
		case b.ID == focus:
			st = diagram.Focus
		case near[b.ID]:
			st = 0
		}
		drawBox(g, b, b.ID == focus, unicode, st)
		for y := b.Y; y < b.Y+b.H; y++ {
			for x := b.X; x < b.X+b.W; x++ {
				obstacle[y*m.W+x] = true
			}
		}
	}
	r := &router{w: m.W, h: m.H, obstacle: obstacle, used: make([]glyph.Dir, m.W*m.H)}
	manyMark, oneMark := "▼", "┼"
	if !unicode {
		manyMark, oneMark = "v", "+"
	}
	// Edges between the same two tables run side by side, and they go
	// first, while there is room.
	type pair struct{ p, c schema.TableID }
	count := map[pair]int{}
	for _, e := range edges {
		if e.parent != e.child {
			count[pair{e.parent, e.child}]++
		}
	}
	sort.SliceStable(edges, func(i, j int) bool {
		return count[pair{edges[i].parent, edges[i].child}] > 1 && count[pair{edges[j].parent, edges[j].child}] <= 1
	})
	bundles := map[pair][][]glyph.Point{}
	for _, e := range edges {
		pb, _ := m.Box(e.parent)
		cb, _ := m.Box(e.child)
		if e.parent == e.child {
			loop(g, pb, unicode)
			continue
		}
		pr := pair{e.parent, e.child}
		var path []glyph.Point
		if n := count[pr]; n > 1 {
			if _, done := bundles[pr]; !done {
				bundles[pr] = r.bundle(pb, cb, n)
			}
			if b := bundles[pr]; len(b) > 0 {
				path, bundles[pr] = b[0], b[1:]
				if len(bundles[pr]) == 0 {
					bundles[pr] = nil
				}
				r.record(path)
			}
		}
		if path == nil {
			path = r.route(pb, cb)
		}
		if path == nil {
			continue
		}
		g.Line(diagram.Focus, corners(path)...)
		g.Put(path[0].X, path[0].Y, oneMark, diagram.Focus)
		end := manyMark
		if e.one {
			end = oneMark
		}
		last := path[len(path)-1]
		g.Put(last.X, last.Y, end, diagram.Focus)
	}
	return g
}

// loop draws a self reference as a short hook on the right of the box.
func loop(g *glyph.Grid, b Box, unicode bool) {
	x, y := b.X+b.W, b.Y+1
	many, one := "◀", "┼"
	if !unicode {
		many, one = "<", "+"
	}
	g.Line(diagram.Focus, glyph.Point{X: x, Y: y}, glyph.Point{X: x + 2, Y: y},
		glyph.Point{X: x + 2, Y: y + 1}, glyph.Point{X: x, Y: y + 1})
	g.Put(x, y, one, diagram.Focus)
	g.Put(x, y+1, many, diagram.Focus)
}

func drawBox(g *glyph.Grid, b Box, focus, unicode bool, st glyph.Style) {
	tl, tr, bl, br, h, v := "┌", "┐", "└", "┘", "─", "│"
	switch {
	case focus && unicode:
		tl, tr, bl, br, h, v = "┏", "┓", "┗", "┛", "━", "┃"
	case focus:
		tl, tr, bl, br, h, v = "#", "#", "#", "#", "=", "#"
	case !unicode:
		tl, tr, bl, br, h, v = "+", "+", "+", "+", "-", "|"
	}
	for x := 1; x < b.W-1; x++ {
		g.Put(b.X+x, b.Y, h, st)
		g.Put(b.X+x, b.Y+b.H-1, h, st)
	}
	g.Put(b.X, b.Y, tl, st)
	g.Put(b.X+b.W-1, b.Y, tr, st)
	g.Put(b.X, b.Y+b.H-1, bl, st)
	g.Put(b.X+b.W-1, b.Y+b.H-1, br, st)
	for y := 1; y < b.H-1; y++ {
		g.Put(b.X, b.Y+y, v, st)
		g.Put(b.X+b.W-1, b.Y+y, v, st)
	}
	g.Put(b.X+2, b.Y+1, b.Name, st)
	g.Put(b.X+2, b.Y+2, b.Rows, st)
}

// edge is one foreign key of the focused table, drawn from the parent
// down to the child.
type edge struct {
	parent, child schema.TableID
	one           bool
}

// edgesOf lists the foreign keys that leave and enter a table.
func (m *Canvas) edgesOf(id schema.TableID) []edge {
	t, ok := m.s.Tables[id]
	if !ok {
		return nil
	}
	var out []edge
	for _, fk := range t.ForeignKeys {
		if _, ok := m.by[fk.Parent]; ok {
			out = append(out, edge{fk.Parent, id, fk.OneToOne})
		}
	}
	for _, in := range m.s.Incoming(id) {
		if in.Child.ID == id {
			continue // the loop is in the first list
		}
		if _, ok := m.by[in.Child.ID]; ok {
			out = append(out, edge{id, in.Child.ID, in.Key.OneToOne})
		}
	}
	return out
}

// corners reduces a path of cells to its end points and its turns.
func corners(p []glyph.Point) []glyph.Point {
	out := []glyph.Point{p[0]}
	for i := 1; i < len(p)-1; i++ {
		if p[i].X-p[i-1].X != p[i+1].X-p[i].X || p[i].Y-p[i-1].Y != p[i+1].Y-p[i].Y {
			out = append(out, p[i])
		}
	}
	return append(out, p[len(p)-1])
}

// router finds paths for edges on the cells between the boxes. An edge
// may cross another edge at a right angle but never run along it, so
// two edges never share a line.
type router struct {
	w, h     int
	obstacle []bool
	used     []glyph.Dir
}

var (
	steps = [4]glyph.Dir{glyph.N, glyph.E, glyph.S, glyph.W}
	dx    = [4]int{0, 1, 0, -1}
	dy    = [4]int{-1, 0, 1, 0}
)

func opposite(d glyph.Dir) glyph.Dir {
	switch d {
	case glyph.N:
		return glyph.S
	case glyph.S:
		return glyph.N
	case glyph.E:
		return glyph.W
	}
	return glyph.E
}

type item struct{ state, cost int }
type queue []item

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	return q[i].cost < q[j].cost || (q[i].cost == q[j].cost && q[i].state < q[j].state)
}
func (q queue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)   { *q = append(*q, x.(item)) }
func (q *queue) Pop() any     { o := *q; v := o[len(o)-1]; *q = o[:len(o)-1]; return v }
func (r *router) free(x, y int) bool {
	return x >= 0 && y >= 0 && x < r.w && y < r.h && !r.obstacle[y*r.w+x]
}

// route finds a path from below the parent box to above the child box.
// The first cell and the last cell are for the marks; the path leaves
// the parent and enters the child straight down. It records the path.
func (r *router) route(p, c Box) []glyph.Point {
	const turn, cross = 4, 6
	target := map[int]int{} // cell -> x of the end mark
	for x := c.X + 1; x < c.X+c.W-1; x++ {
		q, q2 := c.Y-1, c.Y-2
		if r.free(x, q) && r.free(x, q2) && r.used[q*r.w+x] == 0 && r.used[q2*r.w+x] == 0 {
			target[q2*r.w+x] = x
		}
	}
	dist := map[int]int{}
	prev := map[int]int{}
	var pq queue
	state := func(x, y, d int) int { return (y*r.w+x)*4 + d }
	for x := p.X + 1; x < p.X+p.W-1; x++ {
		a, a2 := p.Y+p.H, p.Y+p.H+1
		if r.free(x, a) && r.free(x, a2) && r.used[a*r.w+x] == 0 && r.used[a2*r.w+x] == 0 {
			s := state(x, a2, 2)
			dist[s], prev[s] = 0, -1
			heap.Push(&pq, item{s, 0})
		}
	}
	end := -1
	for pq.Len() > 0 {
		it := heap.Pop(&pq).(item)
		if it.cost > dist[it.state] {
			continue
		}
		cell, d := it.state/4, it.state%4
		x, y := cell%r.w, cell/r.w
		if _, ok := target[cell]; ok {
			end = it.state
			break
		}
		for nd := 0; nd < 4; nd++ {
			if nd == (d+2)%4 {
				continue
			}
			here := r.used[cell]
			if here != 0 && nd != d {
				continue // on a crossing: go straight on
			}
			nx, ny := x+dx[nd], y+dy[nd]
			if !r.free(nx, ny) {
				continue
			}
			cost := 1
			if nd != d {
				cost += turn
			}
			if u := r.used[ny*r.w+nx]; u != 0 {
				straightNS := u == glyph.N|glyph.S && (nd == 1 || nd == 3)
				straightEW := u == glyph.E|glyph.W && (nd == 0 || nd == 2)
				if !straightNS && !straightEW {
					continue
				}
				cost += cross
			}
			s := state(nx, ny, nd)
			if old, ok := dist[s]; !ok || it.cost+cost < old {
				dist[s], prev[s] = it.cost+cost, it.state
				heap.Push(&pq, item{s, it.cost + cost})
			}
		}
	}
	if end < 0 {
		return nil
	}
	var rev []glyph.Point
	for s := end; s >= 0; s = prev[s] {
		cell := s / 4
		rev = append(rev, glyph.Point{X: cell % r.w, Y: cell / r.w})
	}
	path := make([]glyph.Point, 0, len(rev)+2)
	ex := target[end/4]
	path = append(path, glyph.Point{X: rev[len(rev)-1].X, Y: p.Y + p.H})
	for i := len(rev) - 1; i >= 0; i-- {
		path = append(path, rev[i])
	}
	path = append(path, glyph.Point{X: ex, Y: c.Y - 1})
	r.record(path)
	return path
}

// record marks the cells of a path as used.
func (r *router) record(path []glyph.Point) {
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		for k, d := range steps {
			if b.X-a.X == dx[k] && b.Y-a.Y == dy[k] {
				r.used[a.Y*r.w+a.X] |= d
				r.used[b.Y*r.w+b.X] |= opposite(d)
			}
		}
	}
	for _, q := range []glyph.Point{path[0], path[len(path)-1]} {
		r.used[q.Y*r.w+q.X] = glyph.N | glyph.E | glyph.S | glyph.W
	}
}

// bundle lays out n paths between the same two boxes, side by side: they
// never cross each other. The paths are straight down when the boxes
// overlap, else nested Z shapes. It returns nil if there is no room.
func (r *router) bundle(p, c Box, n int) [][]glyph.Point {
	sy, ey := p.Y+p.H, c.Y-1 // the rows of the marks
	pLo, pHi := p.X+1, p.X+p.W-2
	cLo, cHi := c.X+1, c.X+c.W-2
	var paths [][]glyph.Point
	switch lo, hi := max(pLo, cLo), min(pHi, cHi); {
	case hi-lo+1 >= n: // straight down
		for i := 0; i < n; i++ {
			paths = append(paths, zig(sy, ey, lo+i, sy+1, lo+i))
		}
	case pHi < cLo || cHi < pLo:
		right := pHi < cLo
		if ey-2 < sy+n { // rows sy+1 to ey-2 hold the turns
			return nil
		}
		if cHi-cLo+1 < n || pHi-pLo+1 < n {
			return nil
		}
		for i := 0; i < n; i++ {
			// Path 0 is the outer one: highest, and nearest the far side.
			if right {
				paths = append(paths, zig(sy, ey, pHi-i, sy+1+i, cLo+n-1-i))
			} else {
				paths = append(paths, zig(sy, ey, pLo+i, sy+1+i, cHi-n+1+i))
			}
		}
	default:
		return nil
	}
	for _, path := range paths {
		if !r.fits(path) {
			return nil
		}
	}
	return paths
}

// zig is the path down from row y0 at x0 to row ty, across to tx, and down
// to row y1. All its cells are listed.
func zig(y0, y1, x0, ty, tx int) []glyph.Point {
	var path []glyph.Point
	for y := y0; y <= ty; y++ {
		path = append(path, glyph.Point{X: x0, Y: y})
	}
	for x := x0; x != tx; {
		if x < tx {
			x++
		} else {
			x--
		}
		path = append(path, glyph.Point{X: x, Y: ty})
	}
	for y := ty + 1; y <= y1; y++ {
		path = append(path, glyph.Point{X: tx, Y: y})
	}
	return path
}

// fits reports whether a path can use its cells: they are free, the ends
// and the turns are unused, and it crosses other paths at right angles.
func (r *router) fits(path []glyph.Point) bool {
	for i, q := range path {
		if !r.free(q.X, q.Y) {
			return false
		}
		u := r.used[q.Y*r.w+q.X]
		if u == 0 {
			continue
		}
		if i < 2 || i >= len(path)-2 {
			return false
		}
		a, b := path[i-1], path[i+1]
		switch {
		case a.X == b.X && u == glyph.E|glyph.W: // goes straight down across a line
		case a.Y == b.Y && u == glyph.N|glyph.S: // goes straight across a line
		default:
			return false
		}
	}
	return true
}
