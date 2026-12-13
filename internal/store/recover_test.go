package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecoverRestoresLatestSaveAndKeepsDamagedFile(t *testing.T) {
	path := setup(t)
	want := layout(t, path)
	before, _ := Load(path)
	if _, err := Recover(path); err == nil {
		t.Fatal("a readable project was recovered")
	}
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1,"name":"Dem`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("damaged project loaded")
	}
	if list, err := List(filepath.Dir(path)); err != nil || len(list) != 1 || !list[0].Damaged {
		t.Fatalf("List = %+v, %v; want the damaged project", list, err)
	}
	got, err := Recover(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != before.Revision {
		t.Fatalf("restored revision %d, want the latest save %d", got.Revision, before.Revision)
	}
	if strings.Join(layout(t, path), " ") != strings.Join(want, " ") {
		t.Fatalf("restored %v, want %v", layout(t, path), want)
	}
	if data, err := os.ReadFile(got.Kept); err != nil || !strings.HasSuffix(string(data), `"Dem`) {
		t.Fatalf("damaged file not kept: %v", err)
	}
	// Undo still steps back from the restored save.
	if _, err := Undo(path); err != nil {
		t.Fatal(err)
	}
}

func TestRecoverFallsBackToUndoHistory(t *testing.T) {
	path := setup(t)
	before, _ := Load(path)
	if err := os.WriteFile(path, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(latest(path), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Recover(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != before.Revision-1 {
		t.Fatalf("restored revision %d, want the step before %d", got.Revision, before.Revision)
	}
	if _, err := Load(path); err != nil {
		t.Fatal(err)
	}
}

func TestEditRemovesOnlyStaleTemporaryFiles(t *testing.T) {
	path := setup(t)
	dir := filepath.Dir(path)
	old := filepath.Join(dir, ".demo.json.tmp-123")
	fresh := filepath.Join(dir, ".demo.json.tmp-456")
	other := filepath.Join(dir, ".other.json.tmp-789")
	for _, f := range []string{old, fresh, other} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * staleAge)
	for _, f := range []string{old, other} {
		if err := os.Chtimes(f, past, past); err != nil {
			t.Fatal(err)
		}
	}
	commit(t, path, op("track.add", `{"id":"t","kind":"text"}`))
	if exists(old) || !exists(fresh) || !exists(other) {
		t.Fatalf("old removed=%v fresh kept=%v other kept=%v", !exists(old), exists(fresh), exists(other))
	}
}
