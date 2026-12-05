package cli

import (
	"errors"

	"github.com/awalvie/dovetail/internal/render"
	"github.com/spf13/cobra"
)

func newExportCmd() *cobra.Command {
	var flags connFlags
	var mermaid bool
	cmd := &cobra.Command{
		Use:   "export --mermaid [postgres-url | sqlite-file]",
		Short: "Print the whole schema as a diagram in another format",
		Long: "Print the whole schema as a Mermaid ER diagram.\n\n" +
			"The database is the argument, else $DATABASE_URL, else DATABASE_URL in ./.env.",
		Example: "  dovetail export --mermaid app.db > schema.mmd",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !mermaid {
				return errors.New("name a format: --mermaid")
			}
			s, err := readSchema(cmd, args, flags)
			if err != nil {
				return err
			}
			return render.Mermaid(cmd.OutOrStdout(), s)
		},
	}
	cmd.Flags().BoolVar(&mermaid, "mermaid", false, "print a Mermaid erDiagram")
	flags.add(cmd)
	return cmd
}
