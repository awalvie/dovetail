package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/awalvie/dovetail/internal/conn"
	"github.com/charmbracelet/x/ansi"
)

type pickMode int

const (
	pickList pickMode = iota
	pickAdd
	pickDelete
	pickPassword
)

// The fields of the add form.
var formLabels = [3]string{"Name", "URL or file", "Password command (optional)"}

// openMsg asks the app to open a saved connection.
// pw is a typed password, or "".
type openMsg struct {
	saved conn.Saved
	pw    string
}

// picker is the connection picker: the screen that lists saved
// connections, and adds, deletes and opens them. It is its own model;
// the app swaps it for the table view when a connection opens.
type picker struct {
	renderer

	list   []conn.Saved
	cursor int
	mode   pickMode
	fields [3]string
	field  int
	edit   string     // name of the connection that the form edits; "" adds one
	note   string     // one line under the list: a result or an error
	busy   string     // name of the connection that is loading
	opened conn.Saved // the connection that is loading, or waits for a password
	pw     string     // the password typed so far
}

func newPicker(st styles, g glyphs) picker {
	p := picker{renderer: renderer{st: st, g: g}}
	p.reload()
	return p
}

func (p *picker) reload() {
	list, err := conn.LoadSaved()
	if err != nil {
		p.note = err.Error()
	}
	p.list = list
	p.cursor = min(p.cursor, max(len(list)-1, 0))
}

func (p picker) update(msg tea.Msg) (picker, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		p.w, p.h = msg.Width, msg.Height
	case tea.PasteMsg:
		switch p.mode {
		case pickAdd:
			p.fields[p.field] += strings.Join(strings.Fields(msg.Content), " ")
		case pickPassword:
			p.pw += strings.TrimRight(msg.Content, "\r\n")
		}
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return p, tea.Quit
		}
		if p.busy != "" {
			return p, nil
		}
		switch p.mode {
		case pickAdd:
			p = p.addKey(msg)
		case pickDelete:
			p = p.deleteKey(msg.String())
		case pickPassword:
			return p.passwordKey(msg)
		default:
			return p.listKey(msg.String())
		}
	}
	return p, nil
}

func (p picker) listKey(k string) (picker, tea.Cmd) {
	switch k {
	case "q", "esc":
		return p, tea.Quit
	case "j", "down":
		p.cursor = min(p.cursor+1, max(len(p.list)-1, 0))
	case "k", "up":
		p.cursor = max(p.cursor-1, 0)
	case "g", "home":
		p.cursor = 0
	case "G", "end":
		p.cursor = max(len(p.list)-1, 0)
	case "a":
		p.mode, p.fields, p.field, p.edit, p.note = pickAdd, [3]string{}, 0, "", ""
	case "e":
		if len(p.list) > 0 {
			// The saved URL holds no password, so the form shows none.
			s := p.list[p.cursor]
			p.mode, p.fields, p.field, p.edit, p.note = pickAdd, [3]string{s.Name, s.URL, s.PasswordCommand}, 0, s.Name, ""
		}
	case "d":
		if len(p.list) > 0 {
			p.mode, p.note = pickDelete, ""
		}
	case "enter":
		if len(p.list) > 0 {
			s := p.list[p.cursor]
			p.busy, p.opened, p.note = s.Name, s, ""
			return p, func() tea.Msg { return openMsg{saved: s} }
		}
	}
	return p, nil
}

// passwordKey reads the password that the picker asks for.
func (p picker) passwordKey(msg tea.KeyPressMsg) (picker, tea.Cmd) {
	switch k := msg.String(); k {
	case "esc":
		p.mode, p.pw = pickList, ""
	case "backspace":
		if p.pw != "" {
			_, n := utf8.DecodeLastRuneInString(p.pw)
			p.pw = p.pw[:len(p.pw)-n]
		}
	case "enter":
		s, pw := p.opened, p.pw
		p.mode, p.pw, p.busy = pickList, "", s.Name
		return p, func() tea.Msg { return openMsg{saved: s, pw: pw} }
	default:
		p.pw += msg.Key().Text
	}
	return p, nil
}

func (p picker) addKey(msg tea.KeyPressMsg) picker {
	switch k := msg.String(); k {
	case "esc":
		p.mode, p.edit, p.note = pickList, "", ""
	case "tab", "down":
		p.field = (p.field + 1) % len(p.fields)
	case "shift+tab", "up":
		p.field = (p.field + len(p.fields) - 1) % len(p.fields)
	case "backspace":
		f := p.fields[p.field]
		if f != "" {
			_, n := utf8.DecodeLastRuneInString(f)
			p.fields[p.field] = f[:len(f)-n]
		}
	case "enter":
		if p.field < len(p.fields)-1 {
			p.field++
			return p
		}
		return p.save()
	default:
		p.fields[p.field] += msg.Key().Text
	}
	return p
}

func (p picker) save() picker {
	in := conn.Saved{Name: p.fields[0], URL: p.fields[1], PasswordCommand: p.fields[2]}
	var s conn.Saved
	var err error
	if p.edit != "" {
		s, err = conn.UpdateSaved(p.edit, in)
	} else {
		s, err = conn.AddSaved(in)
	}
	if err != nil {
		p.note = "Not saved: " + err.Error()
		return p
	}
	p.mode = pickList
	p.edit = ""
	p.note = fmt.Sprintf("Saved %q. The password is not saved.", s.Name)
	p.reload()
	for i, o := range p.list {
		if o.Name == s.Name {
			p.cursor = i
		}
	}
	return p
}

func (p picker) deleteKey(k string) picker {
	switch k {
	case "y":
		name := p.list[p.cursor].Name
		if err := conn.DeleteSaved(name); err != nil {
			p.note = err.Error()
		} else {
			p.note = fmt.Sprintf("Deleted %q.", name)
		}
		p.mode = pickList
		p.reload()
	case "n", "esc", "backspace":
		p.mode = pickList
	}
	return p
}

func (p picker) view() string {
	if p.w < minW || p.h < minH {
		return p.tooSmallText()
	}
	top := p.fit(p.st.paint(p.st.bold, " dovetail")+p.st.paint(p.st.dim, "  "+p.g.hubSep()+"  connections"), p.w)
	bh := p.bodyHeight()
	var lines []string
	if len(p.list) == 0 {
		lines = []string{"", " No saved connections.", " Press a to add one."}
	}
	for i, s := range p.list {
		mark := "  "
		if i == p.cursor {
			mark = p.g.cursor + " "
		}
		extra := ""
		if s.PasswordCommand != "" {
			extra = "  [password command]"
		}
		l := " " + mark + p.fit(s.Name, 20) + " " + s.URL + extra
		if i == p.cursor && p.mode == pickList {
			l = p.st.paint(p.st.hl, ansi.Strip(p.fit(l, p.w-4)))
		}
		lines = append(lines, l)
	}
	rows := bh - 2 - 2
	if p.cursor >= rows { // scroll the list to keep the cursor on screen
		lines = lines[p.cursor-rows+1:]
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	lines = append(lines, "", " "+p.st.paint(p.st.dim, p.noteText()))
	body := p.box(fmt.Sprintf("Saved connections %d", len(p.list)), lines, p.w, bh, true)
	switch p.mode {
	case pickAdd:
		body = p.over(body, p.addBox())
	case pickPassword:
		body = p.over(body, p.popup("Password", []string{
			fmt.Sprintf("Password for %q:", p.opened.Name),
			"  " + strings.Repeat("*", utf8.RuneCountInString(p.pw)) + "_",
			"",
			p.st.paint(p.st.dim, "The password is not saved."),
		}))
	case pickDelete:
		s := p.list[p.cursor]
		body = p.over(body, p.popup("Delete connection", []string{
			fmt.Sprintf("Delete %q from the saved connections?", s.Name),
			"The database itself is not touched.",
		}))
	}
	return top + "\n" + strings.Join(body, "\n") + "\n" + p.footer()
}

func (p picker) noteText() string {
	if p.busy != "" {
		return "Opening " + p.busy + "..."
	}
	return p.note
}

func (p picker) addBox() []string {
	var lines []string
	for i, label := range formLabels {
		v := p.fields[i]
		if i == 1 {
			v = conn.Redact(v) // never show a pasted password
		}
		if i == p.field {
			v += "_"
		}
		lines = append(lines, p.st.paint(p.st.bold, label), "  "+p.fit(v, 56), "")
	}
	lines = append(lines,
		p.st.paint(p.st.dim, "A password in the URL is cut before saving."),
		p.st.paint(p.st.dim, "Example: postgres://user@host/db or app.db"))
	if p.note != "" {
		lines = append(lines, "", p.note)
	}
	title := "Add connection"
	if p.edit != "" {
		title = "Edit connection"
	}
	return p.popup(title, lines)
}

func (p picker) footer() string {
	type hint struct{ key, what string }
	var hs []hint
	switch {
	case p.busy != "":
		hs = []hint{{"ctrl+c", "quit"}}
	case p.mode == pickAdd:
		hs = []hint{{"tab", "next field"}, {"enter", "next / save"}, {"esc", "cancel"}}
	case p.mode == pickDelete:
		hs = []hint{{"y", "delete"}, {"n", "keep"}}
	case p.mode == pickPassword:
		hs = []hint{{"enter", "open"}, {"esc", "cancel"}}
	default:
		if len(p.list) > 0 {
			hs = []hint{{"j/k", "move"}, {"enter", "open"}}
		}
		hs = append(hs, hint{"a", "add"})
		if len(p.list) > 0 {
			hs = append(hs, hint{"e", "edit"}, hint{"d", "delete"})
		}
		hs = append(hs, hint{"q", "quit"})
	}
	out := " "
	for i, h := range hs {
		if i > 0 {
			out += "  "
		}
		out += p.st.paint(p.st.bold, h.key) + " " + p.st.paint(p.st.dim, h.what)
	}
	return p.fit(out, p.w)
}
