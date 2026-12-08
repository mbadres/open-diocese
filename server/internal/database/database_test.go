package database

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// testConfig returns the database for integration tests: the DATABASE_* settings (as in
// .env) with the database name from TEST_DATABASE_NAME, or skips. Requiring the separate
// name keeps the tests away from the app database, which they would empty.
func testConfig(t *testing.T) Config {
	t.Helper()
	name := os.Getenv("TEST_DATABASE_NAME")
	if name == "" {
		t.Skip("TEST_DATABASE_NAME not set; start the containers (see CLAUDE.md) to run database tests")
	}
	c, err := ConfigFromEnv(func(k string) string {
		if k == "DATABASE_NAME" {
			return name
		}
		return os.Getenv(k)
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestParseDriver(t *testing.T) {
	for _, in := range []string{"postgres", "mysql"} {
		d, err := ParseDriver(in)
		if err != nil || string(d) != in {
			t.Errorf("ParseDriver(%q) = %q, %v", in, d, err)
		}
	}
	for _, in := range []string{"", "Postgres", "pg", "sqlite", " mysql"} {
		_, err := ParseDriver(in)
		if err == nil {
			t.Errorf("ParseDriver(%q) accepted", in)
			continue
		}
		if !strings.Contains(err.Error(), "postgres") || !strings.Contains(err.Error(), "mysql") {
			t.Errorf("ParseDriver(%q) error %q does not name the allowed values", in, err)
		}
	}
}

func TestConfigFromEnv(t *testing.T) {
	full := map[string]string{
		"DATABASE_DRIVER": "mysql", "DATABASE_HOST": "db.example", "DATABASE_PORT": "3307",
		"DATABASE_USER": "app", "DATABASE_PASSWORD": "pw", "DATABASE_NAME": "registry",
	}
	got, err := ConfigFromEnv(env(full))
	want := Config{Driver: MySQL, Host: "db.example", Port: 3307, User: "app", Password: "pw", Name: "registry"}
	if err != nil || got != want {
		t.Errorf("ConfigFromEnv = %+v, %v; want %+v", got, err, want)
	}

	// Host and port default to localhost and the driver's standard port.
	for d, port := range map[string]int{"postgres": 5432, "mysql": 3306} {
		got, err := ConfigFromEnv(env(map[string]string{"DATABASE_DRIVER": d, "DATABASE_USER": "u", "DATABASE_NAME": "n"}))
		if err != nil || got.Host != "localhost" || got.Port != port || got.Password != "" {
			t.Errorf("%s defaults = %+v, %v; want localhost:%d", d, got, err, port)
		}
	}

	for name, tc := range map[string]struct{ key, value string }{
		"bad driver":   {"DATABASE_DRIVER", "sqlite"},
		"no user":      {"DATABASE_USER", ""},
		"no name":      {"DATABASE_NAME", ""},
		"port text":    {"DATABASE_PORT", "abc"},
		"port zero":    {"DATABASE_PORT", "0"},
		"port too big": {"DATABASE_PORT", "65536"},
	} {
		m := map[string]string{}
		for k, v := range full {
			m[k] = v
		}
		m[tc.key] = tc.value
		_, err := ConfigFromEnv(env(m))
		if err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s: err = %v, want an error naming %s", name, err, tc.key)
		}
	}
}

func TestConfigStringHidesPassword(t *testing.T) {
	c := Config{Driver: Postgres, Host: "localhost", Port: 5432, User: "app", Password: "secretpw", Name: "registry"}
	if s := c.String(); strings.Contains(s, "secretpw") || !strings.Contains(s, "registry") {
		t.Errorf("String() = %q, want it without the password", s)
	}
}

// Passwords may contain URL syntax; the Postgres URL must carry them unchanged.
func TestPostgresURLEscapes(t *testing.T) {
	c := Config{Driver: Postgres, Host: "localhost", Port: 5432, User: "a@b", Password: "p@ss:/w?rd#%", Name: "n/x"}
	pc, err := pgx.ParseConfig(postgresURL(c))
	if err != nil {
		t.Fatal(err)
	}
	if pc.User != c.User || pc.Password != c.Password || pc.Database != c.Name || pc.Port != 5432 {
		t.Errorf("parsed back user=%q password=%q db=%q port=%d", pc.User, pc.Password, pc.Database, pc.Port)
	}
}

// An unreachable database must fail fast and never leak the password.
func TestOpenUnreachable(t *testing.T) {
	for _, d := range []Driver{Postgres, MySQL} {
		c := Config{Driver: d, Host: "127.0.0.1", Port: 1, User: "u", Password: "secretpw", Name: "x"}
		start := time.Now()
		db, err := Open(context.Background(), c)
		if err == nil {
			db.Close()
			t.Errorf("%s: Open succeeded against a closed port", d)
			continue
		}
		if elapsed := time.Since(start); elapsed > 6*time.Second {
			t.Errorf("%s: Open took %s, want at most 6s", d, elapsed)
		}
		if strings.Contains(err.Error(), "secretpw") {
			t.Errorf("%s: error leaks the password: %v", d, err)
		}
	}
}

func TestMigrateTwice(t *testing.T) {
	c := testConfig(t)
	ctx := context.Background()
	for i := range 2 {
		if err := Migrate(ctx, c); err != nil {
			t.Fatalf("Migrate #%d: %v", i+1, err)
		}
	}
	db, err := Open(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM persons").Scan(&n); err != nil {
		t.Fatalf("table persons missing after Migrate: %v", err)
	}
}

// MySQL returns DATETIME as []byte unless parseTime is set; Ent's time fields need it.
func TestOpenScansTime(t *testing.T) {
	db, err := Open(context.Background(), testConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var got time.Time
	if err := db.QueryRow("SELECT CURRENT_TIMESTAMP").Scan(&got); err != nil {
		t.Fatalf("scan timestamp into time.Time: %v", err)
	}
}
