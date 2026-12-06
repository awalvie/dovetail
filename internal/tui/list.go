package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
)

// hubMin is the number of children above which a table is a hub table.
// It is the point where the diagram folds children into a list box.
const hubMin = 5

// entry is one table in the table list.
type entry struct {
	t   *schema.Table
	hub int // number of children, when the table is a hub table; else 0
}

// group is a run of entries under one header.
type group struct {
	header  string // empty for no header
	entries []entry
}

// buildGroups groups the tables for the list: one group per schema, then
// one group of isolated tables. Partitions are not listed; their parent
// shows the count.
func buildGroups(s *schema.Schema) []group {
	bySchema := map[string][]entry{}
	var isolated []entry
	for _, t := range s.Tables {
		if t.Kind == schema.KindPartition {
			continue
		}
		in := s.Incoming(t.ID)
		e := entry{t: t}
		if len(in) > hubMin {
			e.hub = len(in)
		}
		if len(in) == 0 && len(t.ForeignKeys) == 0 &&
			t.Kind != schema.KindView && t.Kind != schema.KindMaterializedView {
			isolated = append(isolated, e)
			continue
		}
		bySchema[t.Schema] = append(bySchema[t.Schema], e)
	}
	var names []string
	for n := range bySchema {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := names[i], names[j]
		if (a == "public") != (b == "public") {
			return a == "public"
		}
		return a < b
	})
	var groups []group
	for _, n := range names {
		es := bySchema[n]
		sort.Slice(es, func(i, j int) bool { return es[i].t.Name < es[j].t.Name })
		groups = append(groups, group{header: n, entries: es})
	}
	if len(isolated) > 0 {
		sort.Slice(isolated, func(i, j int) bool {
			return render.Label(s, isolated[i].t) < render.Label(s, isolated[j].t)
		})
		groups = append(groups, group{header: "isolated", entries: isolated})
	}
	return groups
}

// row is one line of the visible list.
type row struct {
	header string // set for a header row
	e      entry  // set for a table row
}

func (r row) selectable() bool { return r.header == "" }

// visibleRows flattens the groups that match the filter. A header shows
// only when one of its tables matches.
func (m *Model) visibleRows() []row {
	f := strings.ToLower(m.filter)
	var rows []row
	for _, g := range m.groups {
		var hit []row
		for _, e := range g.entries {
			if f == "" || strings.Contains(strings.ToLower(render.Label(m.s, e.t)), f) {
				hit = append(hit, row{e: e})
			}
		}
		if len(hit) == 0 {
			continue
		}
		if g.header != "" {
			rows = append(rows, row{header: g.header})
		}
		rows = append(rows, hit...)
	}
	return rows
}

// total counts the tables in the list, without the filter.
func (m *Model) total() int {
	n := 0
	for _, g := range m.groups {
		n += len(g.entries)
	}
	return n
}

// focused returns the focused table, or nil when the list is empty.
func (m *Model) focused() *schema.Table {
	rows := m.visibleRows()
	if m.cursor >= 0 && m.cursor < len(rows) && rows[m.cursor].selectable() {
		return rows[m.cursor].e.t
	}
	return nil
}

// settle puts the cursor on a table row. It keeps the table with the id
// when that table is still listed.
func (m *Model) settle(keep schema.TableID) {
	rows := m.visibleRows()
	was := m.focused()
	m.cursor = -1
	for i, r := range rows {
		if r.selectable() && r.e.t.ID == keep {
			m.cursor = i
			break
		}
	}
	if m.cursor < 0 {
		for i, r := range rows {
			if r.selectable() {
				m.cursor = i
				break
			}
		}
	}
	m.scroll = 0
	if now := m.focused(); (was == nil) != (now == nil) || (was != nil && was.ID != now.ID) {
		m.resetNav()
	}
	m.fitList()
}

// moveCursor moves the cursor by n table rows, skipping headers.
func (m *Model) moveCursor(n int) {
	rows := m.visibleRows()
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for ; n > 0; n-- {
		i := m.cursor + step
		for i >= 0 && i < len(rows) && !rows[i].selectable() {
			i += step
		}
		if i < 0 || i >= len(rows) {
			break
		}
		m.cursor = i
	}
	m.scroll = 0
	m.resetNav()
	m.fitList()
}

// cursorEdge moves the cursor to the first or last table row.
func (m *Model) cursorEdge(last bool) {
	m.resetNav()
	if last {
		m.cursor = len(m.visibleRows())
		m.moveCursor(-1)
		return
	}
	m.cursor = -1
	m.moveCursor(1)
}

// fitList scrolls the list so that the cursor row shows.
func (m *Model) fitList() {
	h := m.listRowsHeight()
	if h < 1 {
		return
	}
	if m.cursor < m.listTop {
		m.listTop = m.cursor
		// Keep the header of the group in view too.
		if rows := m.visibleRows(); m.listTop > 0 && !rows[m.listTop-1].selectable() {
			m.listTop--
		}
	}
	if m.cursor >= m.listTop+h {
		m.listTop = m.cursor - h + 1
	}
	if m.listTop < 0 {
		m.listTop = 0
	}
}

// compact formats a row count for the narrow list: 950, 1.2k, 12k, 3.4M.
func compact(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 1_000_000:
		return unit(float64(n)/1e3, "k")
	case n < 1_000_000_000:
		return unit(float64(n)/1e6, "M")
	}
	return unit(float64(n)/1e9, "G")
}

func unit(v float64, suffix string) string {
	if v >= 10 {
		return fmt.Sprintf("%d%s", int(v), suffix)
	}
	return strings.Replace(fmt.Sprintf("%.1f%s", v, suffix), ".0", "", 1)
}

// marks returns the right-hand text of a list row: hub marker, partition
// count and row estimate, or the kind for a view.
func (m *Model) marks(e entry) string {
	var p []string
	if e.hub > 0 {
		p = append(p, fmt.Sprintf("%s%d", m.g.hub, e.hub))
	}
	if e.t.Partitions > 0 {
		p = append(p, fmt.Sprintf("%s%d", m.g.times, e.t.Partitions))
	}
	switch e.t.Kind {
	case schema.KindView:
		p = append(p, "view")
	case schema.KindMaterializedView:
		p = append(p, "mview")
	default:
		if e.t.Rows.Known {
			p = append(p, "~"+compact(e.t.Rows.Count))
		} else {
			p = append(p, "?")
		}
	}
	return strings.Join(p, " ")
}
