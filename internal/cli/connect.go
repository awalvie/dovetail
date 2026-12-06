package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/awalvie/dovetail/internal/catalog"
	"github.com/awalvie/dovetail/internal/catalog/postgres"
	"github.com/awalvie/dovetail/internal/catalog/sqlite"
	"github.com/awalvie/dovetail/internal/conn"
	"github.com/awalvie/dovetail/internal/schema"
	"github.com/awalvie/dovetail/internal/tui"
	"github.com/spf13/cobra"
)

// connFlags are the password flags, shared by every command that connects.
type connFlags struct{ noPrompt, forcePrompt bool }

func (f *connFlags) add(cmd *cobra.Command) {
	cmd.Flags().BoolVarP(&f.noPrompt, "no-password", "w", false, "never prompt for a password")
	cmd.Flags().BoolVarP(&f.forcePrompt, "password", "W", false, "always prompt for a password")
}

// prompter is replaced in tests.
var prompter conn.Prompter = conn.TerminalPrompter{}

// addDemoFlag adds --demo to the root command, for every command below it.
func addDemoFlag(root *cobra.Command) {
	root.PersistentFlags().Bool("demo", false, "use the built-in sample database; needs no connection")
}

// connect resolves the connection from --demo, args, $DATABASE_URL and
// ./.env. Call cleanup when done with the connection.
func connect(cmd *cobra.Command, args []string, f connFlags) (c conn.Connection, cleanup func(), err error) {
	if demo, _ := cmd.Flags().GetBool("demo"); demo {
		if len(args) > 0 {
			return c, nil, errors.New("--demo takes no database argument")
		}
		return conn.Demo()
	}
	c, err = connectArgs(args, f)
	return c, func() {}, err
}

// readSchema connects and reads the schema, hiding passwords in errors.
func readSchema(cmd *cobra.Command, args []string, f connFlags) (*schema.Schema, error) {
	s, _, err := loadSchema(cmd, args, f)
	return s, err
}

// loadSchema is readSchema that also returns the connection as it is safe
// to show: no password.
func loadSchema(cmd *cobra.Command, args []string, f connFlags) (*schema.Schema, string, error) {
	c, cleanup, err := connect(cmd, args, f)
	if err != nil {
		return nil, "", redactErr(err)
	}
	defer cleanup()
	reader, err := readerFor(c)
	if err != nil {
		return nil, "", redactErr(err)
	}
	s, err := reader.Read(cmd.Context(), c.Addr)
	return s, conn.Redact(c.Display), redactErr(err)
}

func connectArgs(args []string, f connFlags) (conn.Connection, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return conn.Connection{}, err
	}
	return conn.Resolve(args, os.Getenv, cwd, conn.Flags{NoPrompt: f.noPrompt, ForcePrompt: f.forcePrompt}, prompter)
}

// readerFor picks the catalog reader for a connection.
func readerFor(c conn.Connection) (catalog.Reader, error) {
	switch c.Kind {
	case conn.SQLite:
		return sqlite.Reader{}, nil
	case conn.Postgres:
		return postgres.Reader{}, nil
	}
	return nil, fmt.Errorf("%s: %s databases are not supported yet", c.Display, c.Kind)
}

// redactErr hides passwords in an error from a driver.
func redactErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, conn.ErrNoSource) {
		return err // holds no secret; the root command tests for it
	}
	return errors.New(conn.Redact(err.Error()))
}

// loadSaved returns the loader that the connection picker uses. It never
// prompts: the TUI owns the terminal.
func loadSaved(f connFlags) tui.LoadFunc {
	return func(ctx context.Context, s conn.Saved) (*schema.Schema, string, error) {
		c, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{NoPrompt: f.noPrompt}, conn.PasswordTimeout)
		if err != nil {
			return nil, "", redactErr(err)
		}
		reader, err := readerFor(c)
		if err != nil {
			return nil, "", redactErr(err)
		}
		sch, err := reader.Read(ctx, c.Addr)
		return sch, conn.Redact(c.Display), redactErr(err)
	}
}
