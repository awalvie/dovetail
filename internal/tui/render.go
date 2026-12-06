package tui

import (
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
// padded to the inside. A focused pane has a heavy border.
func (r *renderer) box(title string, lines []string, w, h int, focused bool) []string {
	bc := r.g.Light
	paint := func(s string) string { return r.st.paint(r.st.dim, s) }
	if focused {
		bc = r.g.Heavy
		paint = func(s string) string { return r.st.paint(r.st.accent, s) }
	}
	iw := w - 2
	t := " " + title + " "
	if ansi.StringWidth(t) > iw-2 {
		t = ansi.Truncate(t, max(iw-2, 0), r.g.Ellipsis)
	}
	fill := max(iw-1-ansi.StringWidth(t), 0)
	out := []string{paint(bc.TL+bc.H) + r.st.paint(r.st.bold, t) + paint(strings.Repeat(bc.H, fill)+bc.TR)}
	for i := 0; i < h-2; i++ {
		l := ""
		if i < len(lines) {
			l = lines[i]
		}
		out = append(out, paint(bc.V)+r.fit(l, iw)+paint(bc.V))
	}
	return append(out, paint(bc.BL+strings.Repeat(bc.H, iw)+bc.BR))
}

// bodyHeight is the height of the panes: the screen less the title bar
// and the footer.
func (r *renderer) bodyHeight() int { return r.h - 2 }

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
