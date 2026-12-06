package conn_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/awalvie/dovetail/internal/conn"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

type fakePrompt struct {
	answer string
	err    error
	calls  int
	label  string
}

func (f *fakePrompt) Password(label string) (string, error) {
	f.calls++
	f.label = label
	return f.answer, f.err
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func writeEnv(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPrecedence(t *testing.T) {
	dir := writeEnv(t, "DATABASE_URL=postgres://u:p@dotenv/d\n")
	env := envOf(map[string]string{"DATABASE_URL": "postgres://u:p@env/d"})

	c, err := conn.Resolve([]string{"postgres://u:p@arg/d"}, env, dir, conn.Flags{}, nil)
	if err != nil || !strings.Contains(c.Addr, "@arg/") {
		t.Fatalf("arg: %v %+v", err, c)
	}
	c, err = conn.Resolve(nil, env, dir, conn.Flags{}, nil)
	if err != nil || !strings.Contains(c.Addr, "@env/") {
		t.Fatalf("env: %v %+v", err, c)
	}
	c, err = conn.Resolve(nil, envOf(nil), dir, conn.Flags{}, nil)
	if err != nil || !strings.Contains(c.Addr, "@dotenv/") {
		t.Fatalf(".env: %v %+v", err, c)
	}
}

func TestNoSource(t *testing.T) {
	_, err := conn.Resolve(nil, envOf(nil), t.TempDir(), conn.Flags{}, nil)
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "dovetail") {
		t.Fatalf("want usage error, got %v", err)
	}
}

func TestKinds(t *testing.T) {
	tests := []struct {
		arg  string
		kind conn.Kind
		addr  string
	}{
		{"postgres://u:p@h/d", conn.Postgres, "postgres://u:p@h/d"},
		{"postgresql://u:p@h/d", conn.Postgres, "postgresql://u:p@h/d"},
		{"host=h user=u password=p dbname=d", conn.Postgres, "host=h user=u password=p dbname=d"},
		{"/tmp/app.db", conn.SQLite, "/tmp/app.db"},
		{"app.sqlite3", conn.SQLite, "app.sqlite3"},
		{"sqlite:///tmp/app.db", conn.SQLite, "/tmp/app.db"},
		{"sqlite:rel.db", conn.SQLite, "rel.db"},
	}
	for _, tt := range tests {
		c, err := conn.Resolve([]string{tt.arg}, envOf(nil), t.TempDir(), conn.Flags{NoPrompt: true}, nil)
		if err != nil {
			t.Fatalf("%s: %v", tt.arg, err)
		}
		if c.Kind != tt.kind || c.Addr != tt.addr {
			t.Errorf("%s: got %+v", tt.arg, c)
		}
	}
}

func TestDisplayIsRedacted(t *testing.T) {
	c, err := conn.Resolve([]string{"postgres://u:s3cret@h/d?sslpassword=k"}, envOf(nil), t.TempDir(), conn.Flags{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(c.Display, "s3cret") || strings.Contains(c.Display, "=k") {
		t.Fatalf("display leaks: %q", c.Display)
	}
	if strings.Contains(c.String(), "s3cret") {
		t.Fatalf("String leaks: %q", c.String())
	}
}

func TestPromptWhenNoPassword(t *testing.T) {
	p := &fakePrompt{answer: "typed pw"}
	env := envOf(map[string]string{"PGPASSFILE": "/nonexistent"})
	c, err := conn.Resolve([]string{"postgres://bob@db:5433/app"}, env, t.TempDir(), conn.Flags{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 || !strings.Contains(p.label, "bob") || !strings.Contains(p.label, "db") {
		t.Fatalf("prompt: %+v", p)
	}
	if !strings.Contains(c.Addr, "typed%20pw") {
		t.Fatalf("addr lacks password: %q", c.Addr)
	}
	if strings.Contains(c.Display, "typed") {
		t.Fatalf("display leaks: %q", c.Display)
	}
}

func TestPromptKeywordString(t *testing.T) {
	p := &fakePrompt{answer: "it's"}
	env := envOf(map[string]string{"PGPASSFILE": "/nonexistent"})
	c, err := conn.Resolve([]string{"host=db user=bob dbname=app"}, env, t.TempDir(), conn.Flags{}, p)
	if err != nil {
		t.Fatal(err)
	}
	if want := `host=db user=bob dbname=app password='it\'s'`; c.Addr != want {
		t.Fatalf("got %q want %q", c.Addr, want)
	}
}

func TestNoPromptWhenPasswordKnown(t *testing.T) {
	dir := t.TempDir()
	pgpass := writeFile(t, "# c\ndb:5432:app:bob:pw\n")
	tests := []struct {
		name string
		arg  string
		env  map[string]string
	}{
		{"in url", "postgres://bob:pw@db/app", nil},
		{"in query", "postgres://bob@db/app?password=pw", nil},
		{"in kv", "host=db password=pw", nil},
		{"PGPASSWORD", "postgres://bob@db/app", map[string]string{"PGPASSWORD": "pw"}},
		{"pgpass", "postgres://bob@db/app", map[string]string{"PGPASSFILE": pgpass}},
		{"pgpass wildcard", "postgres://bob@db/app", map[string]string{"PGPASSFILE": writeFile(t, "*:*:*:bob:pw\n")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &fakePrompt{answer: "x"}
			if _, err := conn.Resolve([]string{tt.arg}, envOf(tt.env), dir, conn.Flags{}, p); err != nil {
				t.Fatal(err)
			}
			if p.calls != 0 {
				t.Fatal("prompted")
			}
		})
	}
}

func TestPgpassNoMatchPrompts(t *testing.T) {
	p := &fakePrompt{answer: "x"}
	env := envOf(map[string]string{"PGPASSFILE": writeFile(t, "other:5432:app:bob:pw\n")})
	if _, err := conn.Resolve([]string{"postgres://bob@db/app"}, env, t.TempDir(), conn.Flags{}, p); err != nil {
		t.Fatal(err)
	}
	if p.calls != 1 {
		t.Fatal("want prompt")
	}
}

func TestFlagW(t *testing.T) {
	p := &fakePrompt{answer: "x"}
	env := envOf(map[string]string{"PGPASSWORD": "pw"})
	c, err := conn.Resolve([]string{"postgres://bob:old@db/app"}, env, t.TempDir(), conn.Flags{NoPrompt: true}, p)
	if err != nil || p.calls != 0 || !strings.Contains(c.Addr, ":old@") {
		t.Fatalf("-w: %v %d %q", err, p.calls, c.Addr)
	}
	c, err = conn.Resolve([]string{"postgres://bob:old@db/app"}, env, t.TempDir(), conn.Flags{ForcePrompt: true}, p)
	if err != nil || p.calls != 1 || !strings.Contains(c.Addr, ":x@") {
		t.Fatalf("-W: %v %d %q", err, p.calls, c.Addr)
	}
}

func TestNoPromptWithoutPasswordFlagW(t *testing.T) {
	p := &fakePrompt{answer: "x"}
	env := envOf(map[string]string{"PGPASSFILE": "/nonexistent"})
	c, err := conn.Resolve([]string{"postgres://bob@db/app"}, env, t.TempDir(), conn.Flags{NoPrompt: true}, p)
	if err != nil || p.calls != 0 || c.Addr != "postgres://bob@db/app" {
		t.Fatalf("%v %d %q", err, p.calls, c.Addr)
	}
}

func TestNoPromptForSQLite(t *testing.T) {
	p := &fakePrompt{}
	if _, err := conn.Resolve([]string{"a.db"}, envOf(nil), t.TempDir(), conn.Flags{ForcePrompt: true}, p); err != nil || p.calls != 0 {
		t.Fatalf("%v %d", err, p.calls)
	}
}

func TestPromptNoTerminal(t *testing.T) {
	env := envOf(map[string]string{"PGPASSFILE": "/nonexistent"})
	p := &fakePrompt{err: conn.ErrNoTerminal}
	// Automatic prompt: skip quietly and let the driver fail.
	if _, err := conn.Resolve([]string{"postgres://bob@db/app"}, env, t.TempDir(), conn.Flags{}, p); err != nil {
		t.Fatalf("auto: %v", err)
	}
	// -W: hard error.
	if _, err := conn.Resolve([]string{"postgres://bob@db/app"}, env, t.TempDir(), conn.Flags{ForcePrompt: true}, p); !errors.Is(err, conn.ErrNoTerminal) {
		t.Fatalf("-W: %v", err)
	}
}

func TestBothFlags(t *testing.T) {
	_, err := conn.Resolve([]string{"a.db"}, envOf(nil), t.TempDir(), conn.Flags{NoPrompt: true, ForcePrompt: true}, nil)
	if err == nil {
		t.Fatal("want error")
	}
}

func TestDotEnvParsing(t *testing.T) {
	tests := []struct{ name, content, want string }{
		{"plain", "A=1\nDATABASE_URL=a.db\n", "a.db"},
		{"export", "export DATABASE_URL=a.db\n", "a.db"},
		{"double quotes", `DATABASE_URL="postgres://u:p@h/d?x=a b"` + "\n", "postgres://u:p@h/d?x=a b"},
		{"single quotes", "DATABASE_URL='a.db'\n", "a.db"},
		{"comment line", "# DATABASE_URL=wrong.db\nDATABASE_URL=right.db\n", "right.db"},
		{"inline comment", "DATABASE_URL=a.db # note\n", "a.db"},
		{"crlf", "DATABASE_URL=a.db\r\n", "a.db"},
		{"spaces", "DATABASE_URL = a.db\n", "a.db"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := conn.Resolve(nil, envOf(nil), writeEnv(t, tt.content), conn.Flags{NoPrompt: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if c.Addr != tt.want {
				t.Errorf("got %q want %q", c.Addr, tt.want)
			}
		})
	}
}

func TestErrorsRedact(t *testing.T) {
	// A bad URL must not echo its password.
	_, err := conn.Resolve([]string{"postgres://u:s3cret@h:badport/d"}, envOf(nil), t.TempDir(), conn.Flags{NoPrompt: true}, nil)
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Fatalf("error leaks: %v", err)
	}
}
