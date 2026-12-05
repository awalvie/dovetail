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
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
)

// Postgres is a throwaway PostgreSQL server. It listens on a unix socket
// only.
type Postgres struct {
	// URL connects to the database that holds the loaded fixture.
	URL string

	dir string
	cmd *exec.Cmd
}

// HavePostgres reports whether the PostgreSQL tools are on PATH.
func HavePostgres() bool {
	for _, tool := range []string{"initdb", "postgres"} {
		if _, err := exec.LookPath(tool); err != nil {
			return false
		}
	}
	return true
}

// StartPostgres starts a server in a temp dir and loads testdata/<name>
// into the database "fixture". Call Stop when done.
func StartPostgres(name string) (*Postgres, error) {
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
	p := &Postgres{dir: dir}
	if err := p.start(string(src)); err != nil {
		p.Stop()
		return nil, err
	}
	return p, nil
}

func (p *Postgres) start(load string) error {
	data := filepath.Join(p.dir, "data")
	sock := filepath.Join(p.dir, "sock")
	if err := os.Mkdir(sock, 0o700); err != nil {
		return err
	}
	if out, err := exec.Command("initdb", "-D", data, "-U", "postgres", "-A", "trust", "--no-sync").CombinedOutput(); err != nil {
		return fmt.Errorf("initdb: %v\n%s", err, out)
	}
	var log bytes.Buffer
	p.cmd = exec.Command("postgres", "-D", data, "-k", sock, "-c", "listen_addresses=", "-c", "fsync=off")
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
	return nil
}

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
