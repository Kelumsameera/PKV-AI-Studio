//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, _ := os.ReadFile(path)
			rel, _ := filepath.Rel(dir, path)
			out[filepath.ToSlash(rel)] = string(data)
		}
		return nil
	})
	return out
}

func installed(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	for name, body := range map[string]string{"app.exe": "v1", "ui/index.html": "v1", "gone.dll": "v1", "user-note.txt": "mine"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, []string{"app.exe", filepath.FromSlash("ui/index.html"), "gone.dll"}
}

func writeText(body string) func(string) error {
	return func(to string) error {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return os.WriteFile(to, []byte(body), 0o644)
	}
}

func TestUpgradeReplacesFilesAndDropsOldOnes(t *testing.T) {
	dir, old := installed(t)
	list, err := replace(dir, old, func(put func(string, func(string) error) error) error {
		return errors.Join(put("app.exe", writeText("v2")), put(filepath.FromSlash("ui/index.html"), writeText("v2")), put("new.dll", writeText("v2")))
	})
	if err != nil {
		t.Fatal(err)
	}
	got := files(t, dir)
	want := map[string]string{"app.exe": "v2", "ui/index.html": "v2", "new.dll": "v2", "user-note.txt": "mine"}
	if len(got) != len(want) {
		t.Fatalf("files %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("files %v, want %v", got, want)
		}
	}
	if !slices.Contains(list, "new.dll") || slices.Contains(list, "gone.dll") {
		t.Fatalf("list %v", list)
	}
}

func TestFailedUpgradeRestoresEarlierVersion(t *testing.T) {
	dir, old := installed(t)
	before := files(t, dir)
	_, err := replace(dir, old, func(put func(string, func(string) error) error) error {
		if err := put("app.exe", writeText("v2")); err != nil {
			return err
		}
		if err := put("new.dll", writeText("v2")); err != nil {
			return err
		}
		return put(filepath.FromSlash("ui/index.html"), func(to string) error {
			_ = os.WriteFile(to, []byte("half"), 0o644)
			return errors.New("disk full")
		})
	})
	if err == nil {
		t.Fatal("the failed upgrade reported success")
	}
	after := files(t, dir)
	if len(after) != len(before) {
		t.Fatalf("after rollback %v, want %v", after, before)
	}
	for k, v := range before {
		if after[k] != v {
			t.Fatalf("after rollback %v, want %v", after, before)
		}
	}
}

func TestDeleteDataKeepsProjects(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Projects/a.json", "Cache/x", "Proxies/p.mp4", "assistant.json", "api-token", "Build/pkv.exe"} {
		_ = os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755)
		_ = os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644)
	}
	if err := deleteData(root); err != nil {
		t.Fatal(err)
	}
	got := files(t, root)
	if len(got) != 2 || got["Projects/a.json"] == "" || got["Build/pkv.exe"] == "" {
		t.Fatalf("left %v", got)
	}
}
