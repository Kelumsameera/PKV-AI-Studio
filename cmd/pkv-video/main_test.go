package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

func call(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, errs bytes.Buffer
	if got := run(t.Context(), args, strings.NewReader(""), &out, &errs); got != want {
		t.Fatalf("pkv-video %s: exit code %d, want %d: %s", strings.Join(args, " "), got, want, errs.String())
	}
	return out.String()
}

// Every registered operation must have a working command.
func TestEveryOperationHasACommand(t *testing.T) {
	for _, d := range edit.Definitions() {
		group, verb, _ := strings.Cut(d.Name, ".")
		if help := call(t, 0, group, verb, "--help"); !strings.Contains(help, "Usage:") {
			t.Errorf("%s has no help", d.Name)
		}
	}
	for _, args := range [][]string{{"effect", "list"}, {"look", "list"}, {"transition", "list"}, {"ramp", "list"}, {"keyframe", "properties"}, {"script", "operations"}} {
		if call(t, 0, args...) == "" {
			t.Errorf("%v printed nothing", args)
		}
	}
}

func TestEditFromTheCommandLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "p.json")
	call(t, 0, "project", "create", file)
	call(t, 0, "track", "add", file, "--id", "t", "--kind", "text")
	call(t, 0, "text", "add", file, "--id", "c", "--track-id", "t", "--content", "ශ්‍රී ලංකාව", "--duration-us", "2000000")
	call(t, 0, "look", "apply", file, "--clip-id", "c", "--look", "fade-in")
	call(t, 3, "look", "apply", file, "--clip-id", "c", "--look", "reveal-blur") // its blur needs a video clip
	call(t, 0, "marker", "add", file, "--time-us", "500000")
}

func TestExitCodes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "p.json")
	call(t, 2, "project", "create")
	call(t, 0, "project", "create", file)
	call(t, 3, "look", "apply", file, "--clip-id", "none", "--look", "push")
	call(t, 4, "marker", "add", file, "--time-us", "1", "--base-revision", "9")
	var p project.Project
	if err := json.Unmarshal([]byte(call(t, 0, "project", "inspect", file, "--json")), &p); err != nil || p.Revision != 0 {
		t.Errorf("rejected edits changed the project: %+v %v", p, err)
	}
}
