package store

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"pkv-ai-studio/internal/project"
)

// File is one project file in a folder.
type File struct {
	File     string           `json:"file"`
	Name     string           `json:"name"`
	Modified time.Time        `json:"modified"`
	Settings project.Settings `json:"settings"`
	// Damaged files no longer read but have saved copies; Recover restores them.
	Damaged bool `json:"damaged,omitempty"`
}

// List finds the projects in a folder, newest first.
func List(dir string) ([]File, error) {
	found, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	items := []File{}
	for _, f := range found {
		if f.IsDir() || !strings.EqualFold(filepath.Ext(f.Name()), ".json") || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		// Other JSON files in the folder are simply not projects.
		path := filepath.Join(dir, f.Name())
		if p, err := Load(path); err == nil {
			items = append(items, File{File: f.Name(), Name: p.Name, Modified: info.ModTime(), Settings: p.Settings})
		} else if exists(latest(path)) {
			items = append(items, File{File: f.Name(), Name: strings.TrimSuffix(f.Name(), filepath.Ext(f.Name())), Modified: info.ModTime(), Damaged: true})
		}
	}
	slices.SortFunc(items, func(a, b File) int { return b.Modified.Compare(a.Modified) })
	return items, nil
}
