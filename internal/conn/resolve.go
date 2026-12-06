// Package conn resolves which database to open and hides its password.
//
// Order: argument, $DATABASE_URL, DATABASE_URL in ./.env. The password comes
// from the URL, PGPASSWORD or ~/.pgpass (the driver reads the last two), else
// from a no-echo prompt. See docs/adr/0002.
package conn

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Kind is the type of database a connection points at.
type Kind string

// The supported kinds.
const (
	Postgres Kind = "postgres"
	SQLite   Kind = "sqlite"
)

// Connection is a resolved connection.
type Connection struct {
	Kind Kind
	// Addr is the string for the driver: a URL or keyword/value string for
	// Postgres, a file path for SQLite. It may hold a password. Never print it.
	Addr string
	// Display is Addr with passwords hidden. Use it in titles, logs and errors.
	Display string
}

// String returns the redacted form, so a stray %v cannot leak the password.
func (c Connection) String() string { return c.Display }

// Flags are the password flags. NoPrompt is -w; ForcePrompt is -W.
type Flags struct {
	NoPrompt    bool
	ForcePrompt bool
}

// ErrNoSource means no argument, $DATABASE_URL or .env named a database.
var ErrNoSource = errors.New("no database given; run `dovetail <url-or-sqlite-file>`, set $DATABASE_URL, or put DATABASE_URL in ./.env")

// Resolve picks the connection. args holds at most one connection (the
// argument). env looks up an environment variable. cwd is where to find .env.
// prompt may be nil: then dovetail never prompts.
func Resolve(args []string, env func(string) string, cwd string, flags Flags, prompt Prompter) (Connection, error) {
	if err := checkFlags(flags); err != nil {
		return Connection{}, err
	}
	raw, err := source(args, env, cwd)
	if err != nil {
		return Connection{}, err
	}
	c, err := classify(raw)
	if err != nil {
		return Connection{}, err
	}
	return finish(c, env, flags, prompt)
}

func checkFlags(flags Flags) error {
	if flags.NoPrompt && flags.ForcePrompt {
		return errors.New("-w and -W cannot be used together")
	}
	return nil
}

// finish adds the password to a PostgreSQL connection and sets Display.
func finish(c Connection, env func(string) string, flags Flags, prompt Prompter) (Connection, error) {
	if c.Kind == Postgres {
		addr, err := withPassword(c.Addr, env, flags, prompt)
		if err != nil {
			return Connection{}, err
		}
		c.Addr = addr
	}
	c.Display = Redact(c.Addr)
	return c, nil
}

// isPostgresURL reports whether raw starts with a PostgreSQL URL scheme.
func isPostgresURL(raw string) bool {
	lower := strings.ToLower(raw)
	return strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://")
}

func source(args []string, env func(string) string, cwd string) (string, error) {
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		return strings.TrimSpace(args[0]), nil
	}
	if v := strings.TrimSpace(env("DATABASE_URL")); v != "" {
		return v, nil
	}
	v, err := dotEnv(filepath.Join(cwd, ".env"), "DATABASE_URL")
	if err != nil {
		return "", err
	}
	if v != "" {
		return v, nil
	}
	return "", ErrNoSource
}

var reKV = regexp.MustCompile(`^\s*\w+\s*=`)

func classify(raw string) (Connection, error) {
	lower := strings.ToLower(raw)
	switch {
	case isPostgresURL(raw):
		if _, err := url.Parse(raw); err != nil {
			return Connection{}, badURL(err)
		}
		return Connection{Kind: Postgres, Addr: raw}, nil
	case strings.HasPrefix(lower, "sqlite://"):
		return Connection{Kind: SQLite, Addr: raw[len("sqlite://"):]}, nil
	case strings.HasPrefix(lower, "sqlite:"):
		return Connection{Kind: SQLite, Addr: raw[len("sqlite:"):]}, nil
	case reKV.MatchString(raw):
		return Connection{Kind: Postgres, Addr: raw}, nil
	}
	return Connection{Kind: SQLite, Addr: raw}, nil
}

// badURL is the error for a URL that does not parse. It holds the reason
// only, never the URL: that may hold a password.
func badURL(err error) error {
	return errors.New("invalid connection URL: " + urlReason(err))
}

// urlReason returns the reason of a url error without the URL itself.
func urlReason(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err.Error()
	}
	return "cannot parse"
}

// pgFields holds the parts of a Postgres string that matter for the password.
type pgFields struct {
	host, port, db, user string
	hasPassword          bool
}

var reKVPair = regexp.MustCompile(`(\w+)\s*=\s*('(?:\\.|[^'\\])*'|\S*)`)

func unquoteKV(v string) string {
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		v = v[1 : len(v)-1]
		v = strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(v)
	}
	return v
}

func parseFields(addr string, env func(string) string) (pgFields, *url.URL, error) {
	var f pgFields
	var u *url.URL
	if isPostgresURL(addr) {
		var err error
		u, err = url.Parse(addr)
		if err != nil {
			return f, nil, badURL(err)
		}
		q := u.Query()
		f.host, f.port = u.Hostname(), u.Port()
		if h := q.Get("host"); f.host == "" {
			f.host = h
		}
		f.db = strings.TrimPrefix(u.Path, "/")
		f.user = u.User.Username()
		if pw, ok := u.User.Password(); ok && pw != "" || q.Get("password") != "" {
			f.hasPassword = true
		}
	} else {
		for _, m := range reKVPair.FindAllStringSubmatch(addr, -1) {
			v := unquoteKV(m[2])
			switch strings.ToLower(m[1]) {
			case "host":
				f.host = v
			case "port":
				f.port = v
			case "dbname":
				f.db = v
			case "user":
				f.user = v
			case "password":
				f.hasPassword = v != ""
			}
		}
	}
	fallback := func(dst *string, key string) {
		if *dst == "" {
			*dst = env(key)
		}
	}
	fallback(&f.host, "PGHOST")
	fallback(&f.port, "PGPORT")
	fallback(&f.db, "PGDATABASE")
	fallback(&f.user, "PGUSER")
	fallback(&f.user, "USER")
	if f.host == "" {
		f.host = "localhost"
	}
	if f.port == "" {
		f.port = "5432"
	}
	if f.db == "" {
		f.db = f.user
	}
	return f, u, nil
}

func withPassword(addr string, env func(string) string, flags Flags, prompt Prompter) (string, error) {
	if flags.NoPrompt || prompt == nil && !flags.ForcePrompt {
		return addr, nil
	}
	f, u, err := parseFields(addr, env)
	if err != nil {
		return "", err
	}
	if !flags.ForcePrompt && (f.hasPassword || env("PGPASSWORD") != "" || pgpassHas(f, env)) {
		return addr, nil
	}
	if prompt == nil {
		return "", ErrNoTerminal
	}
	pw, err := prompt.Password(fmt.Sprintf("Password for %s@%s: ", f.user, f.host))
	if err != nil {
		if errors.Is(err, ErrNoTerminal) && !flags.ForcePrompt {
			return addr, nil // let the driver report the missing password
		}
		return "", err
	}
	return setPassword(addr, u, pw), nil
}

// setPassword puts pw in addr. u is the parsed URL, or nil for a
// keyword/value string.
func setPassword(addr string, u *url.URL, pw string) string {
	if u != nil {
		u.User = url.UserPassword(u.User.Username(), pw)
		q := u.Query()
		if q.Has("password") {
			q.Del("password")
			u.RawQuery = q.Encode()
		}
		return u.String()
	}
	return reKVPassword.ReplaceAllString(addr, "") + " password='" +
		strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(pw) + "'"
}

// pgpassHas reports whether the .pgpass file has a line for f.
func pgpassHas(f pgFields, env func(string) string) bool {
	path := env("PGPASSFILE")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		path = filepath.Join(home, ".pgpass")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	want := []string{f.host, f.port, f.db, f.user}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := splitPgpass(line)
		if len(parts) != 5 {
			continue
		}
		ok := true
		for i, w := range want {
			if parts[i] != "*" && parts[i] != w {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

// splitPgpass splits on ":" and honours "\:" and "\\" escapes.
func splitPgpass(line string) []string {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case c == '\\' && i+1 < len(line):
			i++
			cur.WriteByte(line[i])
		case c == ':':
			parts = append(parts, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(c)
		}
	}
	return append(parts, cur.String())
}

// dotEnv returns the value of key in the .env file at path. A missing file
// gives "" and no error.
func dotEnv(path, key string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read .env: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		return unquoteEnv(strings.TrimSpace(v)), nil
	}
	return "", nil
}

func unquoteEnv(v string) string {
	if v == "" {
		return v
	}
	if q := v[0]; q == '"' || q == '\'' {
		if end := strings.IndexByte(v[1:], q); end >= 0 {
			return v[1 : 1+end]
		}
		return v[1:]
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}
