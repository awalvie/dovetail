package conn_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/awalvie/dovetail/internal/conn"
)

func configHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	return dir
}

func TestSavedEmpty(t *testing.T) {
	configHome(t)
	list, err := conn.LoadSaved()
	if err != nil || len(list) != 0 {
		t.Fatalf("got %v, %v", list, err)
	}
}

func TestSaveStripsPassword(t *testing.T) {
	home := configHome(t)
	cases := []struct{ in, want string }{
		{"postgres://bob:s3cret@db/app", "postgres://bob@db/app"},
		{"postgres://bob@db/app?password=s3cret&sslmode=x", "postgres://bob@db/app?sslmode=x"},
		{"host=db user=bob password='s3 cret' dbname=app", "host=db user=bob dbname=app"},
	}
	for i, c := range cases {
		got, err := conn.AddSaved(conn.Saved{Name: string(rune('a' + i)), URL: c.in})
		if err != nil {
			t.Fatal(err)
		}
		if got.URL != c.want {
			t.Errorf("stored %q, want %q", got.URL, c.want)
		}
	}
	data, err := os.ReadFile(filepath.Join(home, "dovetail", "connections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "s3") {
		t.Fatalf("file holds a password:\n%s", data)
	}
}

func TestSavedFilePermissions(t *testing.T) {
	home := configHome(t)
	if _, err := conn.AddSaved(conn.Saved{Name: "x", URL: "postgres://db/app"}); err != nil {
		t.Fatal(err)
	}
	dir, file := filepath.Join(home, "dovetail"), filepath.Join(home, "dovetail", "connections.json")
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v", st.Mode().Perm())
	}
	if st, _ := os.Stat(file); st.Mode().Perm() != 0o600 {
		t.Errorf("file mode %v", st.Mode().Perm())
	}
}

func TestSavedAllowList(t *testing.T) {
	home := configHome(t)
	dir := filepath.Join(home, "dovetail")
	_ = os.MkdirAll(dir, 0o700)
	raw := `{"version":1,"connections":[{"name":"n","url":"postgres://u:pw@h/d","password":"pw","extra":1}]}`
	_ = os.WriteFile(filepath.Join(dir, "connections.json"), []byte(raw), 0o600)
	list, err := conn.LoadSaved()
	if err != nil || len(list) != 1 || list[0].URL != "postgres://u@h/d" {
		t.Fatalf("got %v, %v", list, err)
	}
	if _, err := conn.AddSaved(conn.Saved{Name: "m", URL: "app.db"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "connections.json"))
	var f struct {
		Connections []map[string]any
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Connections {
		for k := range c {
			if k != "name" && k != "url" && k != "password_command" {
				t.Errorf("field %q saved", k)
			}
		}
	}
}

func TestAddDeleteSaved(t *testing.T) {
	configHome(t)
	for _, n := range []string{"a", "b"} {
		if _, err := conn.AddSaved(conn.Saved{Name: n, URL: "postgres://db/" + n}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := conn.AddSaved(conn.Saved{Name: "a", URL: "x.db"}); err == nil {
		t.Error("duplicate name accepted")
	}
	if _, err := conn.AddSaved(conn.Saved{Name: " ", URL: "x.db"}); err == nil {
		t.Error("empty name accepted")
	}
	if _, err := conn.AddSaved(conn.Saved{Name: "c", URL: ""}); err == nil {
		t.Error("empty url accepted")
	}
	if err := conn.DeleteSaved("a"); err != nil {
		t.Fatal(err)
	}
	list, _ := conn.LoadSaved()
	if len(list) != 1 || list[0].Name != "b" {
		t.Fatalf("got %v", list)
	}
	if err := conn.DeleteSaved("zz"); err == nil {
		t.Error("delete of a missing name worked")
	}
}

func TestPasswordCommandNotForSQLite(t *testing.T) {
	configHome(t)
	if _, err := conn.AddSaved(conn.Saved{Name: "s", URL: "app.db", PasswordCommand: "echo x"}); err == nil {
		t.Fatal("password_command accepted for SQLite")
	}
}

// own saves one connection with a command and returns it.
func own(t *testing.T, cmd string) conn.Saved {
	t.Helper()
	s, err := conn.AddSaved(conn.Saved{Name: "p", URL: "postgres://bob@db/app", PasswordCommand: cmd})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPasswordCommandRuns(t *testing.T) {
	configHome(t)
	s := own(t, "printf 's3cret\\n'")
	c, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "postgres://bob:s3cret@db/app" {
		t.Errorf("addr %q", c.Addr)
	}
	if strings.Contains(c.Display, "s3cret") {
		t.Errorf("display %q", c.Display)
	}
}

func TestPasswordCommandFileWritable(t *testing.T) {
	home := configHome(t)
	s := own(t, "echo x")
	if err := os.Chmod(filepath.Join(home, "dovetail", "connections.json"), 0o666); err != nil {
		t.Fatal(err)
	}
	_, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{}, time.Second)
	if err == nil || !strings.Contains(err.Error(), "writable") {
		t.Fatalf("got %v", err)
	}
}

func TestPasswordCommandFailureHidesStderr(t *testing.T) {
	configHome(t)
	s := own(t, "echo TOPSECRET >&2; exit 3")
	_, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{}, time.Second)
	if err == nil || strings.Contains(err.Error(), "TOPSECRET") {
		t.Fatalf("got %v", err)
	}
}

func TestPasswordCommandTimeout(t *testing.T) {
	configHome(t)
	s := own(t, "sleep 5")
	start := time.Now()
	_, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{}, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("did not stop at the timeout")
	}
}

func TestPasswordCommandOnlyFromOwnConfig(t *testing.T) {
	configHome(t)
	s := conn.Saved{Name: "p", URL: "postgres://bob@db/app", PasswordCommand: "echo x"}
	if _, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{}, time.Second); err == nil {
		t.Fatal("command ran for a connection not in the config file")
	}
}

func TestResolveSavedPlain(t *testing.T) {
	configHome(t)
	s, _ := conn.AddSaved(conn.Saved{Name: "l", URL: "sqlite:app.db"})
	c, err := conn.ResolveSaved(s, os.Getenv, conn.Flags{}, time.Second)
	if err != nil || c.Kind != conn.SQLite || c.Addr != "app.db" {
		t.Fatalf("got %v, %v", c, err)
	}
}
