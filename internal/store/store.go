package store

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store wraps the SQLite connection.
type Store struct {
	DB   *sql.DB
	path string
	tx   *sql.Tx // set only on the Store that InTx hands out
}

type querier interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

func (s *Store) q() querier {
	if s.tx != nil {
		return s.tx
	}
	return s.DB
}

// InTx runs fn against a Store bound to one database transaction, committed
// only when fn returns nil. Inside another InTx it joins the outer transaction,
// so store methods that need atomicity can be combined.
func (s *Store) InTx(fn func(*Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()
	if err := fn(&Store{DB: s.DB, path: s.path, tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing: %w", err)
	}
	return nil
}

// DefaultPath returns the on-disk DB location, honoring XDG_DATA_HOME.
func DefaultPath() (string, error) {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("locating home dir: %w", err)
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(dir, "fin", "fin.db"), nil
}

// Open opens (creating if needed) the default database and runs migrations.
func Open() (*Store, error) {
	path, err := DefaultPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(path)
}

// OpenAt opens the database at path, creating parent dirs and migrating.
func OpenAt(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("creating data dir: %w", err)
		}
	}
	// WAL lets an external reader (e.g. a DB browser) and fin work concurrently
	// without "database is locked"; busy_timeout makes writers wait briefly
	// instead of failing immediately. journal_mode=WAL persists in the file.
	// _txlock=immediate takes the write lock when a transaction begins: one that
	// starts by reading would otherwise fail, not wait, if another process wrote
	// in between.
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("opening db: %w", err)
	}
	s := &Store{DB: db, path: path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.DB.Close() }

// CopyTo writes a consistent copy of the database to a new file.
func (s *Store) CopyTo(path string) error {
	if _, err := s.DB.Exec("VACUUM INTO ?", path); err != nil {
		return fmt.Errorf("copying the database to %s: %w", path, err)
	}
	return nil
}

// Path is the database file.
func (s *Store) Path() string { return s.path }

// backup copies the database next to itself before a migration touches it.
func (s *Store) backup(version int) error {
	return s.CopyTo(fmt.Sprintf("%s.v%d-%s.bak", s.path, version, time.Now().Format("20060102-150405")))
}

// migrate applies any embedded migrations whose ordinal exceeds user_version.
func (s *Store) migrate() error {
	var version int
	if err := s.DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("reading schema version: %w", err)
	}

	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("reading migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	if version > 0 && version < len(names) {
		if err := s.backup(version); err != nil {
			return err
		}
	}

	for i, name := range names {
		ord := i + 1
		if ord <= version {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("reading migration %s: %w", name, err)
		}
		tx, err := s.DB.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", name, err)
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("applying migration %s: %w", name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", ord)); err != nil {
			tx.Rollback()
			return fmt.Errorf("bumping version for %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", name, err)
		}
	}
	return nil
}
