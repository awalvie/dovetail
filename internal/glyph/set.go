package glyph

// Frame is the set of characters of a box border.
type Frame struct{ TL, TR, BL, BR, H, V string }

// Set is the drawing characters that every view shares: box borders, the
// cut mark, the count mark, and the marks at the ends of an edge. Without
// Unicode it is plain ASCII. Without colour the heavy frame must carry
// the focus, so its ASCII form is # and =.
type Set struct {
	Light, Heavy Frame
	Ellipsis     string // marks a cut name
	Times        string // before a count: addresses ×2
	One, Many    string // the parent end and the child end of an edge
}

// SetFor returns the Unicode set, or the ASCII set.
func SetFor(unicode bool) Set {
	if unicode {
		return Set{
			Light:    Frame{"┌", "┐", "└", "┘", "─", "│"},
			Heavy:    Frame{"┏", "┓", "┗", "┛", "━", "┃"},
			Ellipsis: "…", Times: "×", One: "┼", Many: "▼",
		}
	}
	return Set{
		Light:    Frame{"+", "+", "+", "+", "-", "|"},
		Heavy:    Frame{"#", "#", "#", "#", "=", "#"},
		Ellipsis: "~", Times: "x", One: "+", Many: "v",
	}
}
