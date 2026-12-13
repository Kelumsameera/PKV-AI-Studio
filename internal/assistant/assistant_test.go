package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/store"
)

func ptr(s string) *string { return &s }

// model answers each chat request with the next scripted reply.
func model(t *testing.T, replies ...string) (*Service, string, *[]string) {
	t.Helper()
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body bytes.Buffer
		_, _ = body.ReadFrom(r.Body)
		seen = append(seen, body.String())
		if len(replies) == 0 {
			http.Error(w, "out of replies", http.StatusTeapot)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": message{"assistant", replies[0]}, "prompt_eval_count": 10, "eval_count": 5})
		replies = replies[1:]
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	s := New(dir)
	if _, err := s.Configure("ollama", Change{Endpoint: &srv.URL, Model: ptr("test")}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "p.json")
	if err := store.Create(path, project.New("P")); err != nil {
		t.Fatal(err)
	}
	return s, path, &seen
}

const good = `{"summary":"Adds a title","steps":[{"label":"Title","operations":[{"op":"track.add","params":{"id":"t","kind":"text"}},
	{"op":"text.add","params":{"trackId":"t","content":"ආයුබෝවන්","startUs":0,"durationUs":2000000}}]}]}`

func TestPlanIsRepairedThenApplied(t *testing.T) {
	s, path, seen := model(t, "Sure! Here you go.",
		`{"steps":[{"operations":[{"op":"clip.delete","params":{"clipId":"nope"}}]}]}`, "```json\n"+good+"\n```")
	p, _ := store.Load(path)
	var events []string
	plan, err := s.Plan(context.Background(), "p.json", p, edit.Env{}, Ask{Provider: "ollama", Prompt: "add a title"}, func(e Event) { events = append(events, e.Type) })
	if err != nil {
		t.Fatal(err)
	}
	if plan.Attempts != 3 || plan.Usage.Input != 30 || !strings.Contains((*seen)[2], "nope") {
		t.Errorf("unexpected plan: %+v", plan)
	}
	if strings.Join(events, " ") != "attempt text attempt text attempt text" {
		t.Errorf("events: %v", events)
	}
	if p, _ := store.Load(path); p.Revision != 0 {
		t.Error("planning changed the project")
	}
	if _, err := s.Apply(context.Background(), "other.json", path, plan.ID, edit.Env{}); err == nil {
		t.Error("a plan was applied to another project")
	}
	if _, err := s.Apply(context.Background(), "p.json", path, plan.ID, edit.Env{}); err != nil {
		t.Fatal(err)
	}
	if p, _ := store.Load(path); p.Revision != 1 || p.Timeline.Tracks[0].Clips[0].Text.Content != "ආයුබෝවන්" {
		t.Errorf("the plan was not applied: %+v", p.Timeline)
	}
	// A second approval is refused: the project has moved on.
	if _, err := s.Apply(context.Background(), "p.json", path, plan.ID, edit.Env{}); err == nil {
		t.Error("a stale plan was applied")
	}
	h, err := s.History("p.json")
	if err != nil || len(h) != 2 || h[0].Error == "" || h[1].Revision != 1 {
		t.Errorf("history: %+v, %v", h, err)
	}
	if p, err := store.Undo(path); err != nil || len(p.Timeline.Tracks) != 0 {
		t.Errorf("undo: %v", err)
	}
}

func TestModelsCannotReadFiles(t *testing.T) {
	bad := `{"steps":[{"operations":[{"op":"media.import","params":{"path":"C:/Windows/win.ini"}}]}]}`
	s, path, _ := model(t, bad, bad, bad)
	p, _ := store.Load(path)
	if _, err := s.Plan(context.Background(), "p.json", p, edit.Env{}, Ask{Provider: "ollama", Prompt: "x"}, func(Event) {}); err == nil || !strings.Contains(err.Error(), "may not be used") {
		t.Errorf("got %v", err)
	}
}

func TestKeysStayPrivate(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "")
	s := New(t.TempDir())
	p, err := s.Configure("openai", Change{Key: ptr("sk-test-value"), Model: ptr("m")})
	if err != nil {
		t.Skip(err)
	}
	if data, _ := os.ReadFile(s.configPath()); !p.HasKey || bytes.Contains(data, []byte("sk-test")) {
		t.Error("the key is not stored encrypted")
	}
	if _, c, err := s.connect("openai"); err != nil || c.key != "sk-test-value" {
		t.Errorf("key was not read back: %v", err)
	}
	// Another address must not inherit the key.
	if p, err = s.Configure("openai", Change{Endpoint: ptr("https://example.com/v1")}); err != nil || p.HasKey {
		t.Errorf("key kept for another service: %+v, %v", p, err)
	}
}
