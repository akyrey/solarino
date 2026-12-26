package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const backupsKept = 30

var backupName = regexp.MustCompile(`^solarino-\d{4}-\d{2}-\d{2}\.db$`)

// Backup writes the day's copy of the database into dir, unless it exists, and removes the oldest
// copies beyond the last 30. It reports whether it created a copy.
func (s *Store) Backup(ctx context.Context, dir string, day time.Time) (bool, error) {
	if err := os.MkdirAll(dir, directoryAccess); err != nil {
		return false, fmt.Errorf("create backup folder: %w", err)
	}
	target := filepath.Join(dir, "solarino-"+dateOf(day)+".db")
	if _, err := os.Stat(target); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("check backup: %w", err)
	}

	// Written under another name first, so an interrupted copy never looks like a finished one.
	partial := target + ".partial"
	if err := os.Remove(partial); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("remove unfinished backup: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, "VACUUM INTO ?", partial); err != nil {
		return false, fmt.Errorf("write backup: %w", err)
	}
	if err := os.Rename(partial, target); err != nil {
		return false, fmt.Errorf("finish backup: %w", err)
	}
	if err := removeOldBackups(dir); err != nil {
		return true, fmt.Errorf("remove old backups: %w", err)
	}
	return true, nil
}

func removeOldBackups(dir string) error {
	entries, err := os.ReadDir(dir) // Sorted by name, which for backups means by date.
	if err != nil {
		return err
	}
	var backups []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && backupName.MatchString(entry.Name()) {
			backups = append(backups, entry.Name())
		}
	}
	for _, name := range backups[:max(0, len(backups)-backupsKept)] {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
