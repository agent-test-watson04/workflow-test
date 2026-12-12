package seatly

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql templates/*.html static/*.css
var assets embed.FS

const sessionDuration = 7 * 24 * time.Hour

type App struct {
	DB  *sql.DB
	Now func() time.Time
}

// Open opens a local SQLite database. Migrations and the development organizer seed
// run only when the database is new; an existing database is never migrated implicitly.
func Open(path string) (*App, error) {
	if path == "" {
		return nil, errors.New("database path is required")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return nil, err
		}
	}
	dsn := path
	if path == ":memory:" {
		dsn = "file:seatly-memory-" + randomToken() + "?mode=memory&cache=shared"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=10000; PRAGMA foreign_keys=ON; PRAGMA journal_mode=WAL;"); err != nil {
		db.Close()
		return nil, err
	}
	var existing int
	if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&existing); err != nil {
		db.Close()
		return nil, err
	}
	// Never apply an unreviewed migration or seed to a database that already exists.
	if existing == 0 {
		var tables int
		if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&tables); err != nil {
			db.Close()
			return nil, err
		}
		if tables != 0 {
			db.Close()
			return nil, errors.New("database has tables but no migration history; refusing to modify")
		}
		tx, e := db.Begin()
		if e != nil {
			db.Close()
			return nil, e
		}
		defer tx.Rollback()
		if _, e = tx.Exec("CREATE TABLE schema_migrations (version TEXT PRIMARY KEY)"); e != nil {
			db.Close()
			return nil, e
		}
		names, e := fs.Glob(assets, "migrations/*.sql")
		if e != nil {
			db.Close()
			return nil, e
		}
		sort.Strings(names)
		for _, name := range names {
			sqlText, readErr := assets.ReadFile(name)
			if readErr != nil {
				db.Close()
				return nil, readErr
			}
			if _, e = tx.Exec(string(sqlText)); e != nil {
				db.Close()
				return nil, fmt.Errorf("%s: %w", name, e)
			}
			if _, e = tx.Exec("INSERT INTO schema_migrations(version) VALUES (?)", filepath.Base(name)); e != nil {
				db.Close()
				return nil, e
			}
		}
		hash, e := bcrypt.GenerateFromPassword([]byte("Organizer@123"), bcrypt.DefaultCost)
		if e != nil {
			db.Close()
			return nil, e
		}
		if _, e = tx.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,?,'ORGANIZER')", "organizer@seatly.test", string(hash)); e != nil {
			db.Close()
			return nil, e
		}
		if e = tx.Commit(); e != nil {
			db.Close()
			return nil, e
		}
	} else {
		names, e := fs.Glob(assets, "migrations/*.sql")
		if e != nil {
			db.Close()
			return nil, e
		}
		for _, name := range names {
			var count int
			if e = db.QueryRow("SELECT count(*) FROM schema_migrations WHERE version=?", filepath.Base(name)).Scan(&count); e != nil {
				db.Close()
				return nil, e
			}
			if count != 1 {
				db.Close()
				return nil, fmt.Errorf("pending migration %s: apply explicitly before starting", name)
			}
		}
	}
	return &App{DB: db, Now: time.Now}, nil
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func normalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
