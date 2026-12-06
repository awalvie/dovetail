// Package cli holds the dovetail commands.
package cli

import (
	"context"
	"io"

	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/spf13/cobra"
)

// runTUI opens the TUI. Tests replace it.
var runTUI = func(ctx context.Context, in io.Reader, out io.Writer, s *schema.Schema, title string) error {
	return tui.Run(ctx, in, out, s, title)
}

// NewRootCmd builds the dovetail command tree.
func NewRootCmd(version string) *cobra.Command {
	var flags connFlags
	root := &cobra.Command{
		Use:   "dovetail [postgres-url | sqlite-file]",
		Short: "Show the schema of a live database in the terminal",
		Long: "Show the schema of a live database in the terminal.\n\n" +
			"With no command, dovetail opens the table view. The database is the argument,\n" +
			"else $DATABASE_URL, else DATABASE_URL in ./.env.",
		Example:       "  dovetail app.db\n  dovetail postgres://localhost/app",
		Args:          cobra.MaximumNArgs(1),
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, title, err := loadSchema(cmd, args, flags)
			if err != nil {
				return err
			}
			return runTUI(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), s, title)
		},
	}
	flags.add(root)
	addDemoFlag(root)
	root.AddCommand(newShowCmd())
	root.AddCommand(newImpactCmd())
	root.AddCommand(newExportCmd())
	return root
}
