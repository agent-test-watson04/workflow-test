package migrations

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed *.sql
var files embed.FS

func Apply(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY)`); err != nil {
		return err
	}
	entries, err := fs.Glob(files, "*.sql")
	if err != nil {
		return err
	}
	for _, name := range entries {
		var exists int
		err = db.QueryRow(`SELECT count(*) FROM schema_migrations WHERE name=?`, name).Scan(&exists)
		if err != nil {
			return err
		}
		if exists != 0 {
			continue
		}
		contents, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err = tx.Exec(string(contents)); err == nil {
			_, err = tx.Exec(`INSERT INTO schema_migrations(name) VALUES (?)`, name)
		}
		if err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	var applied int
	if err := db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&applied); err != nil {
		return err
	}
	if applied != len(entries) {
		return fmt.Errorf("database migrations differ from available files: %s", strings.Join(entries, ", "))
	}
	return nil
}
