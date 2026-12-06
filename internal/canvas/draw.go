package canvas

import (
	"container/heap"
	"fmt"

	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/glyph"
	"github.com/awalvie/dovetail/internal/schema"
)

// Draw draws the whole canvas on a grid. The edges of the focused table
// are drawn in the focus style, on top. With dim set, every other edge
// is drawn too, dim, in the room that the focus edges leave. A table
// that is not a neighbour of the focused table is dim.
func (m *Canvas) Draw(focus schema.TableID, unicode, dim bool) *glyph.Grid {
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
	// The focus edges route first, so they get the best paths. The dim
	// edges take what is left, and draw first, under the focus edges.
	hot := m.routeAll(r, edges)
	var cold []routed
	if dim {
		cold = m.routeAll(r, m.otherEdges(focus))
	}
	m.paint(g, cold, unicode, diagram.Dim)
	m.paint(g, hot, unicode, diagram.Focus)
	label(g, r, hot, unicode, diagram.Focus)
	label(g, r, cold, unicode, diagram.Dim)
	return g
}

// label writes the count of an edge that stands for several foreign
// keys, beside a vertical run, as near the child as it fits. It skips the
// label when no free cells lie beside the edge.
func label(g *glyph.Grid, r *router, rs []routed, unicode bool, st glyph.Style) {
	for _, e := range rs {
		if e.e.n < 2 || e.path == nil {
			continue
		}
		text := fmt.Sprintf("%s%d", glyph.SetFor(unicode).Times, e.e.n)
		w := len([]rune(text))
		free := func(x, y int) bool { return r.free(x, y) && r.used[y*r.w+x] == 0 }
	run:
		for i := len(e.path) - 2; i > 0; i-- {
			if e.path[i-1].X != e.path[i].X || e.path[i+1].X != e.path[i].X {
				continue // not on a straight vertical run
			}
			y, ex := e.path[i].Y, e.path[i].X
			for _, x := range []int{ex + 2, ex - 1 - w} {
				ok := free(x-1, y) && free(x+w, y)
				for k := 0; k < w && ok; k++ {
					ok = free(x+k, y)
				}
				if !ok {
					continue
				}
				g.Put(x, y, text, st)
				for k := -1; k <= w; k++ {
					r.used[y*r.w+x+k] = glyph.N | glyph.E | glyph.S | glyph.W
				}
				break run
			}
		}
	}
}

// routed is an edge with its path. The path is nil for a loop, or when
// no room is left.
type routed struct {
	e    edge
	path []glyph.Point
}

// routeAll finds the paths of edges.
func (m *Canvas) routeAll(r *router, edges []edge) []routed {
	out := make([]routed, 0, len(edges))
	for _, e := range edges {
		if e.parent == e.child {
			out = append(out, routed{e: e})
			continue
		}
		pb, _ := m.Box(e.parent)
		cb, _ := m.Box(e.child)
		out = append(out, routed{e, r.route(pb, cb)})
	}
	return out
}

// paint draws routed edges: lines only, with no mark at either end.
func (m *Canvas) paint(g *glyph.Grid, rs []routed, unicode bool, st glyph.Style) {
	for _, r := range rs {
		if r.e.parent == r.e.child {
			pb, _ := m.Box(r.e.parent)
			loop(g, pb, unicode, st)
			continue
		}
		if r.path == nil {
			continue
		}
		g.Line(st, corners(r.path)...)
	}
}

// otherEdges lists one edge for each pair of tables that does not
// include the focused table. N counts the foreign keys of the pair.
func (m *Canvas) otherEdges(focus schema.TableID) []edge {
	type pair struct{ p, c schema.TableID }
	at := map[pair]int{}
	var out []edge
	for _, b := range m.Boxes {
		if b.ID == focus {
			continue
		}
		for _, fk := range m.s.Tables[b.ID].ForeignKeys {
			if _, ok := m.by[fk.Parent]; !ok || fk.Parent == focus {
				continue
			}
			k := pair{fk.Parent, b.ID}
			if i, ok := at[k]; ok {
				out[i].n++
				continue
			}
			at[k] = len(out)
			out = append(out, edge{fk.Parent, b.ID, 1})
		}
	}
	return out
}

// loop draws a self reference as a short hook on the right of the box,
// with the ↻ mark ("o" in ASCII) in it.
func loop(g *glyph.Grid, b Box, unicode bool, st glyph.Style) {
	x, y := b.X+b.W, b.Y+1
	mark := "↻"
	if !unicode {
		mark = "o"
	}
	g.Line(st, glyph.Point{X: x, Y: y}, glyph.Point{X: x + 2, Y: y},
		glyph.Point{X: x + 2, Y: y + 1}, glyph.Point{X: x, Y: y + 1})
	g.Put(x+1, y, mark, st)
}

// drawBox draws a box of two lines: the name in the top border, the row
// count in the bottom border. The focused box is heavy and has a marker.
func drawBox(g *glyph.Grid, b Box, focus, unicode bool, st glyph.Style) {
	set := glyph.SetFor(unicode)
	f := set.Light
	name := b.Name
	if focus {
		f = set.Heavy
		mark := ">"
		if unicode {
			mark = "▶"
		}
		name = mark + " " + name
	}
	bot := b.Y + b.H - 1
	for x := 1; x < b.W-1; x++ {
		g.Put(b.X+x, b.Y, f.H, st)
		g.Put(b.X+x, bot, f.H, st)
	}
	g.Put(b.X, b.Y, f.TL, st)
	g.Put(b.X+b.W-1, b.Y, f.TR, st)
	g.Put(b.X, bot, f.BL, st)
	g.Put(b.X+b.W-1, bot, f.BR, st)
	g.Put(b.X+2, b.Y, " "+name+" ", st)
	if b.Rows != "" {
		g.Put(b.X+2, bot, " ", st)
		g.Put(b.X+3, bot, b.Rows, diagram.Dim)
		g.Put(b.X+3+len([]rune(b.Rows)), bot, " ", st)
	}
}

// edge is one foreign key, drawn from the parent down to the child.
type edge struct {
	parent, child schema.TableID
	n             int // foreign keys between the two tables
}

// edgesOf lists the edges that leave and enter a table: one for each
// other table, even when two foreign keys join them.
func (m *Canvas) edgesOf(id schema.TableID) []edge {
	t, ok := m.s.Tables[id]
	if !ok {
		return nil
	}
	var out []edge
	at := map[edgeKey]int{}
	add := func(p, c schema.TableID) {
		k := edgeKey{p, c}
		if i, ok := at[k]; ok {
			out[i].n++
			return
		}
		at[k] = len(out)
		out = append(out, edge{p, c, 1})
	}
	for _, fk := range t.ForeignKeys {
		if _, ok := m.by[fk.Parent]; ok {
			add(fk.Parent, id)
		}
	}
	for _, in := range m.s.Incoming(id) {
		if in.Child.ID == id {
			continue // the loop is in the first list
		}
		if _, ok := m.by[in.Child.ID]; ok {
			add(id, in.Child.ID)
		}
	}
	return out
}

type edgeKey struct{ p, c schema.TableID }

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
	// Search state for route, kept between calls. A cell of dist is
	// valid only when its seen value is gen.
	dist, prev []int32
	seen       []uint32
	gen        uint32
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
	n := r.w * r.h * 4
	if len(r.dist) != n {
		r.dist, r.prev, r.seen = make([]int32, n), make([]int32, n), make([]uint32, n)
	}
	r.gen++
	get := func(s int) (int, bool) {
		if r.seen[s] != r.gen {
			return 0, false
		}
		return int(r.dist[s]), true
	}
	set := func(s, d, p int) { r.seen[s], r.dist[s], r.prev[s] = r.gen, int32(d), int32(p) }
	// The estimate is the grid distance to the target row and columns.
	// It never says more than the true cost, so the path is still the
	// cheapest.
	lo, hi, ty := r.w, -1, c.Y-2
	for cell := range target {
		lo, hi = min(lo, cell%r.w), max(hi, cell%r.w)
	}
	est := func(x, y int) int {
		d := y - ty
		if d < 0 {
			d = -d
		}
		return d + max(0, lo-x, x-hi)
	}
	var pq queue
	state := func(x, y, d int) int { return (y*r.w+x)*4 + d }
	for x := p.X + 1; x < p.X+p.W-1; x++ {
		a, a2 := p.Y+p.H, p.Y+p.H+1
		if r.free(x, a) && r.free(x, a2) && r.used[a*r.w+x] == 0 && r.used[a2*r.w+x] == 0 {
			s := state(x, a2, 2)
			set(s, 0, -1)
			heap.Push(&pq, item{s, est(x, a2)})
		}
	}
	end := -1
	for pq.Len() > 0 && len(target) > 0 {
		it := heap.Pop(&pq).(item)
		cell, d := it.state/4, it.state%4
		x, y := cell%r.w, cell/r.w
		g, _ := get(it.state)
		if it.cost > g+est(x, y) {
			continue
		}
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
			if old, ok := get(s); !ok || g+cost < old {
				set(s, g+cost, it.state)
				heap.Push(&pq, item{s, g + cost + est(nx, ny)})
			}
		}
	}
	if end < 0 {
		return nil
	}
	var rev []glyph.Point
	for s := end; s >= 0; s = int(r.prev[s]) {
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
