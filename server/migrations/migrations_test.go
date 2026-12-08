package migrations

import (
	"io/fs"
	"regexp"
	"slices"
	"testing"
)

// file matches golang-migrate file names: <version>_<name>.<up|down>.sql.
var file = regexp.MustCompile(`^\d+_(.+)\.(up|down)\.sql$`)

// names returns the migration names (without version) of fsys in order.
func names(t *testing.T, fsys fs.FS) []string {
	t.Helper()
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if m := file.FindStringSubmatch(e.Name()); m != nil {
			out = append(out, m[1]+"."+m[2])
		}
	}
	return out
}

// Migrations are generated per dialect, one database at a time. Both directories
// must contain the same migrations in the same order, so a migration generated
// for only one database is caught here.
func TestDialectsHaveSameMigrations(t *testing.T) {
	pg, my := names(t, Postgres), names(t, MySQL)
	if len(pg) == 0 {
		t.Fatal("no migrations found")
	}
	if !slices.Equal(pg, my) {
		t.Errorf("migrations differ between dialects (generate the missing ones with cmd/migrations):\npostgres: %v\nmysql:    %v", pg, my)
	}
}
