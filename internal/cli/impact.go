package cli

import (
	"fmt"

	"github.com/awalvie/dovetail/internal/impact"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/spf13/cobra"
)

func newImpactCmd() *cobra.Command {
	var flags connFlags
	cmd := &cobra.Command{
		Use:   "impact <table> [postgres-url | sqlite-file]",
		Short: "Print what a delete in a table removes, nulls or blocks",
		Long: "Print the delete impact of a table: the rows that a delete removes, nulls or\n" +
			"blocks through ON DELETE rules.\n\n" +
			"The database is the argument, else $DATABASE_URL, else DATABASE_URL in ./.env.",
		Example: "  dovetail impact users app.db",
		Args:    cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			s, err := readSchema(cmd, args[1:], flags)
			if err != nil {
				return err
			}
			found := s.Find(name)
			switch len(found) {
			case 0:
				return fmt.Errorf("no table named %q", name)
			case 1:
			default:
				return fmt.Errorf("%d tables are named %q; name the schema", len(found), name)
			}
			t := found[0]
			if t.Kind == schema.KindView || t.Kind == schema.KindMaterializedView {
				return fmt.Errorf("%s is a %s: it holds no rows to delete", name, t.Kind)
			}
			return render.Impact(cmd.OutOrStdout(), s, impact.Of(s, t))
		},
	}
	flags.add(cmd)
	return cmd
}
