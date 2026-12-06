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
// Below listW columns the table list is hidden unless you open it.
const (
	minW  = 80
	minH  = 24
	listW = 100
)

// Options set up the model.
type Options struct {
	// Title is the connection, already redacted.
	Title string
	// Profile is the colour support of the terminal. ANSI or better
	// turns on the 16 ANSI colours and Unicode glyphs. Less turns on
	// the plain look: no colour, ASCII glyphs.
	Profile colorprofile.Profile
}

type pane int

const (
	paneList pane = iota
	paneDetail
)

type overlay int

const (
	overlayNone overlay = iota
	overlayHelp
	overlayMenu
)

// mode is what the right pane shows.
//
// Later tickets add to this: the delete impact on `x` (a new mode that rightPane draws), and the canvas
// on Tab (a new screen that View draws in place of the whole body).
type mode int

const (
	modeDiagram mode = iota
	modeDetail
	modeImpact // delete impact; `x` opens it and Esc goes back to `back`
)

// Model is the Bubble Tea model. It holds all state and reads the
// schema; it never writes to anything.
type Model struct {
	s      *schema.Schema
	title  string
	st     styles
	g      glyphs
	groups []group

	w, h int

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

	cv canvasState

	sel   diagram.Selection // the selected neighbour in the diagram
	trail []schema.TableID  // the tables that Enter left, oldest first
}

// New builds the model for a schema. It draws nothing until it gets a
// WindowSizeMsg.
func New(s *schema.Schema, o Options) Model {
	colour := o.Profile >= colorprofile.ANSI
	m := Model{
		s:      s,
		title:  o.Title,
		st:     newStyles(colour),
		g:      newGlyphs(colour),
		groups: buildGroups(s),
		mode:   modeDiagram,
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

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.fitList()
		m.clampScroll()
		if m.cv.on {
			m.panToFocus()
		}
	case tea.KeyPressMsg:
		return m.key(msg)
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
		switch k {
		case "esc", "?", "q":
			m.overlay = overlayNone
		}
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
	if k == "tab" && !m.cv.on {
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
	switch k {
	case "q":
		return m, tea.Quit
	case "backspace":
		m.goBack()
	case "?":
		m.overlay = overlayHelp
	case "space":
		m.overlay, m.menu = overlayMenu, 0
	case "t":
		m.focusList()
	case "d":
		m.focus = paneDetail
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
		}
	case "/":
		m.focusList()
		m.filtering = true
	case "x":
		m.openImpact()
	case "esc":
		if m.mode == modeImpact {
			m.closeImpact()
		} else if m.filter != "" {
			m.setFilter("")
		}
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
		if m.filter != "" {
			_, n := utf8.DecodeLastRuneInString(m.filter)
			m.setFilter(m.filter[:len(m.filter)-n])
		}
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

func commands() []command {
	return []command{
		{"Focus the table list", "t", func(m *Model) tea.Cmd { m.focusList(); return nil }},
		{"Focus the diagram pane", "d", func(m *Model) tea.Cmd { m.focus = paneDetail; return nil }},
		{"Swap detail mode and diagram", "c", func(m *Model) tea.Cmd { *m = m.runModel("c"); return nil }},
		{"Show the delete impact", "x", func(m *Model) tea.Cmd { m.openImpact(); return nil }},
		{"Filter the table list", "/", func(m *Model) tea.Cmd { *m = m.runModel("/"); return nil }},
		{"Show or hide the table list", "[", func(m *Model) tea.Cmd { *m = m.runModel("["); return nil }},
		{"Switch table view and canvas", "tab", func(m *Model) tea.Cmd { m.toggleCanvas(); return nil }},
		{"Help", "?", func(m *Model) tea.Cmd { m.overlay = overlayHelp; return nil }},
		{"Quit", "q", func(m *Model) tea.Cmd { return tea.Quit }},
	}
}

// runModel runs a normal-state key and returns the new model.
func (m Model) runModel(k string) Model {
	n, _ := m.run(k)
	return n.(Model)
}

func (m Model) menuKey(k string) (tea.Model, tea.Cmd) {
	cmds := commands()
	switch k {
	case "esc", "space", "q":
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
