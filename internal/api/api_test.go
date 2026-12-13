package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"pkv-ai-studio/internal/assistant"
	"pkv-ai-studio/internal/render"
	"pkv-ai-studio/internal/workspace"
)

func TestAPI(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "work")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.ToSlash(filepath.Join(parent, "secret.txt"))
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	evil := `{"schemaVersion":2,"name":"x","revision":0,"settings":{"width":64,"height":64,"fps":{"num":30,"den":1},"sampleRate":48000},
		"assets":[{"id":"s","kind":"image","path":"` + secret + `"}]}`
	if err := os.WriteFile(filepath.Join(dir, "evil.json"), []byte(evil), 0o600); err != nil {
		t.Fatal(err)
	}
	paths, err := workspace.New(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	h := New(Options{Paths: paths, Renders: render.NewQueue(paths), Assistant: assistant.New(dir), Token: "tok", Origins: []string{"http://127.0.0.1:5173"},
		UI: fstest.MapFS{"index.html": {Data: []byte("ui")}}, LaunchKey: "once"})
	const json = "application/json"
	for _, tc := range []struct {
		name, method, url, body string
		header                  map[string]string
		status                  int
	}{
		{"no token", "GET", "/api/health", "", map[string]string{"Authorization": ""}, 401},
		{"foreign origin", "GET", "/api/health", "", map[string]string{"Origin": "http://evil.test"}, 403},
		{"rebinding", "GET", "http://evil.test/api/health", "", nil, 403},
		{"health", "GET", "/api/health", "", map[string]string{"Origin": "http://127.0.0.1:5173"}, 200},
		{"create", "POST", "/api/projects", `{"file":"p.json","name":"P"}`, map[string]string{"Content-Type": json}, 200},
		{"create twice", "POST", "/api/projects", `{"file":"p.json","name":"P"}`, map[string]string{"Content-Type": json}, 409},
		{"form post", "POST", "/api/projects", `{"file":"q.json","name":"P"}`, map[string]string{"Content-Type": "text/plain"}, 422},
		{"escape", "POST", "/api/projects", `{"file":"../q.json","name":"P"}`, map[string]string{"Content-Type": json}, 422},
		{"edit", "POST", "/api/projects/p.json/edit", `{"baseRevision":0,"operations":[{"op":"track.add","params":{"kind":"video"}}]}`, map[string]string{"Content-Type": json}, 200},
		{"stale", "POST", "/api/projects/p.json/edit", `{"baseRevision":0,"operations":[{"op":"track.add","params":{"kind":"video"}}]}`, map[string]string{"Content-Type": json}, 409},
		{"undo", "POST", "/api/projects/p.json/undo", "", nil, 200},
		{"missing", "GET", "/api/projects/zz.json", "", nil, 404},
		{"upload", "PUT", "/api/uploads/a.txt", "data", nil, 200},
		{"upload again", "PUT", "/api/uploads/a.txt", "data", nil, 200},
		{"upload escape", "PUT", "/api/uploads/..%5Cx.txt", "data", nil, 422},
		{"upload stream name", "PUT", "/api/uploads/a.txt:b", "data", nil, 422},
		{"captions", "GET", "/api/projects/p.json/captions?format=srt", "", nil, 200},
		{"captions format", "GET", "/api/projects/p.json/captions?format=exe", "", nil, 422},
		{"interface", "GET", "/", "", map[string]string{"Authorization": ""}, 200},
		{"interface rebinding", "GET", "http://evil.test/", "", nil, 403},
		{"launch with wrong key", "GET", "/launch?key=x", "", nil, 403},
		{"launch", "GET", "/launch?key=once", "", nil, 303},
		{"launch again", "GET", "/launch?key=once", "", nil, 403},
		{"cookie", "GET", "/api/health", "", map[string]string{"Authorization": "", "Cookie": "pkv_session=tok"}, 200},
		{"wrong cookie", "GET", "/api/health", "", map[string]string{"Authorization": "", "Cookie": "pkv_session=no"}, 401},
		{"unknown provider", "PUT", "/api/assistant/providers/x", `{"model":"m"}`, map[string]string{"Content-Type": json}, 422},
		{"key sent in clear", "PUT", "/api/assistant/providers/openai", `{"endpoint":"http://example.com"}`, map[string]string{"Content-Type": json}, 422},
		{"media outside workspace", "GET", "/api/projects/evil.json/media/s", "", nil, 403},
	} {
		url := tc.url
		if strings.HasPrefix(url, "/") {
			url = "http://127.0.0.1" + url
		}
		r := httptest.NewRequest(tc.method, url, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer tok")
		for k, v := range tc.header {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%s: status %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "media", "a (2).txt")); err != nil || string(data) != "data" {
		t.Errorf("second upload: %q, %v", data, err)
	}
}
