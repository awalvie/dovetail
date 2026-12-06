package conn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// PasswordTimeout is how long a password_command may run.
const PasswordTimeout = 30 * time.Second

// Saved is a saved connection. Only these fields reach the file (an
// allow-list), and URL never holds a password. See docs/adr/0002.
type Saved struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	// PasswordCommand prints the password on stdout. Postgres only.
	PasswordCommand string `json:"password_command,omitempty"`
}

type savedFile struct {
	Version     int     `json:"version"`
	Connections []Saved `json:"connections"`
}

// SavedPath is the file of saved connections:
// $XDG_CONFIG_HOME/dovetail/connections.json, else ~/.config/dovetail/.
func SavedPath() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "dovetail", "connections.json"), nil
}

// LoadSaved reads the saved connections. A missing file gives none.
// Unknown fields are dropped, and passwords in a URL are stripped.
func LoadSaved() ([]Saved, error) {
	path, err := SavedPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read saved connections: %w", err)
	}
	var f savedFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("read %s: not valid JSON", path)
	}
	for i, c := range f.Connections {
		u, err := StripPassword(c.URL)
		if err != nil {
			return nil, fmt.Errorf("read %s: connection %q: %w", path, c.Name, err)
		}
		f.Connections[i].URL = u
	}
	return f.Connections, nil
}

// AddSaved validates s, strips the password from its URL, and saves it.
// It returns what it saved.
func AddSaved(s Saved) (Saved, error) { return saveAs("", s) }

// UpdateSaved is AddSaved for a connection that exists: it replaces the
// connection named old, in place. The name may change, but not to the
// name of another connection.
func UpdateSaved(old string, s Saved) (Saved, error) { return saveAs(old, s) }

// saveAs saves s. With old set it replaces the connection of that name.
func saveAs(old string, s Saved) (Saved, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.URL = strings.TrimSpace(s.URL)
	s.PasswordCommand = strings.TrimSpace(s.PasswordCommand)
	if s.Name == "" {
		return s, errors.New("the name is empty")
	}
	if s.URL == "" {
		return s, errors.New("the URL or file is empty")
	}
	var err error
	if s.URL, err = StripPassword(s.URL); err != nil {
		return s, err
	}
	c, err := classify(s.URL)
	if err != nil {
		return s, err
	}
	if s.PasswordCommand != "" {
		if c.Kind != Postgres {
			return s, errors.New("password_command works for PostgreSQL only")
		}
		if err := commandSupported(); err != nil {
			return s, err
		}
	}
	list, err := LoadSaved()
	if err != nil {
		return s, err
	}
	at := -1
	for i, o := range list {
		if old != "" && o.Name == old {
			at = i
		} else if o.Name == s.Name {
			return s, fmt.Errorf("a connection named %q exists", s.Name)
		}
	}
	if old == "" {
		return s, writeSaved(append(list, s))
	}
	if at < 0 {
		return s, fmt.Errorf("no connection named %q", old)
	}
	list[at] = s
	return s, writeSaved(list)
}

// DeleteSaved removes the saved connection with this name.
func DeleteSaved(name string) error {
	list, err := LoadSaved()
	if err != nil {
		return err
	}
	for i, o := range list {
		if o.Name == name {
			return writeSaved(append(list[:i:i], list[i+1:]...))
		}
	}
	return fmt.Errorf("no connection named %q", name)
}

func writeSaved(list []Saved) error {
	path, err := SavedPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(savedFile{Version: 1, Connections: list}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "connections-*.tmp") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// StripPassword removes passwords from a URL or a keyword/value string.
// It fails if a PostgreSQL URL does not parse: it cannot find the password
// there, and it must not save a guess.
func StripPassword(raw string) (string, error) {
	if isPostgresURL(raw) {
		u, err := url.Parse(raw)
		if err != nil {
			return "", badURL(err)
		}
		if u.User != nil {
			u.User = url.User(u.User.Username())
		}
		q := u.Query()
		if q.Has("password") || q.Has("sslpassword") {
			q.Del("password")
			q.Del("sslpassword")
			u.RawQuery = q.Encode()
		}
		return u.String(), nil
	}
	if reKV.MatchString(raw) {
		return strings.TrimSpace(reKVPassword.ReplaceAllString(reSSLPassword.ReplaceAllString(raw, ""), "")), nil
	}
	return raw, nil
}

// ResolveSaved turns a saved connection into a Connection. The password
// comes from its password_command, else as in Resolve. -W skips the command.
// If the command fails, ResolveSaved asks with prompt, when it can. The
// command runs only if s is in the user's own config file, and that file is
// not writable by group or others.
func ResolveSaved(s Saved, env func(string) string, flags Flags, prompt Prompter, timeout time.Duration) (Connection, error) {
	if err := checkFlags(flags); err != nil {
		return Connection{}, err
	}
	c, err := classify(s.URL)
	if err != nil {
		return Connection{}, err
	}
	if c.Kind != Postgres || s.PasswordCommand == "" || flags.ForcePrompt {
		return finish(c, env, flags, prompt)
	}
	pw, err := commandPassword(s, timeout)
	if err == nil {
		_, u, perr := parseFields(c.Addr, env)
		if perr != nil {
			return Connection{}, perr
		}
		c.Addr = setPassword(c.Addr, u, pw)
		c.Display = Redact(c.Addr)
		return c, nil
	}
	if flags.NoPrompt || prompt == nil {
		return Connection{}, err
	}
	c, perr := finish(c, env, Flags{ForcePrompt: true}, prompt)
	if errors.Is(perr, ErrNoTerminal) {
		return Connection{}, err // no way to ask: show why the command failed
	}
	return c, perr
}

// commandPassword runs the password_command of s, if s may run it.
func commandPassword(s Saved, timeout time.Duration) (string, error) {
	if err := checkCommandSource(s); err != nil {
		return "", err
	}
	return runPasswordCommand(s.PasswordCommand, timeout)
}

func checkCommandSource(s Saved) error {
	if err := commandSupported(); err != nil {
		return err
	}
	path, err := SavedPath()
	if err != nil {
		return err
	}
	list, err := LoadSaved()
	if err != nil {
		return err
	}
	found := false
	for _, o := range list {
		if o.Name == s.Name && o.URL == s.URL && o.PasswordCommand == s.PasswordCommand {
			found = true
		}
	}
	if !found {
		return errors.New("password_command refused: the connection is not in your own config file")
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("password_command refused: %s is writable by group or others", path)
	}
	if err := checkOwner(st); err != nil {
		return fmt.Errorf("password_command refused: %s: %w", path, err)
	}
	return nil
}

// runPasswordCommand runs cmd with the shell and returns its output with
// the trailing newline cut. It never shows stderr: that may hold secrets.
func runPasswordCommand(cmd string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, "sh", "-c", cmd)
	c.WaitDelay = time.Second
	out, err := c.Output() // stderr is dropped
	if ctx.Err() != nil {
		return "", fmt.Errorf("password_command timed out after %s", timeout)
	}
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", fmt.Errorf("password_command failed (exit %d)", ee.ExitCode())
		}
		return "", errors.New("password_command did not run")
	}
	pw := strings.TrimRight(string(out), "\r\n")
	if pw == "" {
		return "", errors.New("password_command printed no password")
	}
	return pw, nil
}
