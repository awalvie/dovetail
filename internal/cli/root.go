// Package cli holds the dovetail commands.
package cli

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/awalvie/dovetail/internal/conn"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// runTUI opens the TUI. Tests replace it.
var runTUI = func(ctx context.Context, in io.Reader, out io.Writer, s *schema.Schema, title string, load tui.LoadFunc) error {
	return tui.RunOn(ctx, in, out, s, title, load)
}

// runPicker opens the connection picker. Tests replace it.
var runPicker = func(ctx context.Context, in io.Reader, out io.Writer, load tui.LoadFunc) error {
	return tui.RunPicker(ctx, in, out, load)
}

// isTerminal reports whether stdin is a terminal. Tests replace it.
var isTerminal = func() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// NewRootCmd builds the dovetail command tree.
func NewRootCmd(version string) *cobra.Command {
	var flags connFlags
	root := &cobra.Command{
		Use:   "dovetail [postgres-url | sqlite-file]",
		Short: "Show the schema of a live database in the terminal",
		Long: "Show the schema of a live database in the terminal.\n\n" +
			"With no command, dovetail opens the table view. The database is the argument,\n" +
			"else $DATABASE_URL, else DATABASE_URL in ./.env. With none of them, and in a\n" +
			"terminal, dovetail opens the connection picker.",
		Example:       "  dovetail app.db\n  dovetail postgres://localhost/app",
		Args:          argsBetween(0, 1, ""),
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, title, err := loadSchema(cmd, args, flags)
			if errors.Is(err, conn.ErrNoSource) && isTerminal() {
				return runPicker(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), loadSaved(flags))
			}
			if err != nil {
				return err
			}
			return runTUI(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), s, title, loadSaved(flags))
		},
	}
	flags.add(root)
	addDemoFlag(root)
	root.AddCommand(newShowCmd())
	root.AddCommand(newImpactCmd())
	root.AddCommand(newExportCmd())
	return root
}
