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
	return readConn(cmd.Context(), c)
}

// readConn reads the schema of c. It returns the schema and c.Display.
func readConn(ctx context.Context, c conn.Connection) (*schema.Schema, string, error) {
	reader, err := readerFor(c)
	if err != nil {
		return nil, "", redactErr(err)
	}
	s, err := reader.Read(ctx, c.Addr)
	return s, c.Display, redactErr(err)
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
	if errors.Is(err, conn.ErrNoSource) || errors.Is(err, conn.ErrPasswordNeeded) {
		return err // holds no secret; callers test for it
	}
	return errors.New(conn.Redact(err.Error()))
}

// askPassword is the Prompter of the picker. The TUI owns the terminal, so
// it cannot ask: it fails with conn.ErrPasswordNeeded, and the picker asks.
// Once the picker has a password, it passes it in pw.
type askPassword struct{ pw string }

func (a askPassword) Password(string) (string, error) {
	if a.pw == "" {
		return "", conn.ErrPasswordNeeded
	}
	return a.pw, nil
}

// loadSaved returns the loader that the connection picker uses.
func loadSaved(f connFlags) tui.LoadFunc {
	return func(ctx context.Context, s conn.Saved, pw string) (*schema.Schema, string, error) {
		flags := conn.Flags{NoPrompt: f.noPrompt, ForcePrompt: f.forcePrompt}
		c, err := conn.ResolveSaved(s, os.Getenv, flags, askPassword{pw}, conn.PasswordTimeout)
		if err != nil {
			return nil, "", redactErr(err)
		}
		return readConn(ctx, c)
	}
}
