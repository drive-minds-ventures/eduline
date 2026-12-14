package db

import (
	"context"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

func testURL(t *testing.T) string {
	t.Helper()
	u := os.Getenv("TEST_DATABASE_URL")
	if u == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	return u
}

func TestOpenPoolSize(t *testing.T) {
	base := testURL(t)
	ctx := context.Background()
	pool, err := Open(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	if got := pool.Config().MaxConns; got < minPoolConns {
		t.Fatalf("default pool: MaxConns %d, want at least %d", got, minPoolConns)
	}
	pool.Close()

	u, _ := url.Parse(base)
	q := u.Query()
	q.Set("pool_max_conns", "7")
	u.RawQuery = q.Encode()
	pool, err = Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if got := pool.Config().MaxConns; got != 7 {
		t.Fatalf("pool_max_conns=7 in the URL: MaxConns %d", got)
	}
}

// Several processes migrating one empty database at once (as parallel test packages do) all succeed. Each
// migration runs in its own child process, as separate test packages and servers do.
func TestMigrateConcurrently(t *testing.T) {
	base := testURL(t)
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	name := fmt.Sprintf("eduline_migrate_%d", rand.Int63())
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Skipf("can't create a scratch database: %v", err)
	}
	defer admin.Exec(ctx, "drop database "+name+" with (force)") //nolint:errcheck

	u, _ := url.Parse(base)
	u.Path = "/" + name
	var wg sync.WaitGroup
	out := make([][]byte, 6)
	errs := make([]error, 6)
	for i := range out {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(os.Args[0], "-test.run=^TestMigrateChild$")
			cmd.Env = append(os.Environ(), "MIGRATE_CHILD_URL="+u.String())
			out[i], errs[i] = cmd.CombinedOutput()
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("migration %d: %v\n%s", i, err, out[i])
		}
	}
}

// TestMigrateChild is the child process of TestMigrateConcurrently.
func TestMigrateChild(t *testing.T) {
	u := os.Getenv("MIGRATE_CHILD_URL")
	if u == "" {
		t.Skip("runs as a child of TestMigrateConcurrently")
	}
	if err := Migrate(u, "up"); err != nil {
		t.Fatal(err)
	}
}
