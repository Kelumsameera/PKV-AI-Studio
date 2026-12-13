package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"pkv-ai-studio/internal/edit"
)

// Recovered describes what Recover did.
type Recovered struct {
	Revision int64 `json:"revision"`
	// Kept is where the unreadable file was moved; it is never deleted.
	Kept string `json:"kept,omitempty"`
}

// Recover restores a project that no longer reads from the newest saved
// copy that does: the copy of the latest save, then older undo steps. The damaged file is kept beside it under a new name.
// A project that reads is left alone.
func Recover(path string) (Recovered, error) {
	unlock, err := lock(path)
	if err != nil {
		return Recovered{}, err
	}
	defer unlock()
	_, _, loadErr := load(path)
	if loadErr == nil {
		return Recovered{}, &edit.Error{Code: edit.CodeInvalid, Message: path + " reads correctly; nothing to recover"}
	}
	if errors.Is(loadErr, fs.ErrNotExist) && !exists(historyDir(path)) {
		return Recovered{}, loadErr
	}
	files, err := entries(path, "undo")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Recovered{}, err
	}
	slices.Reverse(files)
	for i, f := range append([]string{latest(path)}, files...) {
		p, data, err := load(f)
		if err != nil {
			continue
		}
		var kept string
		if exists(path) {
			kept = fmt.Sprintf("%s.damaged-%s", path, time.Now().Format("20060102-150405"))
			if err := os.Rename(path, kept); err != nil {
				return Recovered{}, err
			}
		}
		if err := writeAtomic(path, data); err != nil {
			return Recovered{}, err
		}
		if i > 0 {
			// The restored entry is now the project, not a step back from it.
			_ = os.Remove(f)
		}
		return Recovered{Revision: p.Revision, Kept: kept}, nil
	}
	return Recovered{}, fmt.Errorf("%w; no readable copy in %s", loadErr, historyDir(path))
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// staleAge is how old a leftover temporary file must be before it is removed:
// younger ones may belong to a save that is still running.
const staleAge = time.Hour

// cleanTemp removes temporary files that interrupted saves of this project
// left behind. Only names this package creates are touched.
func cleanTemp(path string) {
	dir, prefix := filepath.Dir(path), "."+filepath.Base(path)+".tmp-"
	for _, d := range []string{dir, filepath.Join(historyDir(path), "undo"), filepath.Join(historyDir(path), "redo")} {
		list, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range list {
			name := e.Name()
			if e.IsDir() || !strings.HasPrefix(name, ".") || !strings.Contains(name, ".tmp-") {
				continue
			}
			if d == dir && !strings.HasPrefix(name, prefix) {
				continue
			}
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > staleAge {
				_ = os.Remove(filepath.Join(d, name))
			}
		}
	}
}
