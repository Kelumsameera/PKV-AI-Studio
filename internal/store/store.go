// Package store persists projects with atomic saves, cross-process locking and
// an on-disk undo history.
package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

const (
	maxUndo     = 200
	maxFileSize = 64 << 20
)

// Request is one transaction against a project file. It is also the format of
// editing scripts.
type Request struct {
	// BaseRevision, when set, must match the stored revision.
	BaseRevision *int64           `json:"baseRevision,omitempty"`
	DryRun       bool             `json:"dryRun,omitempty"`
	Operations   []edit.Operation `json:"operations"`
}

type Outcome struct {
	// Revision is the stored revision; a dry run leaves it unchanged.
	Revision int64         `json:"revision"`
	DryRun   bool          `json:"dryRun"`
	Results  []edit.Result `json:"results"`
}

func Load(path string) (project.Project, error) {
	p, _, err := load(path)
	return p, err
}

func load(path string) (project.Project, []byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return project.Project{}, nil, err
	}
	if info.Size() > maxFileSize {
		return project.Project{}, nil, fmt.Errorf("%s is too large to be a project", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return project.Project{}, nil, err
	}
	// PowerShell 5.1 writes UTF-8 files with a byte order mark.
	p, err := project.Decode(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	if err != nil {
		return project.Project{}, nil, fmt.Errorf("read project %s: %w", path, err)
	}
	return p, data, nil
}

// Create writes a new project and never replaces an existing file.
func Create(path string, p project.Project) error {
	if err := p.Validate(); err != nil {
		return err
	}
	unlock, err := lock(path)
	if err != nil {
		return err
	}
	defer unlock()
	for _, existing := range []string{path, historyDir(path)} {
		if _, err := os.Lstat(existing); err == nil {
			return &edit.Error{Code: edit.CodeConflict, Message: existing + " already exists"}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return save(path, p)
}

// Edit applies a transaction: every operation is committed, or none.
func Edit(ctx context.Context, path string, env edit.Env, req Request) (Outcome, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Outcome{}, err
	}
	env.ProjectDir = filepath.Dir(abs)
	unlock, err := lock(path)
	if err != nil {
		return Outcome{}, err
	}
	defer unlock()
	current, raw, err := load(path)
	if err != nil {
		return Outcome{}, err
	}
	if req.BaseRevision != nil && *req.BaseRevision != current.Revision {
		return Outcome{}, &edit.Error{Code: edit.CodeRevision, Message: fmt.Sprintf(
			"the project is at revision %d, not %d; reload it and retry", current.Revision, *req.BaseRevision)}
	}
	next, results, err := edit.Apply(ctx, current, env, req.Operations)
	if err != nil {
		return Outcome{}, err
	}
	if req.DryRun {
		return Outcome{Revision: current.Revision, DryRun: true, Results: results}, nil
	}
	if err := push(path, "undo", current.Revision, raw); err != nil {
		return Outcome{}, err
	}
	// A new edit ends the redo branch. Clear it before committing, so a failure
	// can never leave redo entries that would discard the new edit.
	if err := os.RemoveAll(filepath.Join(historyDir(path), "redo")); err != nil {
		return Outcome{}, err
	}
	if err := save(path, next); err != nil {
		return Outcome{}, err
	}
	prune(path)
	cleanTemp(path)
	return Outcome{Revision: next.Revision, Results: results}, nil
}

func Undo(path string) (project.Project, error) { return step(path, "undo", "redo") }
func Redo(path string) (project.Project, error) { return step(path, "redo", "undo") }

func step(path, from, to string) (project.Project, error) {
	unlock, err := lock(path)
	if err != nil {
		return project.Project{}, err
	}
	defer unlock()
	current, raw, err := load(path)
	if err != nil {
		return project.Project{}, err
	}
	history, err := entries(path, from)
	if err != nil {
		return project.Project{}, err
	}
	if len(history) == 0 {
		return project.Project{}, &edit.Error{Code: edit.CodeNotFound, Message: "nothing to " + from}
	}
	entry := history[len(history)-1]
	target, _, err := load(entry)
	if err != nil {
		return project.Project{}, err
	}
	// Revisions only move forward, so stale clients are always detected.
	target.Revision = current.Revision + 1
	if err := push(path, to, current.Revision, raw); err != nil {
		return project.Project{}, err
	}
	if err := save(path, target); err != nil {
		return project.Project{}, err
	}
	return target, os.Remove(entry)
}

func historyDir(path string) string { return path + ".history" }

// entries returns history files oldest first; names are zero-padded revisions.
func entries(path, kind string) ([]string, error) {
	dir := filepath.Join(historyDir(path), kind)
	found, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var files []string
	for _, f := range found {
		if name := f.Name(); filepath.Ext(name) == ".json" {
			files = append(files, filepath.Join(dir, name))
		}
	}
	return files, nil
}

func push(path, kind string, revision int64, data []byte) error {
	dir := filepath.Join(historyDir(path), kind)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, fmt.Sprintf("%016d.json", revision)), data)
}

func prune(path string) {
	files, err := entries(path, "undo")
	for err == nil && len(files) > maxUndo {
		err = os.Remove(files[0])
		files = files[1:]
	}
}

func save(path string, p project.Project) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := writeAtomic(path, data); err != nil {
		return err
	}
	// A second copy lets Recover restore the latest save if the file is damaged
	// later, for example by a sync client or a disk fault.
	if err := os.MkdirAll(historyDir(path), 0o700); err != nil {
		return err
	}
	return writeAtomic(latest(path), data)
}

func latest(path string) string { return filepath.Join(historyDir(path), "latest.json") }

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Sync clients and virus scanners briefly hold files open on Windows.
	for attempt := 0; ; attempt++ {
		if err = os.Rename(f.Name(), path); err == nil || attempt == 10 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func lock(path string) (func(), error) {
	l := flock.New(path + ".lock")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := l.TryLockContext(ctx, 25*time.Millisecond)
	if errors.Is(err, context.DeadlineExceeded) {
		return nil, &edit.Error{Code: edit.CodeConflict, Message: "another process is editing " + path}
	}
	if err != nil {
		return nil, err
	}
	return func() { _ = l.Unlock() }, nil
}
