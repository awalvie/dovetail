// Package canvas lays out every table of a schema as a box on one grid
// and draws the edges of the focused table. Parents sit above children.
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
	boxH     = 4 // border, name, rows, border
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
		rows := render.Rows(t) + " rows"
		if !t.Rows.Known {
			rows = "rows ?"
		}
		w := max(len([]rune(name)), len([]rune(rows))) + 4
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

// Nearest returns the table nearest to a table in a direction, or the
// empty ID when there is none. A cell is about half as wide as it is
// high, so the sideways distance counts half.
func (m *Canvas) Nearest(id schema.TableID, d Dir) schema.TableID {
	from, ok := m.Box(id)
	if !ok {
		return ""
	}
	fx, fy := float64(from.X)+float64(from.W)/2, float64(from.Y)+float64(from.H)/2
	best, bestScore := schema.TableID(""), math.Inf(1)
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
		if score < bestScore {
			best, bestScore = b.ID, score
		}
	}
	return best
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
