package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// renderer holds what the drawing helpers need: the look, the characters
// and the size of the screen. The table view and the connection picker
// both embed it.
type renderer struct {
	st   styles
	g    glyphs
	w, h int
}

// fit cuts a line to w cells, or pads it with spaces to w cells.
func (r *renderer) fit(s string, w int) string {
	if ansi.StringWidth(s) > w {
		return ansi.Truncate(s, w, r.g.Ellipsis)
	}
	return s + strings.Repeat(" ", w-ansi.StringWidth(s))
}

// box draws a pane with a title in its top border. Lines are cut or
// padded to the inside. A focused pane has a heavy border. A tab in the
// title starts its note, which is dim.
func (r *renderer) box(title string, lines []string, w, h int, focused bool) []string {
	bc := r.g.Light
	paint := func(s string) string { return r.st.paint(r.st.dim, s) }
	if focused {
		bc = r.g.Heavy
		paint = func(s string) string { return r.st.paint(r.st.accent, s) }
	}
	iw := w - 2
	head, note, _ := strings.Cut(title, "\t")
	head = " " + head
	t := head + " "
	if note != "" {
		t = head + "  " + note + " "
	}
	if ansi.StringWidth(t) > iw-2 {
		t = ansi.Truncate(t, max(iw-2, 0), r.g.Ellipsis)
	}
	fill := max(iw-1-ansi.StringWidth(t), 0)
	title = r.st.paint(r.st.bold, t)
	if len(t) > len(head) {
		title = r.st.paint(r.st.bold, head) + r.st.paint(r.st.dim, t[len(head):])
	}
	out := []string{paint(bc.TL+bc.H) + title + paint(strings.Repeat(bc.H, fill)+bc.TR)}
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, paint(bc.V)+r.fit(l, iw)+paint(bc.V))
	}
	return append(out, paint(bc.BL+strings.Repeat(bc.H, iw)+bc.BR))
}

// bodyHeight is the height of the panes: the screen less the footer.
func (r *renderer) bodyHeight() int { return r.h - 1 }

// brand is the dim name at the right end of the footer: dovetail and
// what it shows.
func (r *renderer) brand(what string) string {
	return "dovetail " + r.g.hubSep() + " " + what + " "
}

// withBrand puts the brand at the right end of a footer line, when it
// fits after the hints with two spaces between.
func (r *renderer) withBrand(line, what string) string {
	b := r.brand(what)
	lw, bw := ansi.StringWidth(line), ansi.StringWidth(b)
	if lw+2+bw > r.w {
		return r.fit(line, r.w)
	}
	return line + strings.Repeat(" ", r.w-lw-bw) + r.st.paint(r.st.dim, b)
}

// over draws box lines on top of the body, centred.
func (r *renderer) over(body, box []string) []string {
	bw := ansi.StringWidth(box[0])
	x := max((r.w-bw)/2, 0)
	y := max((len(body)-len(box))/2, 0)
	out := append([]string(nil), body...)
	for i, l := range box {
		if y+i >= len(out) {
			break
		}
		base := out[y+i]
		out[y+i] = r.fit(ansi.Truncate(base, x, ""), x) + l + ansi.TruncateLeft(base, x+bw, "")
	}
	return out
}

// popup frames lines in a heavy box sized to fit them.
func (r *renderer) popup(title string, lines []string) []string {
	w := ansi.StringWidth(title) + 6
	for _, l := range lines {
		w = max(w, ansi.StringWidth(l)+4)
	}
	w = min(w, r.w-2)
	padded := make([]string, len(lines))
	for i, l := range lines {
		padded[i] = " " + l
	}
	return r.box(title, padded, w, len(lines)+2, true)
}

// centre puts lines in the middle of a w x h area.
func (r *renderer) centre(lines []string, w, h int) []string {
	bw := 0
	for _, l := range lines {
		bw = max(bw, ansi.StringWidth(l))
	}
	pad := strings.Repeat(" ", max((w-bw)/2, 0))
	out := make([]string, 0, h)
	for i := 0; i < (h-len(lines))/2; i++ {
		out = append(out, "")
	}
	for _, l := range lines {
		out = append(out, pad+l)
	}
	return out
}

// tooSmallText is the whole screen when the terminal is below the
// minimum size: one message, in the middle.
func tooSmallText(w, h int) string {
	msg := fmt.Sprintf("Terminal too small: dovetail needs %dx%d and this is %dx%d.", minW, minH, w, h)
	if w < 1 {
		return msg
	}
	r := renderer{}
	lines := strings.Split(ansi.Wrap(msg, w, ""), "\n")
	return strings.Join(r.centre(lines, w, h), "\n")
}

func (r *renderer) tooSmallText() string { return tooSmallText(r.w, r.h) }
