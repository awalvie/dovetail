package cli

import (
	"fmt"

	"github.com/awalvie/dovetail/internal/render"
	"github.com/spf13/cobra"
)

func newShowCmd() *cobra.Command {
	var flags connFlags
	cmd := &cobra.Command{
		Use:   "show <table> [postgres-url | sqlite-file]",
		Short: "Print the columns and relations of a table",
		Long: "Print the columns and relations of a table.\n\n" +
			"The database is the argument, else $DATABASE_URL, else DATABASE_URL in ./.env.",
		Example: "  dovetail show users app.db",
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
				return render.Show(cmd.OutOrStdout(), s, found[0])
			default:
				return fmt.Errorf("%d tables are named %q; name the schema", len(found), name)
			}
		},
	}
	flags.add(cmd)
	return cmd
}
