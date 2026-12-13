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
		if p, err := Load(filepath.Join(dir, f.Name())); err == nil {
			items = append(items, File{f.Name(), p.Name, info.ModTime(), p.Settings})
		}
	}
	slices.SortFunc(items, func(a, b File) int { return b.Modified.Compare(a.Modified) })
	return items, nil
}
