package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/SamuelDenani/fin-buddy/internal/dates"
)

const backupsKept = 14

// Backup makes today's copy of the database, once a day, and keeps the last
// two weeks of them. It returns the new file, or "" when today's exists.
func (c *Core) Backup() (string, error) {
	dir := filepath.Join(filepath.Dir(c.store.Path()), "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("creating the backup folder: %w", err)
	}
	dest := filepath.Join(dir, "fin-"+c.now().Format(dates.Layout)+".db")
	if _, err := os.Stat(dest); err == nil {
		return "", nil
	}
	// Under another name until complete, so a copy cut short is never taken
	// for today's.
	partial := dest + ".partial"
	if err := os.Remove(partial); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := c.store.CopyTo(partial); err != nil {
		return "", err
	}
	if err := os.Rename(partial, dest); err != nil {
		return "", fmt.Errorf("naming the backup: %w", err)
	}

	copies, err := filepath.Glob(filepath.Join(dir, "fin-*.db"))
	if err != nil {
		return "", err
	}
	sort.Strings(copies)
	for len(copies) > backupsKept {
		if err := os.Remove(copies[0]); err != nil {
			return "", fmt.Errorf("dropping an old backup: %w", err)
		}
		copies = copies[1:]
	}
	return dest, nil
}
