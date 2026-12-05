// Package cli holds the dovetail commands.
package cli

import (
	"github.com/spf13/cobra"
)

// NewRootCmd builds the dovetail command tree.
func NewRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
		Use:           "dovetail",
		Short:         "Show the schema of a live database in the terminal",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	addDemoFlag(root)
	root.AddCommand(newShowCmd())
	root.AddCommand(newExportCmd())
	return root
}
