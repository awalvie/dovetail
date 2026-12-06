package cli

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/spf13/cobra"
)

// findTable returns the one table with this name. An exact match wins; else
// a match without case.
func findTable(s *schema.Schema, name string) (*schema.Table, error) {
	found := s.Find(name)
	if len(found) == 0 {
		for _, t := range s.Tables {
			if strings.EqualFold(t.Name, name) || (t.Schema != "" && strings.EqualFold(t.Schema+"."+t.Name, name)) {
				found = append(found, t)
			}
		}
	}
	switch len(found) {
	case 0:
		msg := fmt.Sprintf("No table named %q.", name)
		if near := closest(s, name); len(near) > 0 {
			msg += " Did you mean " + strings.Join(near, ", ") + "?"
		}
		return nil, errors.New(msg)
	case 1:
		return found[0], nil
	}
	return nil, fmt.Errorf("%d tables are named %q; name the schema", len(found), name)
}

// closest returns up to 3 table names near name, best first.
func closest(s *schema.Schema, name string) []string {
	type cand struct {
		name string
		d    int
	}
	low := strings.ToLower(name)
	var cs []cand
	seen := map[string]bool{}
	for _, t := range s.Tables {
		if seen[t.Name] {
			continue
		}
		seen[t.Name] = true
		d := distance(low, strings.ToLower(t.Name))
		if d <= max(2, len(name)/3) {
			cs = append(cs, cand{t.Name, d})
		}
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if cs[i].d != cs[j].d {
			return cs[i].d < cs[j].d
		}
		return cs[i].name < cs[j].name
	})
	var out []string
	for i := 0; i < len(cs) && i < 3; i++ {
		out = append(out, cs[i].name)
	}
	return out
}

// distance is the edit distance between a and b.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := 1
			if ra[i-1] == rb[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// argsBetween checks the argument count. It fails with the usage line
// instead of Cobra's "accepts between 1 and 2 arg(s)".
func argsBetween(lo, hi int, need string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		usage := cmd.CommandPath() + strings.TrimPrefix(cmd.Use, cmd.Name())
		switch {
		case len(args) < lo:
			return fmt.Errorf("%s: %s", need, usage)
		case len(args) > hi:
			return fmt.Errorf("Too many arguments: %s", usage)
		}
		return nil
	}
}

func newShowCmd() *cobra.Command {
	var flags connFlags
	cmd := &cobra.Command{
		Use:   "show <table> [postgres-url | sqlite-file]",
		Short: "Print the columns and relations of a table",
		Long: "Print the columns and relations of a table. A schema.table name works; case does not matter.\n\n" +
			"The database is the argument, else $DATABASE_URL, else DATABASE_URL in ./.env.",
		Example: "  dovetail show users app.db\n  dovetail show --demo users",
		Args:    argsBetween(1, 2, "Name a table"),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			s, err := readSchema(cmd, args[1:], flags)
			if err != nil {
				return err
			}
			t, err := findTable(s, name)
			if err != nil {
				return err
			}
			return render.Show(cmd.OutOrStdout(), s, t)
		},
	}
	flags.add(cmd)
	return cmd
}
