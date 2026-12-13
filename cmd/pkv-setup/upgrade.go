//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// backupDir holds the previous version while an upgrade runs.
const backupDir = ".previous-version"

// replace installs a new set of files over the ones in old. The files of the
// earlier version are first moved aside; if any new file cannot be written,
// everything written so far is removed and the earlier version is put back,
// so a failed upgrade leaves the program as it was. It returns the new list.
func replace(dir string, old []string, fill func(put func(name string, write func(to string) error) error) error) ([]string, error) {
	backup := filepath.Join(dir, backupDir)
	if err := os.RemoveAll(backup); err != nil {
		return nil, fmt.Errorf("%s could not be cleared: %w", backup, err)
	}
	var moved, written []string
	restore := func() {
		for _, name := range written {
			_ = patiently(func() error { return os.Remove(filepath.Join(dir, name)) })
		}
		for _, name := range moved {
			_ = patiently(func() error { return os.Rename(filepath.Join(backup, name), filepath.Join(dir, name)) })
		}
		_ = os.RemoveAll(backup)
	}
	for _, name := range old {
		if !filepath.IsLocal(name) {
			continue
		}
		from, to := filepath.Join(dir, name), filepath.Join(backup, name)
		if _, err := os.Lstat(from); err != nil {
			continue
		}
		err := os.MkdirAll(filepath.Dir(to), 0o755)
		if err == nil {
			err = patiently(func() error { return os.Rename(from, to) })
		}
		if err != nil {
			restore()
			return nil, fmt.Errorf("%s is in use and could not be replaced: %w. Close PKV AI Studio and try again.", name, err)
		}
		moved = append(moved, name)
	}
	err := fill(func(name string, write func(string) error) error {
		if slices.Contains(written, name) {
			return fmt.Errorf("The installer lists %s twice", name)
		}
		written = append(written, name) // also a partly written file is removed on failure
		if err := write(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("%s could not be written: %w", name, err)
		}
		return nil
	})
	if err != nil {
		restore()
		return nil, fmt.Errorf("%w\n\nThe earlier version was kept unchanged.", err)
	}
	// Files of the earlier version that the new one no longer has go with the backup.
	if err := os.RemoveAll(backup); err != nil {
		return written, nil // harmless: the next upgrade clears it
	}
	return written, nil
}

// dataNames are what PKV AI Studio stores per user besides projects. Projects,
// and anything this list does not name, are never deleted.
var dataNames = []string{"Cache", "Proxies", "Temp", "WebView", "api-token", "assistant.json", "assistant-history.jsonl", "studio.lock"}

func deleteData(root string) error {
	var errs []error
	for _, name := range dataNames {
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
