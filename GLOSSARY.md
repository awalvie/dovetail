# Dovetail

Dovetail shows the schema of a live database as a diagram in the terminal.

## Views

**Table view**:
The start view: a list of all tables beside a diagram of the focused table and its neighbours.
_Avoid_: Main view, detail view, neighbour view

**Detail mode**:
The table view with text panes for columns, indexes and relations in place of the diagram.
_Avoid_: Text view, column view

**Canvas**:
The view that shows the whole schema as one diagram that you pan across.
_Avoid_: Map, full view, overview

**Focused table**:
The one table that a view puts at its centre.
_Avoid_: Selected table, current table, active table

## Connections

**Connection**:
The address of one database, as a URL or a file path.
_Avoid_: Data source, DSN, profile

**Saved connection**:
A connection with a name that dovetail keeps for later, never with its password.
_Avoid_: Bookmark, favourite

**Connection picker**:
The screen that lists saved connections and lets you add one.
_Avoid_: Connection manager, launcher

## Relations

**Parent**:
A table that the focused table refers to through a foreign key.
_Avoid_: Referenced table, target

**Child**:
A table that refers to the focused table through a foreign key.
_Avoid_: Referencing table, dependent

**Neighbour**:
A parent or a child of the focused table.
_Avoid_: Related table, linked table

**Isolated table**:
A table with no foreign keys to or from any other table.
_Avoid_: Orphan table, unused table

**Delete impact**:
The tree of rows that a delete in one table removes, nulls or blocks, through ON DELETE rules.
_Avoid_: Cascade view, blast radius

**Hub table**:
A table with so many children (more than five) that the diagram folds them into one list box. The table list shows its child count; other tables show none.
_Avoid_: Central table, core table
