package mcpserver

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connect(t *testing.T, workspace string) func(tool string, args map[string]any) (string, bool) {
	t.Helper()
	s, stop, err := New(workspace, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	ctx := context.Background()
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := s.Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test"}, nil).Connect(ctx, clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close() })
	return func(tool string, args map[string]any) (string, bool) {
		t.Helper()
		r, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		return r.Content[0].(*mcp.TextContent).Text, !r.IsError
	}
}

func TestEditingSession(t *testing.T) {
	call := connect(t, t.TempDir())
	must := func(tool string, args map[string]any) string {
		t.Helper()
		out, ok := call(tool, args)
		if !ok {
			t.Fatalf("%s failed: %s", tool, out)
		}
		return out
	}
	must("project_create", map[string]any{"project": "p.json", "name": "Demo"})
	must("track_add", map[string]any{"project": "p.json", "id": "v", "kind": "video"})
	must("edit_batch", map[string]any{"project": "p.json", "baseRevision": 1, "operations": []any{
		map[string]any{"op": "track.add", "params": map[string]any{"id": "a", "kind": "audio"}},
		map[string]any{"op": "track.move", "params": map[string]any{"trackId": "a", "index": 0}}}})
	must("undo", map[string]any{"project": "p.json"})
	var p struct {
		Revision int64
		Timeline struct{ Tracks []struct{ ID string } }
	}
	if err := json.Unmarshal([]byte(must("project_inspect", map[string]any{"project": "p.json"})), &p); err != nil {
		t.Fatal(err)
	}
	if p.Revision != 3 || len(p.Timeline.Tracks) != 1 || p.Timeline.Tracks[0].ID != "v" {
		t.Errorf("unexpected project %+v", p)
	}
	if out, ok := call("track_delete", map[string]any{"project": "p.json", "trackId": "zz"}); ok || !strings.Contains(out, `"not_found"`) {
		t.Errorf("missing track: %s", out)
	}
}

func TestClientsStayInsideTheWorkspace(t *testing.T) {
	parent := t.TempDir()
	workspace := filepath.Join(parent, "work")
	if err := os.Mkdir(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(parent, "secret.json")
	if err := os.WriteFile(secret, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := connect(t, workspace)
	if out, ok := call("project_create", map[string]any{"project": "p.json", "name": "Demo"}); !ok {
		t.Fatal(out)
	}
	for _, path := range []string{"../secret.json", secret} {
		if out, ok := call("project_inspect", map[string]any{"project": path}); ok || !strings.Contains(out, "inside the workspace") {
			t.Errorf("project %s: %s", path, out)
		}
		for _, c := range []struct {
			tool string
			in   map[string]any
		}{
			{"media_inspect", map[string]any{"path": path}},
			{"media_import", map[string]any{"project": "p.json", "path": path}},
		} {
			if out, ok := call(c.tool, c.in); ok || !strings.Contains(out, "outside the allowed directories") {
				t.Errorf("%s %s: %s", c.tool, path, out)
			}
		}
	}
}
