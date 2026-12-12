// Package workspace confines remote clients (MCP and HTTP) to chosen directories.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Access lists permitted directories. The first is the workspace, which holds
// projects; media may be read from any of them.
type Access struct{ roots []string }

func New(workspace string, mediaDirs []string) (*Access, error) {
	a := &Access{}
	for _, dir := range append([]string{workspace}, mediaDirs...) {
		root, err := filepath.Abs(dir)
		if err == nil {
			root, err = filepath.EvalSymlinks(root)
		}
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", dir)
		}
		a.roots = append(a.roots, root)
	}
	return a, nil
}

func (a *Access) Root() string { return a.roots[0] }

// Project resolves a project path, which must lie inside the workspace.
func (a *Access) Project(name string) (string, error) {
	path := filepath.FromSlash(name)
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(a.roots[0], path)
		if err != nil {
			return "", fmt.Errorf("project %q must be a .json file inside the workspace", name)
		}
		path = rel
	}
	if !filepath.IsLocal(path) || !strings.EqualFold(filepath.Ext(path), ".json") {
		return "", fmt.Errorf("project %q must be a .json file inside the workspace", name)
	}
	path = filepath.Join(a.roots[0], path)
	// The file may not exist yet, but its directory must really be in the workspace.
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	path = filepath.Join(dir, filepath.Base(path))
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if !inside(a.roots[0], path) {
		return "", fmt.Errorf("project %q must be a .json file inside the workspace", name)
	}
	return path, nil
}

// Media resolves a media path, relative to base unless absolute.
func (a *Access) Media(base, path string) (string, error) {
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(base, path)
	}
	path = filepath.Clean(path)
	return path, a.CheckMedia(path)
}

// CheckMedia allows files in the workspace or a configured media directory.
func (a *Access) CheckMedia(path string) error {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	for _, root := range a.roots {
		if inside(root, real) {
			return nil
		}
	}
	return fmt.Errorf("%s is outside the allowed directories; allow it with --media-dir", path)
}

func inside(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}
