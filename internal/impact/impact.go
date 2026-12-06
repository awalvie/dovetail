// Package impact computes the delete impact of a table: what a delete
// in it removes, nulls or blocks through ON DELETE rules. It is a pure
// function of the schema model.
package impact

import (
	"sort"

	"github.com/awalvie/dovetail/internal/schema"
)

// Action is what a delete does to the rows of a child table.
type Action int

// The order is the order of the nodes in a tree.
const (
	Removes     Action = iota // CASCADE
	Nulls                     // SET NULL
	SetsDefault               // SET DEFAULT
	MayBlock                  // NO ACTION or RESTRICT
)

func (a Action) String() string {
	switch a {
	case Removes:
		return "removes"
	case Nulls:
		return "nulls"
	case SetsDefault:
		return "sets default"
	}
	return "may block"
}

// Node is one child table reached through one foreign key.
type Node struct {
	Table  *schema.Table
	Action Action
	Key    *schema.ForeignKey
	// Columns are the columns that a Nulls or SetsDefault node changes.
	Columns []string
	// Trigger is true when a removed table runs a trigger on delete.
	Trigger bool
	// Cycle is true when the table is already above this node on the
	// path. The tree does not go on from it.
	Cycle bool
	// Children are the nodes below a Removes node.
	Children []*Node
}

// Tree is the delete impact of one table.
type Tree struct {
	Root *schema.Table
	// Trigger is true when the root table runs a trigger on delete.
	Trigger bool
	Nodes   []*Node
	// SQLite is true for a SQLite schema. SQLite applies foreign keys
	// only when the connection turns them on.
	SQLite bool
}

// Of returns the delete impact of a table. Every path is kept, so a
// table that two paths reach shows twice. A path stops where it comes
// back to a table that it already holds.
func Of(s *schema.Schema, t *schema.Table) *Tree {
	tree := &Tree{Root: t, Trigger: t.DeleteTrigger, SQLite: s.Dialect == schema.SQLite}
	tree.Nodes = children(s, t, map[schema.TableID]bool{t.ID: true})
	return tree
}

func children(s *schema.Schema, t *schema.Table, path map[schema.TableID]bool) []*Node {
	var nodes []*Node
	for _, in := range s.Incoming(t.ID) {
		fk := in.Key
		if !fk.Enforced {
			continue
		}
		n := &Node{Table: in.Child, Key: fk}
		switch fk.OnDelete {
		case schema.Cascade:
			n.Action = Removes
			n.Trigger = in.Child.DeleteTrigger
		case schema.SetNull, schema.SetDefault:
			n.Action = Nulls
			if fk.OnDelete == schema.SetDefault {
				n.Action = SetsDefault
			}
			n.Columns = fk.SetColumns
			if len(n.Columns) == 0 {
				n.Columns = fk.ChildColumns()
			}
		default:
			n.Action = MayBlock
		}
		nodes = append(nodes, n)
	}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].Action < nodes[j].Action })
	for _, n := range nodes {
		if n.Action != Removes {
			continue
		}
		if path[n.Table.ID] {
			n.Cycle = true
			continue
		}
		path[n.Table.ID] = true
		n.Children = children(s, n.Table, path)
		delete(path, n.Table.ID)
	}
	return nodes
}
