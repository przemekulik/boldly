// Package testdb gives tests a real Postgres (in Docker, via Testcontainers),
// with our migrations and the demo seed. Only tests import it, so it never
// becomes part of the engine program.
//
// Use: call Start once in TestMain, then New in each test.
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // only for its side effect: registers the "pgx" driver that goose uses
	"github.com/pressly/goose/v3"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres" // alias: this is Testcontainers, not a Postgres driver
)

// Template databases, prepared once by Start. Each test gets its own copy (see New),
// so tests can't affect each other.
const (
	Seeded = "boldly"       // migrations + baseline seed
	Empty  = "boldly_empty" // migrations only
)

// Today is the date the demo seed counts from in tests. It is fixed, so every test run
// gets exactly the same data, even when tests run across midnight.
var Today = time.Date(2030, time.January, 1, 0, 0, 0, 0, time.UTC)

// baseURL points at the test container; nil when tests run with -short.
var baseURL *url.URL

// container is the test container, so WithPack can run psql in it; nil when tests run with -short.
var container *tcpostgres.PostgresContainer

// dbCounter numbers the test databases (test_1, test_2, …). atomic: safe when tests run at the same time.
var dbCounter atomic.Int64

// engineDir is the engine/ folder, found from this file's own location,
// so the migrations and seed are found whichever folder the tests run from.
// The function runs once, when the package loads; its result is the value.
var engineDir = func() string {
	_, thisFile, _, _ := runtime.Caller(0) // the path of this source file
	return filepath.Join(filepath.Dir(thisFile), "..", "..")
}()

// seedFile is the scenario pack the Seeded template is loaded with.
var seedFile = filepath.Join(engineDir, "seeds", "baseline.sql")

// engineUserFile creates the engine's own database user, the same file task db:migrate runs.
var engineUserFile = filepath.Join(engineDir, "..", "deploy", "compose", "engine-user.sql")

// The engine's own user in the test container. Tests connect as this user, like the real engine, so a table the
// migrations forgot to grant fails here with "permission denied".
const (
	engineUser     = "boldly_engine"
	enginePassword = "boldly_engine"
)

// Start runs Postgres in Docker and prepares the template databases.
// Call it once from TestMain, after flag.Parse(); call the returned function at the end.
// With -short it does nothing, and New makes each test skip itself.
func Start() (stop func()) {
	if testing.Short() {
		return func() {}
	}

	ctx := context.Background()
	image := os.Getenv("BOLDLY_POSTGRES_IMAGE")
	if image == "" {
		log.Fatal("BOLDLY_POSTGRES_IMAGE is not set (it comes from mise.toml; run tests through mise or task)")
	}
	ctr, err := tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase(Seeded),
		tcpostgres.WithUsername("boldly"),
		tcpostgres.WithPassword("boldly"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("start postgres (is Docker running?): %v", err)
	}
	container = ctr
	baseURL, err = url.Parse(ctr.MustConnectionString(ctx, "sslmode=disable"))
	if err != nil {
		log.Fatalf("test container address: %v", err)
	}

	// 0. The engine's own user, before the migrations that grant it rights, exactly like task db:migrate.
	if err := ctr.CopyFileToContainer(ctx, engineUserFile, "/tmp/engine-user.sql", 0o644); err != nil {
		log.Fatalf("copy engine user file: %v", err)
	}
	if code, _, err := ctr.Exec(ctx, []string{"psql", "-q", "-U", "boldly", "-d", Seeded, "-v", "ON_ERROR_STOP=1", "-v", "password=" + enginePassword, "-f", "/tmp/engine-user.sql"}); err != nil || code != 0 {
		log.Fatalf("engine user: exit %d, %v", code, err)
	}

	// 1. Seeded template: migrations, then the seed through psql, exactly like task demo:reset
	//    (the seed uses psql commands such as \t, which only psql understands).
	if err := migrate(ctx, dbURL(Seeded)); err != nil {
		log.Fatalf("migrate: %v", err)
	}
	if err := ctr.CopyFileToContainer(ctx, seedFile, "/tmp/baseline.sql", 0o644); err != nil {
		log.Fatalf("copy seed: %v", err)
	}
	setToday := fmt.Sprintf("SET boldly.today = '%s'", Today.Format(time.DateOnly))
	if code, _, err := ctr.Exec(ctx, []string{"psql", "-q", "-U", "boldly", "-d", Seeded, "-v", "ON_ERROR_STOP=1", "-c", setToday, "-f", "/tmp/baseline.sql"}); err != nil || code != 0 {
		log.Fatalf("seed: exit %d, %v", code, err)
	}

	// 2. Empty template: migrations only.
	if err := adminExec(ctx, "CREATE DATABASE "+Empty); err != nil {
		log.Fatalf("create empty template: %v", err)
	}
	if err := migrate(ctx, dbURL(Empty)); err != nil {
		log.Fatalf("migrate empty: %v", err)
	}

	return func() {
		if err := ctr.Terminate(ctx); err != nil {
			log.Printf("stop postgres: %v", err) // the tests already ran, so report it but don't fail them
		}
	}
}

// URL gives one test its own fresh database, copied from a template, and returns its address for the engine's own
// user. Postgres copies a template database in milliseconds; the copy is deleted when the test ends.
func URL(t *testing.T, template string) string {
	t.Helper() // failures are reported at the caller's line, not here
	if testing.Short() {
		t.Skip("integration test: needs Docker (skipped with -short)")
	}
	readInputs(t)
	name := fmt.Sprintf("test_%d", dbCounter.Add(1))
	if err := adminExec(t.Context(), fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s", name, template)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // runs after the test, pass or fail
		// t.Context() is already cancelled when clean-ups run, so use a copy that can't be cancelled.
		ctx := context.WithoutCancel(t.Context())
		// This fails if a connection to the database is still open,
		// so it also catches code that forgot to close its connections.
		if err := adminExec(ctx, "DROP DATABASE "+name); err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
	})
	return engineURL(name)
}

// New is like URL, but returns a connection pool to the fresh database, as the engine's own user.
func New(t *testing.T, template string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), URL(t, template))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // cleanups run last-registered-first, so this closes before the database is deleted
	return pool
}

// WithPack is like New, for a database with the baseline and then the scenario pack loaded, exactly like
// task demo:reset PACK=pack: both files through psql, in one session (ADR 0014 rule 5). It takes longer than a copy of
// a template, so use it only for tests of the pack.
func WithPack(t *testing.T, pack string) *pgxpool.Pool {
	t.Helper()
	pool := New(t, Empty)
	args := []string{
		"psql", "-q", "-U", "boldly", "-d", pool.Config().ConnConfig.Database, "-v", "ON_ERROR_STOP=1",
		"-c", fmt.Sprintf("SET boldly.today = '%s'", Today.Format(time.DateOnly)),
	}
	for _, file := range []string{"baseline.sql", pack + ".sql"} {
		content, err := os.ReadFile(filepath.Join(engineDir, "seeds", file))
		if err != nil {
			t.Fatal(err)
		}
		target := "/tmp/" + file
		if err := container.CopyToContainer(t.Context(), content, target, 0o644); err != nil {
			t.Fatalf("copy %s: %v", file, err)
		}
		args = append(args, "-f", target)
	}
	code, output, err := container.Exec(t.Context(), args)
	if err != nil {
		t.Fatalf("load %s: %v", pack, err)
	}
	if code != 0 {
		text, _ := io.ReadAll(output) // psql's own message says which line failed
		t.Fatalf("load %s: exit %d: %s", pack, code, text)
	}
	return pool
}

// Owner returns a second pool to the same database as engine (a pool from New), but as the owner, boldly, who may
// do anything. For tests that check what the engine's user can't see, e.g. the audit records it wrote.
func Owner(t *testing.T, engine *pgxpool.Pool) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), dbURL(engine.Config().ConnConfig.Database))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered after New's clean-ups, so it runs before the database is deleted
	return pool
}

// --- Helpers ---

// inputsRead makes readInputs do its work only once per test run. sync.Once: the first call runs the function,
// later calls (also from tests running at the same time) wait until it is done and then do nothing.
var inputsRead sync.Once

// readInputs reads the migrations and the seed again, while the tests run.
//
// Why: go test reuses an earlier result ("(cached)") when the test's inputs are unchanged, and it learns which
// files are inputs by watching what the test reads. But it starts watching only when the tests start, after
// TestMain, and Start reads these files in TestMain. Without this, a changed migration or seed would not run the
// tests again: they would pass from an old result.
func readInputs(t *testing.T) {
	inputsRead.Do(func() {
		dir := filepath.Join(engineDir, "migrations")
		entries, err := os.ReadDir(dir) // reading the folder also catches a new or deleted migration
		if err != nil {
			t.Fatal(err)
		}
		files := []string{seedFile, engineUserFile}
		for _, e := range entries {
			files = append(files, filepath.Join(dir, e.Name()))
		}
		for _, f := range files {
			if _, err := os.ReadFile(f); err != nil {
				t.Fatal(err)
			}
		}
	})
}

// dbURL is the address of database name in the test container, as the owner, boldly.
func dbURL(name string) string {
	u := *baseURL // a copy, so the shared baseURL is never changed
	u.Path = "/" + name
	return u.String()
}

// engineURL is the address of database name in the test container, as the engine's own user.
func engineURL(name string) string {
	u, _ := url.Parse(dbURL(name)) // a valid URL: dbURL built it
	u.User = url.UserPassword(engineUser, enginePassword)
	return u.String()
}

// adminExec runs a statement from the "postgres" maintenance database,
// because you can't create or drop a database while connected to it.
func adminExec(ctx context.Context, stmt string) error {
	conn, err := pgx.Connect(ctx, dbURL("postgres"))
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	_, err = conn.Exec(ctx, stmt)
	return err
}

// migrate applies the migrations (engine/migrations) to the database at url, the same way task db:migrate does.
func migrate(ctx context.Context, url string) error {
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(filepath.Join(engineDir, "migrations")))
	if err != nil {
		return err
	}
	_, err = p.Up(ctx)
	return err
}
