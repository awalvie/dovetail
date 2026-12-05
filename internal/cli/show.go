package cli

import (
	"fmt"

	"github.com/awalvie/dovetail/internal/catalog"
	"github.com/awalvie/dovetail/internal/catalog/sqlite"
	"github.com/awalvie/dovetail/internal/render"
	"github.com/spf13/cobra"
)

func newShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "show <table> <sqlite-file>",
		Short:   "Print the columns and relations of a table",
		Example: "  dovetail show users app.db",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, conn := args[0], args[1]
			var reader catalog.Reader = sqlite.Reader{}
			s, err := reader.Read(cmd.Context(), conn)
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
}
