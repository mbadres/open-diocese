package storage

import (
	"context"
	"os"
	"testing"

	"github.com/mbadres/open-diocese/server/ent"
	"github.com/mbadres/open-diocese/server/internal/database"
)

// newClient returns a client on the migrated test database with all tables emptied:
// the DATABASE_* settings (as in .env) with the database name from TEST_DATABASE_NAME.
// Without TEST_DATABASE_NAME the test is skipped.
func newClient(t *testing.T) *ent.Client {
	t.Helper()
	name := os.Getenv("TEST_DATABASE_NAME")
	if name == "" {
		t.Skip("TEST_DATABASE_NAME not set; start the containers (see CLAUDE.md) to run database tests")
	}
	cfg, err := database.ConfigFromEnv(func(k string) string {
		if k == "DATABASE_NAME" {
			return name
		}
		return os.Getenv(k)
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := database.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	c := database.NewClient(db, cfg.Driver)
	t.Cleanup(func() { c.Close() })
	if _, err := c.Person.Delete().Exec(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.User.Delete().Exec(ctx); err != nil {
		t.Fatal(err)
	}
	return c
}
