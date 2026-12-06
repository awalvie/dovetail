// Package tui is the terminal app: the table list beside the right pane.
package tui

import (
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/diagram"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/charmbracelet/colorprofile"
)

// Minimum sizes. Below minW x minH the app only says it is too small.
// Below listW columns the table list is hidden unless you open it, and
// then it takes the whole screen: beside it the right pane would be
// under 70 columns wide.
const (
	minW  = 80
	minH  = 24
	listW = listWidth + 72
)

// Options set up the model.
type Options struct {
	// Title is the connection, already redacted.
	Title string
	// Profile is the colour support of the terminal. ANSI or better
	// turns on the 16 ANSI colours and Unicode glyphs. Less turns on
	// the plain look: no colour, ASCII glyphs.
	Profile colorprofile.Profile
	// CanPick turns on ctrl+o, which returns to the connection picker.
	CanPick bool
}

type pane int

const (
	paneList   pane = iota
	paneDetail      // the right pane; on the canvas screen, the canvas
	paneNeigh       // the Neighbours box, on the canvas screen
)

type overlay int

const (
	overlayNone overlay = iota
	overlayHelp
	overlayMenu
)

// mode is what the right pane shows. The canvas is not a mode: Tab
// swaps the whole body for it (see canvasBody).
type mode int

const (
	modeDiagram mode = iota
	modeDetail
	modeImpact // delete impact; `x` opens it and Esc goes back to `back`
)

// Model is the Bubble Tea model. It holds all state and reads the
// schema; it never writes to anything.
type Model struct {
	renderer
	s      *schema.Schema
	title  string
	groups []group

	cursor    int // index into visibleRows
	listTop   int
	filter    string
	filtering bool

	focus       pane
	mode        mode
	back        mode // the mode that Esc returns to from the delete impact
	scroll      int  // first visible line of the detail pane
	listToggled bool // true when `[` flipped the default
	overlay     overlay
	menu        int

	cv      canvasState
	nb      nbState
	hp      helpState
	canPick bool

	sel   diagram.Selection // the selected neighbour in the diagram
	trail []schema.TableID  // the tables that Enter left, oldest first
}

// New builds the model for a schema. It draws nothing until it gets a
// WindowSizeMsg.
func New(s *schema.Schema, o Options) Model {
	colour := o.Profile >= colorprofile.ANSI
	m := Model{
		renderer: renderer{st: newStyles(colour), g: newGlyphs(colour)},
		s:        s,
		title:    o.Title,
		groups:   buildGroups(s),
		mode:     modeDiagram,
		canPick:  o.CanPick,
	}
	m.settle("")
	return m
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// tooSmall reports whether the terminal is below the minimum size.
func (m Model) tooSmall() bool { return m.w < minW || m.h < minH }

// listShown reports whether the table list shows.
func (m Model) listShown() bool { return (m.w >= listW) != m.listToggled }

// listOnly reports whether the list takes the whole screen: it is open
// and the screen is too narrow for the right pane beside it.
func (m Model) listOnly() bool { return m.listShown() && m.w < listW }

// rightWidth is the outer width of the right pane.
func (m Model) rightWidth() int {
	if m.listShown() && !m.listOnly() {
		return m.w - listWidth
	}
	return m.w
}

// pickerMsg asks the app to return to the connection picker.
type pickerMsg struct{}

// Update implements tea.Model. After each message the canvas follows
// the list cursor.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	n, cmd := m.update(msg)
	if nm, ok := n.(Model); ok {
		nm.syncCanvas()
		return nm, cmd
	}
	return n, cmd
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		if m.listOnly() && m.focus != paneNeigh {
			m.focus = paneList
		}
		if m.cv.on && !m.listShown() {
			m.focus = paneDetail
		}
		m.fitList()
		m.clampScroll()
		if m.cv.on {
			m.panToFocus()
		}
	case tea.KeyPressMsg:
		return m.key(msg)
	case tea.MouseMsg:
		return m.mouse(msg), nil
	}
	return m, nil
}

func (m Model) key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	if k == "ctrl+c" {
		return m, tea.Quit
	}
	if m.tooSmall() {
		if k == "q" {
			return m, tea.Quit
		}
		return m, nil
	}
	switch {
	case m.overlay == overlayHelp:
		m.helpKey(msg)
		return m, nil
	case m.overlay == overlayMenu:
		return m.menuKey(k)
	case m.cv.jumping:
		return m.jumpKey(msg), nil
	case m.filtering:
		return m.filterKey(msg), nil
	}
	return m.run(k)
}

// run does the action of a key in the normal state.
func (m Model) run(k string) (tea.Model, tea.Cmd) {
	if k == "ctrl+o" {
		if m.canPick {
			return m, func() tea.Msg { return pickerMsg{} }
		}
		return m, nil
	}
	if k == "v" && !m.cv.on {
		m.toggleCanvas()
		return m, nil
	}
	if m.cv.on && m.canvasKey(k) {
		return m, nil
	}
	if m.diagramFocused() {
		switch k {
		case "h", "j", "k", "l", "left", "right", "up", "down":
			m.selectKey(k)
			return m, nil
		case "enter":
			m.enter()
			return m, nil
		}
	}
	if m.focus == paneList && m.focused() != nil && (k == "enter" || k == "l" || k == "right") {
		m.focusDiagram()
		return m, nil
	}
	switch k {
	case "q":
		// Only the top level quits; in the delete impact q closes it.
		if m.mode == modeImpact {
			m.closeImpact()
			return m, nil
		}
		return m, tea.Quit
	case "esc", "backspace":
		m.stepBack()
	case "?":
		m.openHelp()
	case "space":
		m.overlay, m.menu = overlayMenu, 0
	case "t":
		m.focusList()
	case "d":
		m.focusDiagram()
	case "tab":
		// Cycle the two panes.
		if m.focus == paneList {
			m.focusDiagram()
		} else {
			m.focusList()
		}
	case "c":
		// The diagram and detail mode swap.
		if m.mode == modeImpact {
			return m, nil
		}
		if m.mode == modeDetail {
			m.mode = modeDiagram
		} else {
			m.mode = modeDetail
		}
		m.scroll = 0
		m.sel = diagram.Selection{}
	case "[":
		m.listToggled = !m.listToggled
		if !m.listShown() {
			m.focus = paneDetail
		} else if m.listOnly() {
			m.focus = paneList
		}
	case "/":
		m.focusList()
		m.filtering = true
	case "x":
		m.openImpact()
	case "j", "down":
		m.step(1)
	case "k", "up":
		m.step(-1)
	case "g", "home":
		m.edge(false)
	case "G", "end":
		m.edge(true)
	case "pgdown":
		m.step(m.pageSize())
	case "pgup":
		m.step(-m.pageSize())
	}
	return m, nil
}

// stepBack steps back one level: it closes the delete impact, else clears
// the filter, else goes to the table before the last move.
func (m *Model) stepBack() {
	switch {
	case m.mode == modeImpact:
		m.closeImpact()
	case m.filter != "":
		m.setFilter("")
	default:
		m.goBack()
	}
}

// focusDiagram moves focus to the right pane. A list that takes the
// whole screen closes.
func (m *Model) focusDiagram() {
	m.focus = paneDetail
	if m.listOnly() {
		m.listToggled = !m.listToggled
	}
}

// focusList moves focus to the table list, and opens it if hidden.
func (m *Model) focusList() {
	if !m.listShown() {
		m.listToggled = !m.listToggled
	}
	m.focus = paneList
}

// step moves the cursor in the list, or scrolls the detail pane.
func (m *Model) step(n int) {
	if m.focus == paneList {
		m.moveCursor(n)
		return
	}
	m.scroll += n
	m.clampScroll()
}

func (m *Model) edge(last bool) {
	if m.focus == paneList {
		m.cursorEdge(last)
		return
	}
	m.scroll = 0
	if last {
		m.scroll = 1 << 30
	}
	m.clampScroll()
}

func (m *Model) pageSize() int {
	if m.focus == paneList {
		return max(1, m.listRowsHeight()-1)
	}
	return max(1, m.bodyHeight()-3)
}

func (m *Model) setFilter(f string) {
	keep := schema.TableID("")
	if t := m.focused(); t != nil {
		keep = t.ID
	}
	m.filter = f
	m.settle(keep)
	m.scroll = 0
}

// filterKey handles a key while the filter box has the keyboard.
func (m Model) filterKey(msg tea.KeyPressMsg) Model {
	switch k := msg.String(); k {
	case "enter":
		m.filtering = false
	case "esc":
		m.filtering = false
		m.setFilter("")
	case "backspace":
		if m.filter == "" {
			m.filtering = false
			break
		}
		_, n := utf8.DecodeLastRuneInString(m.filter)
		m.setFilter(m.filter[:len(m.filter)-n])
	case "down":
		m.moveCursor(1)
	case "up":
		m.moveCursor(-1)
	default:
		if msg.Key().Text != "" {
			m.setFilter(m.filter + msg.Key().Text)
		}
	}
	return m
}

// command is one line of the command menu.
type command struct {
	label, key string
	do         func(*Model) tea.Cmd
}

func (m *Model) commands() []command {
	cmds := m.baseCommands()
	if m.canPick {
		pick := command{"Back to the connections", "ctrl+o", func(m *Model) tea.Cmd { return func() tea.Msg { return pickerMsg{} } }}
		// Before Help and Quit.
		cmds = append(cmds[:len(cmds)-2:len(cmds)-2], append([]command{pick}, cmds[len(cmds)-2:]...)...)
	}
	return cmds
}

func (m *Model) baseCommands() []command {
	if m.cv.on {
		return []command{
			{"Jump to a table by name", "/", func(m *Model) tea.Cmd { *m = m.runModel("/"); return nil }},
			{"Centre on the focused table", "0", func(m *Model) tea.Cmd { m.centreOnFocus(); return nil }},
			{"Show the delete impact", "x", func(m *Model) tea.Cmd { *m = m.runModel("x"); return nil }},
			{"Show the table detail", "c", func(m *Model) tea.Cmd { *m = m.runModel("c"); return nil }},
			{"Focus the next pane", "tab", func(m *Model) tea.Cmd { m.cyclePane(); return nil }},
			{"Focus the table list", "t", func(m *Model) tea.Cmd { m.focusList(); return nil }},
			{"Back to the table view", "v", func(m *Model) tea.Cmd { m.toggleCanvas(); return nil }},
			{"Help", "?", func(m *Model) tea.Cmd { m.openHelp(); return nil }},
			{"Quit", "q", func(m *Model) tea.Cmd { return tea.Quit }},
		}
	}
	return []command{
		{"Focus the table list", "t", func(m *Model) tea.Cmd { m.focusList(); return nil }},
		{"Focus the diagram pane", "d", func(m *Model) tea.Cmd { m.focusDiagram(); return nil }},
		{"Swap detail mode and diagram", "c", func(m *Model) tea.Cmd { *m = m.runModel("c"); return nil }},
		{"Show the delete impact", "x", func(m *Model) tea.Cmd { m.openImpact(); return nil }},
		{"Filter the table list", "/", func(m *Model) tea.Cmd { *m = m.runModel("/"); return nil }},
		{"Show or hide the table list", "[", func(m *Model) tea.Cmd { *m = m.runModel("["); return nil }},
		{"Focus the other pane", "tab", func(m *Model) tea.Cmd { *m = m.runModel("tab"); return nil }},
		{"Switch table view and canvas", "v", func(m *Model) tea.Cmd { m.toggleCanvas(); return nil }},
		{"Help", "?", func(m *Model) tea.Cmd { m.openHelp(); return nil }},
		{"Quit", "q", func(m *Model) tea.Cmd { return tea.Quit }},
	}
}

// runModel runs a normal-state key and returns the new model.
func (m Model) runModel(k string) Model {
	n, _ := m.run(k)
	return n.(Model)
}

func (m Model) menuKey(k string) (tea.Model, tea.Cmd) {
	cmds := m.commands()
	switch k {
	case "esc", "backspace", "space", "q":
		m.overlay = overlayNone
	case "j", "down":
		m.menu = min(m.menu+1, len(cmds)-1)
	case "k", "up":
		m.menu = max(m.menu-1, 0)
	case "enter":
		m.overlay = overlayNone
		cmd := cmds[m.menu].do(&m)
		return m, cmd
	}
	return m, nil
}
