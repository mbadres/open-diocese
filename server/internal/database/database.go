// Package database opens the server's SQL database and applies its migrations.
// The same code serves Postgres and MySQL; only the configuration differs.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"strconv"
	"time"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratedb "github.com/golang-migrate/migrate/v4/database"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	migratepgx "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver

	"github.com/mbadres/open-diocese/server/ent"
	"github.com/mbadres/open-diocese/server/migrations"
)

// Driver selects the database system. Its values equal Ent's dialect names.
type Driver string

const (
	Postgres Driver = "postgres"
	MySQL    Driver = "mysql"
)

// pingTimeout bounds how long Open waits for the database, so a server whose
// database is down fails at startup instead of hanging.
const pingTimeout = 5 * time.Second

// ParseDriver accepts exactly "postgres" or "mysql".
func ParseDriver(s string) (Driver, error) {
	switch d := Driver(s); d {
	case Postgres, MySQL:
		return d, nil
	}
	return "", fmt.Errorf("unknown database driver %q (want %q or %q)", s, Postgres, MySQL)
}

// Config describes how to reach the database.
type Config struct {
	Driver   Driver
	Host     string
	Port     int
	User     string
	Password string
	Name     string
}

// defaultPorts are used when DATABASE_PORT is empty.
var defaultPorts = map[Driver]int{Postgres: 5432, MySQL: 3306}

// ConfigFromEnv reads DATABASE_DRIVER (required, strict), DATABASE_HOST (default localhost),
// DATABASE_PORT (default: the driver's standard port), DATABASE_USER and DATABASE_NAME (required)
// and DATABASE_PASSWORD. Errors name the variable but never echo the password.
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	d, err := ParseDriver(getenv("DATABASE_DRIVER"))
	if err != nil {
		return Config{}, fmt.Errorf("DATABASE_DRIVER: %w", err)
	}
	c := Config{
		Driver:   d,
		Host:     getenv("DATABASE_HOST"),
		Port:     defaultPorts[d],
		User:     getenv("DATABASE_USER"),
		Password: getenv("DATABASE_PASSWORD"),
		Name:     getenv("DATABASE_NAME"),
	}
	if c.Host == "" {
		c.Host = "localhost"
	}
	if s := getenv("DATABASE_PORT"); s != "" {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 || p > 65535 {
			return Config{}, fmt.Errorf("DATABASE_PORT: %q is not a port number (1-65535)", s)
		}
		c.Port = p
	}
	if c.User == "" {
		return Config{}, errors.New("DATABASE_USER is not set")
	}
	if c.Name == "" {
		return Config{}, errors.New("DATABASE_NAME is not set")
	}
	return c, nil
}

// String describes the database for logs, without the password.
func (c Config) String() string {
	return fmt.Sprintf("%s database %q on %s as %q", c.Driver, c.Name, c.addr(), c.User)
}

func (c Config) addr() string {
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// postgresURL builds the pgx connection URL; url.URL escapes every part.
func postgresURL(c Config) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   c.addr(),
		Path:   "/" + c.Name,
	}
	return u.String()
}

// Open connects to the database and checks that it is reachable.
// Errors never contain the password.
func Open(ctx context.Context, c Config) (*sql.DB, error) {
	db, err := open(c, false)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to %s: %w", c, err)
	}
	return db, nil
}

// Migrate applies all pending migrations of the configured dialect. It uses its own
// connection: MySQL needs multi-statement mode for the migration files, which
// the application connection must not have.
func Migrate(ctx context.Context, c Config) error {
	d := c.Driver
	db, err := open(c, true)
	if err != nil {
		return err
	}
	defer db.Close()

	pctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := db.PingContext(pctx); err != nil {
		return fmt.Errorf("connect to %s: %w", c, err)
	}

	var (
		files  fs.FS
		target migratedb.Driver
	)
	switch d {
	case Postgres:
		files = migrations.Postgres
		target, err = migratepgx.WithInstance(db, &migratepgx.Config{})
	case MySQL:
		files = migrations.MySQL
		target, err = migratemysql.WithInstance(db, &migratemysql.Config{})
	}
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}
	defer target.Close()
	src, err := iofs.New(files, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	m, err := migrate.NewWithInstance("iofs", src, string(d), target)
	if err != nil {
		return fmt.Errorf("prepare migrations: %w", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

// NewClient returns an Ent client on db.
func NewClient(db *sql.DB, d Driver) *ent.Client {
	return ent.NewClient(ent.Driver(entsql.OpenDB(string(d), db)))
}

// open creates the *sql.DB without connecting. For MySQL it always enables
// parseTime (Ent scans DATETIME into time.Time) and, for migrations, multiStatements.
func open(c Config, multiStatements bool) (*sql.DB, error) {
	switch c.Driver {
	case Postgres:
		return sql.Open("pgx", postgresURL(c))
	case MySQL:
		mc := mysql.NewConfig()
		mc.User = c.User
		mc.Passwd = c.Password
		mc.Net = "tcp"
		mc.Addr = c.addr()
		mc.DBName = c.Name
		mc.ParseTime = true
		mc.MultiStatements = multiStatements
		conn, err := mysql.NewConnector(mc)
		if err != nil {
			return nil, fmt.Errorf("mysql settings: %w", err)
		}
		return sql.OpenDB(conn), nil
	}
	return nil, fmt.Errorf("unknown database driver %q", c.Driver)
}
