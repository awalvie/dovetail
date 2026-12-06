package tui_test

import (
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/golden"
	"github.com/charmbracelet/colorprofile"
)

func TestImpact(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 120, 40, "/"), "users")
	m, _ = m.Update(key("enter"))
	m = typed(m, "x")
	golden.Assert(t, "impact_users", plain(m))
	// Esc closes the tree and brings back the diagram.
	m, _ = m.Update(key("esc"))
	if !strings.Contains(plain(m), "children 16") || strings.Contains(plain(m), "Delete impact") {
		t.Fatal("esc did not close the delete impact")
	}
}

func TestImpactNarrowScrolls(t *testing.T) {
	s := loadSQLite(t)
	m := typed(open(s, colorprofile.ANSI, 100, 24, "/"), "users")
	m, _ = m.Update(key("enter"))
	m = typed(m, "dx")
	golden.Assert(t, "impact_users_100x24", plain(m))
	m = typed(m, "jjjjjjjjjjjjjjjjjjjj")
	golden.Assert(t, "impact_users_100x24_scrolled", plain(m))
}

func TestImpactView(t *testing.T) {
	m := typed(open(loadSQLite(t), colorprofile.ANSI, 120, 40, "/"), "seller_revenue")
	m, _ = m.Update(key("enter"))
	m = typed(m, "x")
	golden.Assert(t, "impact_view", plain(m))
}
