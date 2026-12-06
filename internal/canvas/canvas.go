// Package canvas lays out every table of a schema as a box on one grid
// and draws its edges. Parents sit above children.
package canvas

import (
	"math"
	"sort"
	"strings"

	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/nulab/autog"
	"github.com/nulab/autog/graph"
)

const (
	boxH     = 2 // top border with the name, bottom border with the rows
	layerGap = 6 // rows between two layers: room for edges
	nodeGap  = 4 // columns between two boxes of a layer
	margin   = 3 // empty cells round the canvas: edges may wrap round
	rowWidth = 60
)

// Box is one table on the canvas. X and Y are cells from the top left
// of the canvas.
type Box struct {
	ID         schema.TableID
	Name, Rows string
	X, Y, W, H int
}

// Canvas is the layout of a schema. It is read only.
type Canvas struct {
	s     *schema.Schema
	Boxes []Box // sorted by name
	W, H  int
	by    map[schema.TableID]int
}

// Layout places every table except partitions. Tables with foreign keys
// go into layers with autog; the isolated tables fill rows below them.
func Layout(s *schema.Schema) *Canvas {
	m := &Canvas{s: s, by: map[schema.TableID]int{}}
	var tables []*schema.Table
	for _, t := range s.Tables {
		if t.Kind != schema.KindPartition {
			tables = append(tables, t)
		}
	}
	sort.Slice(tables, func(i, j int) bool {
		a, b := render.Label(s, tables[i]), render.Label(s, tables[j])
		if a != b {
			return a < b
		}
		return tables[i].ID < tables[j].ID
	})
	for _, t := range tables {
		name := render.Label(s, t)
		rows := ""
		if t.Rows.Known {
			rows = render.Rows(t) + " rows"
		}
		// The focused box adds "▶ " to its name, so every box has room.
		w := max(len([]rune(name))+2, len([]rune(rows))) + 6
		m.by[t.ID] = len(m.Boxes)
		m.Boxes = append(m.Boxes, Box{ID: t.ID, Name: name, Rows: rows, W: w, H: boxH})
	}

	// Edges from parent to child, once per pair, without self loops.
	type pair struct{ p, c schema.TableID }
	seen := map[pair]bool{}
	var edges graph.EdgeSlice
	linked := map[schema.TableID]bool{}
	for _, b := range m.Boxes {
		t := s.Tables[b.ID]
		for _, fk := range t.ForeignKeys {
			_, ok := m.by[fk.Parent]
			if !ok || fk.Parent == t.ID || seen[pair{fk.Parent, t.ID}] {
				continue
			}
			seen[pair{fk.Parent, t.ID}] = true
			edges = append(edges, []string{string(fk.Parent), string(t.ID)})
			linked[fk.Parent], linked[t.ID] = true, true
		}
	}

	width, bottom := 0, 0
	if len(edges) > 0 {
		sizes := map[string]graph.Size{}
		for _, b := range m.Boxes {
			if linked[b.ID] {
				sizes[string(b.ID)] = graph.Size{W: float64(b.W), H: boxH}
			}
		}
		l := autog.Layout(edges, autog.WithNodeSize(sizes),
			autog.WithLayerSpacing(layerGap), autog.WithNodeSpacing(nodeGap))
		minX, minY := math.Inf(1), math.Inf(1)
		for _, n := range l.Nodes {
			minX, minY = math.Min(minX, n.X), math.Min(minY, n.Y)
		}
		for _, n := range l.Nodes {
			b := &m.Boxes[m.by[schema.TableID(n.ID)]]
			b.X = margin + int(math.Round(n.X-minX))
			b.Y = margin + int(math.Round(n.Y-minY))
			width = max(width, b.X+b.W)
			bottom = max(bottom, b.Y+b.H)
		}
	}

	// The isolated tables go below in rows, as wide as the layers.
	x, y := margin, margin
	if bottom > 0 {
		y = bottom + layerGap - 2
	}
	limit := max(width-margin, rowWidth)
	for i := range m.Boxes {
		b := &m.Boxes[i]
		if linked[b.ID] {
			continue
		}
		if x > margin && x+b.W-margin > limit {
			x, y = margin, y+boxH+1
		}
		b.X, b.Y = x, y
		x += b.W + nodeGap
		width = max(width, b.X+b.W)
		bottom = max(bottom, b.Y+b.H)
	}
	m.W, m.H = width+margin, bottom+margin
	return m
}

// Box returns the box of a table.
func (m *Canvas) Box(id schema.TableID) (Box, bool) {
	i, ok := m.by[id]
	if !ok {
		return Box{}, false
	}
	return m.Boxes[i], true
}

// Dir is a direction of focus movement.
type Dir int

const (
	Left Dir = iota
	Right
	Up
	Down
)

// Opposite is the direction that undoes d.
func (d Dir) Opposite() Dir {
	switch d {
	case Left:
		return Right
	case Right:
		return Left
	case Up:
		return Down
	}
	return Up
}

// Linked reports whether a table shares an edge with another.
func (m *Canvas) Linked(a, b schema.TableID) bool {
	for _, fk := range m.s.Tables[a].ForeignKeys {
		if fk.Parent == b {
			return true
		}
	}
	for _, fk := range m.s.Tables[b].ForeignKeys {
		if fk.Parent == a {
			return true
		}
	}
	return false
}

// Nearest returns the table to move to from a table in a direction, or
// the empty ID when there is none. A table that shares an edge with the
// table wins; only when none lies that way does the nearest table of
// any kind win. A cell is about half as wide as it is high, so the
// sideways distance counts half.
func (m *Canvas) Nearest(id schema.TableID, d Dir) schema.TableID {
	from, ok := m.Box(id)
	if !ok {
		return ""
	}
	fx, fy := float64(from.X)+float64(from.W)/2, float64(from.Y)+float64(from.H)/2
	best, bestScore := schema.TableID(""), math.Inf(1)
	near, nearScore := schema.TableID(""), math.Inf(1)
	for _, b := range m.Boxes {
		if b.ID == id {
			continue
		}
		dx := (float64(b.X) + float64(b.W)/2 - fx) / 2
		dy := float64(b.Y) + float64(b.H)/2 - fy
		var along, across float64
		switch d {
		case Left:
			along, across = -dx, dy
		case Right:
			along, across = dx, dy
		case Up:
			along, across = -dy, dx
		case Down:
			along, across = dy, dx
		}
		if along <= 0 {
			continue
		}
		// Prefer a table in line over a nearer one off to the side.
		score := along + 2*math.Abs(across)
		if score < nearScore {
			near, nearScore = b.ID, score
		}
		if score < bestScore && m.Linked(id, b.ID) {
			best, bestScore = b.ID, score
		}
	}
	if best != "" {
		return best
	}
	return near
}

// At returns the table whose box covers a cell.
func (m *Canvas) At(x, y int) (schema.TableID, bool) {
	for _, b := range m.Boxes {
		if x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H {
			return b.ID, true
		}
	}
	return "", false
}

// Match returns the table that a typed name picks: an exact name, then a
// prefix, then any part of a name. Case does not matter. It is empty
// when nothing matches.
func (m *Canvas) Match(q string) schema.TableID {
	q = strings.ToLower(q)
	if q == "" {
		return ""
	}
	best, rank := schema.TableID(""), 4
	for _, b := range m.Boxes {
		name := strings.ToLower(b.Name)
		r := 4
		switch {
		case name == q:
			r = 1
		case strings.HasPrefix(name, q):
			r = 2
		case strings.Contains(name, q):
			r = 3
		}
		if r < rank {
			best, rank = b.ID, r
		}
	}
	return best
}

// Rel is how a neighbour relates to a table.
type Rel int

// The relations, in the order that Neighbours lists them.
const (
	Parent Rel = iota
	Self
	Child
)

// Neighbour is one edge of a table: the table at the other end, and
// the number of foreign keys that join the pair.
type Neighbour struct {
	ID   schema.TableID
	Name string
	Rel  Rel
	N    int
}

// Neighbours lists the edges of a table: parents, then the table
// itself when it has a loop, then children, each group by name.
func (m *Canvas) Neighbours(id schema.TableID) []Neighbour {
	var out []Neighbour
	for _, e := range m.edgesOf(id) {
		n := Neighbour{N: e.n}
		switch {
		case e.parent == id && e.child == id:
			n.ID, n.Rel = id, Self
		case e.parent == id:
			n.ID, n.Rel = e.child, Child
		default:
			n.ID, n.Rel = e.parent, Parent
		}
		b, _ := m.Box(n.ID)
		n.Name = b.Name
		out = append(out, n)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Rel != out[j].Rel {
			return out[i].Rel < out[j].Rel
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Off counts the edges of a table whose far box lies wholly outside
// the view that starts at (x, y) and is w by h cells. Each edge counts
// once, on the side where its box is furthest out.
func (m *Canvas) Off(id schema.TableID, x, y, w, h int) (left, right, up, down int) {
	for _, n := range m.Neighbours(id) {
		b, ok := m.Box(n.ID)
		if !ok || n.Rel == Self {
			continue
		}
		dl, dr := x-(b.X+b.W)+1, b.X-(x+w)+1 // cells out on each side, > 0 when out
		du, dd := y-(b.Y+b.H)+1, b.Y-(y+h)+1
		far := max(dl, dr, du, dd)
		switch {
		case far <= 0:
		case far == dl:
			left++
		case far == dr:
			right++
		case far == du:
			up++
		default:
			down++
		}
	}
	return
}
