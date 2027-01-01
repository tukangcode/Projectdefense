package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegionMigrationRename(t *testing.T) {
	for _, first := range []string{"013_regions_legacy.sql", "013_regions.sql"} {
		t.Run(first, func(t *testing.T) {
			dir := t.TempDir()
			db, err := Open(filepath.Join(dir, "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			write := func(name string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte("CREATE TABLE region_test (id INTEGER);"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(first)
			if err := Migrate(db, dir); err != nil {
				t.Fatal(err)
			}
			// An in-place upgrade can leave both filenames on disk.
			write("013_regions.sql")
			write("013_regions_legacy.sql")
			if err := Migrate(db, dir); err != nil {
				t.Fatal(err)
			}
		})
	}
}
