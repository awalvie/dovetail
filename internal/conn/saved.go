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
	"regexp"
	"strings"
	"syscall"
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
	for i := range f.Connections {
		f.Connections[i].URL = StripPassword(f.Connections[i].URL)
	}
	return f.Connections, nil
}

// AddSaved validates s, strips the password from its URL, and saves it.
// It returns what it saved.
func AddSaved(s Saved) (Saved, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.URL = StripPassword(strings.TrimSpace(s.URL))
	s.PasswordCommand = strings.TrimSpace(s.PasswordCommand)
	if s.Name == "" {
		return s, errors.New("the name is empty")
	}
	if s.URL == "" {
		return s, errors.New("the URL or file is empty")
	}
	c, err := classify(s.URL)
	if err != nil {
		return s, err
	}
	if s.PasswordCommand != "" && c.Kind != Postgres {
		return s, errors.New("password_command works for PostgreSQL only")
	}
	list, err := LoadSaved()
	if err != nil {
		return s, err
	}
	for _, o := range list {
		if o.Name == s.Name {
			return s, fmt.Errorf("a connection named %q exists", s.Name)
		}
	}
	return s, writeSaved(append(list, s))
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

var reSSLPassword = regexp.MustCompile(`(?i)\s*\bsslpassword\s*=\s*(?:'(?:\\.|[^'\\])*'|\S*)`)

// StripPassword removes passwords from a URL or a keyword/value DSN.
func StripPassword(raw string) string {
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		u, err := url.Parse(raw)
		if err != nil {
			return Redact(raw)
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
		return u.String()
	}
	if reKV.MatchString(raw) {
		return strings.TrimSpace(reKVPassword.ReplaceAllString(reSSLPassword.ReplaceAllString(raw, ""), ""))
	}
	return raw
}

// ResolveSaved turns a saved connection into a Connection. If it has a
// password_command, it runs the command for the password. The command runs
// only if s is in the user's own config file, and that file is not writable
// by group or others.
func ResolveSaved(s Saved, env func(string) string, flags Flags, timeout time.Duration) (Connection, error) {
	c, err := classify(s.URL)
	if err != nil {
		return Connection{}, err
	}
	if c.Kind == Postgres && s.PasswordCommand != "" {
		if err := checkCommandSource(s); err != nil {
			return Connection{}, err
		}
		pw, err := runPasswordCommand(s.PasswordCommand, timeout)
		if err != nil {
			return Connection{}, err
		}
		_, u, err := parseFields(c.DSN, env)
		if err != nil {
			return Connection{}, err
		}
		c.DSN = setPassword(c.DSN, u, pw)
	} else if c.Kind == Postgres {
		if c.DSN, err = withPassword(c.DSN, env, flags, nil); err != nil {
			return Connection{}, err
		}
	}
	c.Display = Redact(c.DSN)
	return c, nil
}

func checkCommandSource(s Saved) error {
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
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("password_command refused: %s is not owned by you", path)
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
