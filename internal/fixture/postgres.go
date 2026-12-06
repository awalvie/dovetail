package fixture

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// Postgres is a throwaway PostgreSQL server. It listens on a unix socket
// only.
type Postgres struct {
	// URL connects to the database that holds the loaded fixture.
	URL string
	// Major is the major version of the server.
	Major int

	bin   string
	extra map[int]string
	dir   string
	cmd   *exec.Cmd
}

// PostgresBins lists the folders that hold the PostgreSQL tools to test
// with: the folders in $DOVETAIL_PG_BINS (a path list), else the folder of
// the tools on PATH. It is empty when there are none.
func PostgresBins() []string {
	var dirs []string
	if env := os.Getenv("DOVETAIL_PG_BINS"); env != "" {
		dirs = filepath.SplitList(env)
	} else if p, err := exec.LookPath("postgres"); err == nil {
		dirs = []string{filepath.Dir(p)}
	}
	var ok []string
	for _, d := range dirs {
		if haveTools(d) {
			ok = append(ok, d)
		}
	}
	return ok
}

func haveTools(dir string) bool {
	for _, tool := range []string{"initdb", "postgres"} {
		if st, err := os.Stat(filepath.Join(dir, tool)); err != nil || st.IsDir() {
			return false
		}
	}
	return true
}

// extraVersions are the versions that have their own fixture file.
var extraVersions = []int{15, 18}

// StartPostgres starts a server with the tools in bin, in a temp dir, and
// loads testdata/<name> into the database "fixture". Call Stop when done.
func StartPostgres(bin, name string) (*Postgres, error) {
	_, here, _, _ := runtime.Caller(0)
	src, err := os.ReadFile(filepath.Join(filepath.Dir(here), "..", "..", "testdata", name))
	if err != nil {
		return nil, err
	}
	// Unix socket paths are short, so keep the dir path short.
	dir, err := os.MkdirTemp("/tmp", "dvpg")
	if err != nil {
		return nil, err
	}
	p := &Postgres{dir: dir, bin: bin}
	extra := map[int]string{} // version -> SQL that needs that version
	for _, v := range extraVersions {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(here), "..", "..", "testdata", fmt.Sprintf("%s_pg%d.sql", strings.TrimSuffix(name, ".sql"), v)))
		if err == nil {
			extra[v] = string(b)
		}
	}
	if err := p.start(string(src), extra); err != nil {
		p.Stop()
		return nil, err
	}
	return p, nil
}

func (p *Postgres) start(load string, extra map[int]string) error {
	data := filepath.Join(p.dir, "data")
	sock := filepath.Join(p.dir, "sock")
	if err := os.Mkdir(sock, 0o700); err != nil {
		return err
	}
	if out, err := exec.Command(filepath.Join(p.bin, "initdb"), "-D", data, "-U", "postgres", "-A", "trust", "--no-sync").CombinedOutput(); err != nil {
		return fmt.Errorf("initdb: %v\n%s", err, out)
	}
	var log bytes.Buffer
	p.cmd = exec.Command(filepath.Join(p.bin, "postgres"), "-D", data, "-k", sock, "-c", "listen_addresses=", "-c", "fsync=off")
	p.cmd.Stdout, p.cmd.Stderr = &log, &log
	if err := p.cmd.Start(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var conn *pgx.Conn
	var err error
	for {
		if conn, err = pgx.Connect(ctx, connURL(sock, "postgres")); err == nil {
			break
		}
		if ctx.Err() != nil {
			return fmt.Errorf("wait for postgres: %v\n%s", err, log.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	_, err = conn.Exec(ctx, "CREATE DATABASE fixture")
	conn.Close(ctx)
	if err != nil {
		return err
	}
	p.URL = connURL(sock, "fixture")
	if conn, err = pgx.Connect(ctx, p.URL); err != nil {
		return err
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, load); err != nil {
		return fmt.Errorf("load fixture: %w", err)
	}
	var num int
	if err := conn.QueryRow(ctx, "SELECT current_setting('server_version_num')::int").Scan(&num); err != nil {
		return err
	}
	p.Major = num / 10000
	admin, err := pgx.Connect(ctx, connURL(sock, "postgres"))
	if err != nil {
		return err
	}
	defer admin.Close(ctx)
	for _, v := range extraVersions {
		sql, ok := extra[v]
		if !ok || p.Major < v {
			continue
		}
		db := fmt.Sprintf("fixture%d", v)
		if _, err := admin.Exec(ctx, "CREATE DATABASE "+db); err != nil {
			return err
		}
		url := connURL(sock, db)
		c, err := pgx.Connect(ctx, url)
		if err != nil {
			return err
		}
		_, err = c.Exec(ctx, sql)
		c.Close(ctx)
		if err != nil {
			return fmt.Errorf("load PostgreSQL %d fixture: %w", v, err)
		}
		if p.extra == nil {
			p.extra = map[int]string{}
		}
		p.extra[v] = url
	}
	return nil
}

// Extra returns the URL of the database that holds the features of
// PostgreSQL min, or "" if the server is older. The SQL is in
// testdata/<name without .sql>_pg<min>.sql. Only 15 and 18 exist.
func (p *Postgres) Extra(min int) string { return p.extra[min] }

func connURL(sock, db string) string {
	u := url.URL{Scheme: "postgres", User: url.User("postgres"), Path: "/" + db}
	u.RawQuery = url.Values{"host": {sock}}.Encode()
	return u.String()
}

// Stop shuts the server down and removes its files.
func (p *Postgres) Stop() {
	if p.cmd != nil && p.cmd.Process != nil {
		p.cmd.Process.Signal(syscall.SIGINT) // fast shutdown
		p.cmd.Wait()
	}
	os.RemoveAll(p.dir)
}
