package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/awalvie/dovetail/internal/catalog"
	"github.com/awalvie/dovetail/internal/catalog/postgres"
	"github.com/awalvie/dovetail/internal/catalog/sqlite"
	"github.com/awalvie/dovetail/internal/conn"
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

// connect resolves the connection from args, $DATABASE_URL and ./.env.
func connect(args []string, f connFlags) (conn.Connection, error) {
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
	return errors.New(conn.Redact(err.Error()))
}
