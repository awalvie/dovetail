package glyph

// Frame is the set of characters of a box border.
type Frame struct{ TL, TR, BL, BR, H, V string }

// Set is the drawing characters that every view shares: box borders, the
// cut mark and the count mark. Without Unicode it is plain ASCII. Without
// colour the heavy frame must carry the focus, so its ASCII form is # and =.
type Set struct {
	Light, Heavy Frame
	Round        Frame // popups
	Ellipsis     string // marks a cut name
	Times        string // before a count: addresses ×2
}

// SetFor returns the Unicode set, or the ASCII set.
func SetFor(unicode bool) Set {
	if unicode {
		return Set{
			Light:    Frame{"┌", "┐", "└", "┘", "─", "│"},
			Heavy:    Frame{"┏", "┓", "┗", "┛", "━", "┃"},
			Round:    Frame{"╭", "╮", "╰", "╯", "─", "│"},
			Ellipsis: "…", Times: "×",
		}
	}
	return Set{
		Light:    Frame{"+", "+", "+", "+", "-", "|"},
		Heavy:    Frame{"#", "#", "#", "#", "=", "#"},
		Round:    Frame{"+", "+", "+", "+", "-", "|"},
		Ellipsis: "~", Times: "x",
	}
}
