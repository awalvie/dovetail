package conn

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"
)

// ErrNoTerminal means a password prompt is not possible: no terminal.
var ErrNoTerminal = errors.New("no terminal to prompt for a password; set PGPASSWORD or use ~/.pgpass")

// ErrPasswordNeeded means the caller must ask for a password and try again.
// A Prompter that cannot ask itself, such as the picker's, returns it.
var ErrPasswordNeeded = errors.New("password needed")

// Prompter asks the user for a password. label says what the password is for.
type Prompter interface {
	Password(label string) (string, error)
}

// TerminalPrompter reads a password from the terminal with no echo.
type TerminalPrompter struct{}

// Password prints label to stderr and reads one line from the terminal.
func (TerminalPrompter) Password(label string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return "", ErrNoTerminal
		}
		tty = os.Stdin
	} else {
		defer tty.Close()
	}
	fmt.Fprint(tty, label)
	b, err := term.ReadPassword(int(tty.Fd()))
	fmt.Fprintln(tty)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(b), nil
}
