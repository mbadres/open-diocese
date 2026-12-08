// Command migrations generates a versioned migration file from the Ent schema, in
// golang-migrate format, for the database selected by DATABASE_DRIVER. Only one
// local database container runs at a time (both use DATABASE_PORT), so run it once
// per database with the same name, from server/, after `go generate ./...`:
//
//	podman compose up -d --wait postgres          # DATABASE_DRIVER="postgres"
//	go run ./cmd/migrations add_person_email
//	podman compose stop postgres
//	podman compose up -d --wait mysql             # DATABASE_DRIVER="mysql"
//	DATABASE_DRIVER=mysql go run ./cmd/migrations add_person_email
//
// The migrations package tests fail while a migration exists for only one database.
//
// Atlas computes the migration by replaying the existing files on the empty dev
// database atlas_dev of the same server (DATABASE_HOST, DATABASE_PORT,
// DATABASE_USER, DATABASE_PASSWORD) and comparing the result with the schema. The
// dev database must stay empty; it is never the app or test database.
package main

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ariga.io/atlas/sql/sqltool"
	"entgo.io/ent/dialect/sql/schema"
	_ "github.com/go-sql-driver/mysql" // registers "mysql" for Atlas
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/mbadres/open-diocese/server/ent/migrate"
	"github.com/mbadres/open-diocese/server/internal/database"
)

// Atlas opens Postgres connections with the driver name "postgres".
func init() { sql.Register("postgres", stdlib.GetDefaultDriver()) }

var validName = regexp.MustCompile(`^[a-z0-9_]+$`)

// devURL returns the Atlas URL of the atlas_dev database on the configured server.
func devURL(c database.Config) string {
	u := url.URL{
		Scheme: string(c.Driver),
		User:   url.UserPassword(c.User, c.Password),
		Host:   net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Path:   "/atlas_dev",
	}
	if c.Driver == database.Postgres {
		u.RawQuery = "search_path=public&sslmode=disable"
	}
	return u.String()
}

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 || !validName.MatchString(os.Args[1]) {
		log.Fatal("usage: go run ./cmd/migrations <name>   (name: lowercase letters, digits, _)")
	}
	name := os.Args[1]
	if _, err := os.Stat("ent/schema"); err != nil {
		log.Fatal("run this from the server/ directory")
	}
	if err := loadDotEnv(".env"); err != nil {
		log.Fatal(err)
	}

	cfg, err := database.ConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	dir := "migrations/" + string(cfg.Driver)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := generate(ctx, cfg, dir, name); err != nil {
		log.Fatalf("%s: %v", cfg.Driver, err)
	}
	log.Printf("%s: done (%s). Generate %q for the other database too (see the package comment).", cfg.Driver, dir, name)
}

func generate(ctx context.Context, cfg database.Config, path, name string) error {
	dir, err := sqltool.NewGolangMigrateDir(path)
	if err != nil {
		return err
	}
	err = migrate.NamedDiff(ctx, devURL(cfg), name,
		schema.WithDir(dir),
		schema.WithMigrationMode(schema.ModeReplay),
		schema.WithDialect(string(cfg.Driver)),
		schema.WithFormatter(sqltool.GolangMigrateFormatter),
	)
	if err != nil {
		// Never print the URL: it contains the password.
		return fmt.Errorf("diff against dev database atlas_dev on %s:%d failed (is the %s container running?): %w",
			cfg.Host, cfg.Port, cfg.Driver, err)
	}
	return nil
}

// loadDotEnv sets KEY="value" lines from path for keys not already set in the
// environment (shell wins, as in dev.sh). A missing file is not an error.
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	line := regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	s := bufio.NewScanner(f)
	for s.Scan() {
		m := line.FindStringSubmatch(s.Text())
		if m == nil {
			continue
		}
		key, value := m[1], strings.TrimSpace(m[2])
		if len(value) >= 2 && (value[0] == '"' && value[len(value)-1] == '"' || value[0] == '\'' && value[len(value)-1] == '\'') {
			value = value[1 : len(value)-1]
		}
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, value)
		}
	}
	return s.Err()
}
