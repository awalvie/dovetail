package tui_test

import (
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/schema"

	"github.com/awalvie/dovetail/internal/golden"
	"github.com/charmbracelet/colorprofile"
)

func TestCanvas(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "canvas_120x40", plain(open(s, colorprofile.ANSI, 120, 40, "tab")))
	golden.Assert(t, "canvas_120x40_ansi", open(s, colorprofile.ANSI, 120, 40, "tab").View().Content+"\n")
	golden.Assert(t, "canvas_nocolor", open(s, colorprofile.ASCII, 120, 40, "tab").View().Content+"\n")
}

func TestCanvasKeepsFocus(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 120, 40, "/"), "orders")
	m, _ = m.Update(key("enter"))
	m, _ = m.Update(key("tab"))
	golden.Assert(t, "canvas_orders", plain(m))
	m, _ = m.Update(key("tab"))
	if !strings.Contains(plain(m), "orders") || strings.Contains(plain(m), "Canvas") {
		t.Fatal("tab did not return to the table view on orders")
	}
}

func TestCanvasMoveAndOpen(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "tab")
	before := plain(m)
	m = typed(m, "j")
	if plain(m) == before {
		t.Fatal("j did not move the focus")
	}
	golden.Assert(t, "canvas_moved", plain(m))
	m = typed(m, "l")
	m, _ = m.Update(key("enter"))
	golden.Assert(t, "canvas_enter", plain(m))
}

func TestCanvasJumpAndPan(t *testing.T) {
	s := loadSQLite(t)
	m := open(s, colorprofile.ANSI, 120, 40, "tab")
	first := plain(m)
	m = typed(m, "/")
	m = typed(m, "LegacyImport")
	golden.Assert(t, "canvas_jump_typing", plain(m))
	m, _ = m.Update(key("enter"))
	if plain(m) == first {
		t.Fatal("the canvas did not pan to the table")
	}
	golden.Assert(t, "canvas_jump_pan", plain(m))
	m, _ = m.Update(key("/"))
	m = typed(m, "ord")
	m, _ = m.Update(key("esc"))
	if !strings.Contains(plain(m), "LegacyImport") {
		t.Fatal("esc did not restore the focus")
	}
}

func TestCanvasSmall(t *testing.T) {
	s := loadSQLite(t)
	golden.Assert(t, "canvas_80x24", plain(open(s, colorprofile.ANSI, 80, 24, "tab")))
}

func TestCanvasHelp(t *testing.T) {
	golden.Assert(t, "canvas_help", plain(open(loadSQLite(t), colorprofile.ANSI, 120, 40, "tab ?")))
}

func TestCanvasMixedAndEmpty(t *testing.T) {
	golden.Assert(t, "canvas_mixed", plain(open(mixed(), colorprofile.ANSI, 120, 40, "tab")))
	golden.Assert(t, "canvas_empty", plain(open(schema.New(), colorprofile.ANSI, 120, 30, "tab j / x l enter")))
}
