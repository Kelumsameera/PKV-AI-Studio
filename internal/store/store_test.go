package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

// env reports every file as a 10.01 s clip, which does not end on a 30 fps frame.
var env = edit.Env{Probe: func(_ context.Context, path string) (project.Asset, error) {
	return project.Asset{Kind: project.KindVideo, DurationUS: 10_010_000, HasAudio: true}, nil
}}

func op(name, params string) edit.Operation {
	return edit.Operation{Op: name, Params: json.RawMessage(params)}
}

func setup(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "demo.json")
	if err := Create(path, project.New("Demo")); err != nil {
		t.Fatal(err)
	}
	commit(t, path,
		op("media.import", `{"id":"a","path":"a.mp4"}`),
		op("track.add", `{"id":"v","kind":"video"}`),
		op("clip.add", `{"id":"1","trackId":"v","assetId":"a","durationUs":4000000}`),
		op("clip.add", `{"id":"2","trackId":"v","assetId":"a"}`))
	return path
}

func commit(t *testing.T, path string, ops ...edit.Operation) {
	t.Helper()
	if _, err := Edit(context.Background(), path, env, Request{Operations: ops}); err != nil {
		t.Fatal(err)
	}
}

// layout renders clips as id:start+duration@source.
func layout(t *testing.T, path string) []string {
	t.Helper()
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range p.Timeline.Tracks[0].Clips {
		out = append(out, fmt.Sprintf("%s:%d+%d@%d", c.ID, c.StartUS, c.DurationUS, c.SourceStartUS))
	}
	return out
}

func TestClipOperations(t *testing.T) {
	tests := []struct {
		name string
		op   edit.Operation
		want []string
	}{
		{"split", op("clip.split", `{"clipId":"1","atUs":1000000,"newId":"x"}`),
			[]string{"1:0+1000000@0", "x:1000000+3000000@1000000", "2:4000000+10000000@0"}},
		{"trim end ripple", op("clip.trim", `{"clipId":"1","edge":"end","toUs":3000000,"ripple":true}`),
			[]string{"1:0+3000000@0", "2:3000000+10000000@0"}},
		{"trim start", op("clip.trim", `{"clipId":"1","edge":"start","toUs":1000000}`),
			[]string{"1:1000000+3000000@1000000", "2:4000000+10000000@0"}},
		{"trim start ripple", op("clip.trim", `{"clipId":"1","edge":"start","toUs":1000000,"ripple":true}`),
			[]string{"1:0+3000000@1000000", "2:3000000+10000000@0"}},
		{"fast ripple", op("clip.speed", `{"clipId":"1","speed":{"num":2,"den":1},"ripple":true}`),
			[]string{"1:0+2000000@0", "2:2000000+10000000@0"}},
		{"slow ripple", op("clip.speed", `{"clipId":"1","speed":{"num":1,"den":2},"ripple":true}`),
			[]string{"1:0+8000000@0", "2:8000000+10000000@0"}},
		{"ripple delete", op("clip.delete", `{"clipId":"1","ripple":true}`), []string{"2:0+10000000@0"}},
		{"move snaps to frame", op("clip.move", `{"clipId":"2","startUs":5010000}`),
			[]string{"1:0+4000000@0", "2:5000000+10000000@0"}},
		{"slip", op("clip.slip", `{"clipId":"1","sourceStartUs":6000000}`),
			[]string{"1:0+4000000@6000000", "2:4000000+10000000@0"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := setup(t)
			before := layout(t, path)
			commit(t, path, tc.op)
			if got := layout(t, path); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %v\nwant %v", got, tc.want)
			}
			if _, err := Undo(path); err != nil {
				t.Fatal(err)
			}
			if got := layout(t, path); !reflect.DeepEqual(got, before) {
				t.Fatalf("undo gave %v", got)
			}
			p, err := Redo(path)
			if err != nil {
				t.Fatal(err)
			}
			if got := layout(t, path); !reflect.DeepEqual(got, tc.want) || p.Revision != 4 {
				t.Fatalf("redo gave %v at revision %d", got, p.Revision)
			}
		})
	}
}

func TestFailedBatchChangesNothing(t *testing.T) {
	tests := []struct {
		op   edit.Operation
		code string
	}{
		{op("clip.move", `{"clipId":"2","startUs":1000000}`), edit.CodeConflict},
		{op("clip.trim", `{"clipId":"1","edge":"end","toUs":5000000}`), edit.CodeConflict},
		{op("clip.slip", `{"clipId":"1","sourceStartUs":7000000}`), edit.CodeInvalid},
		{op("clip.add", `{"id":"1","trackId":"v","assetId":"a"}`), edit.CodeConflict},
		{op("clip.split", `{"clipId":"1","atUs":1000000,"newId":"2"}`), edit.CodeInvalid},
		{op("clip.delete", `{"clipId":"nope"}`), edit.CodeNotFound},
		{op("clip.delete", `{"clipId":"1","bogus":1}`), edit.CodeInvalid},
		{op("media.remove", `{"assetId":"a"}`), edit.CodeConflict},
		{op("nope", `{}`), edit.CodeInvalid},
	}
	for _, tc := range tests {
		path := setup(t)
		before, _ := os.ReadFile(path)
		_, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{
			op("track.add", `{"kind":"audio"}`), tc.op}})
		var e *edit.Error
		if !errors.As(err, &e) || e.Code != tc.code || e.Operation == nil || *e.Operation != 1 {
			t.Errorf("%s %s: got %v, want code %s", tc.op.Op, tc.op.Params, err, tc.code)
		}
		if after, _ := os.ReadFile(path); string(after) != string(before) {
			t.Errorf("%s changed the project", tc.op.Op)
		}
	}
}

func TestLockedTrack(t *testing.T) {
	path := setup(t)
	commit(t, path, op("track.update", `{"trackId":"v","locked":true}`))
	for _, o := range []edit.Operation{op("clip.delete", `{"clipId":"1"}`), op("track.delete", `{"trackId":"v"}`)} {
		_, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{o}})
		var e *edit.Error
		if !errors.As(err, &e) || e.Code != edit.CodeLocked {
			t.Errorf("%s: %v", o.Op, err)
		}
	}
}

func TestNTSCSplitsStayFrameAligned(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ntsc.json")
	p := project.New("NTSC")
	p.Settings.FPS = project.Rational{Num: 30000, Den: 1001}
	if err := Create(path, p); err != nil {
		t.Fatal(err)
	}
	ops := []edit.Operation{op("media.import", `{"id":"a","path":"a.mp4"}`), op("track.add", `{"id":"v","kind":"video"}`),
		op("clip.add", `{"id":"c0","trackId":"v","assetId":"a"}`)}
	for i := range 20 {
		ops = append(ops, op("clip.split", fmt.Sprintf(`{"clipId":"c%d","atUs":%d,"newId":"c%d"}`, i, (i+1)*417_083, i+1)))
	}
	ops = append(ops, op("clip.delete", `{"clipId":"c3","ripple":true}`))
	commit(t, path, ops...)
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	end := int64(0)
	for _, c := range got.Timeline.Tracks[0].Clips {
		if c.StartUS != end || got.Settings.SnapUS(c.StartUS) != c.StartUS || got.Settings.SnapUS(c.EndUS()) != c.EndUS() {
			t.Errorf("clip %s at %d+%d leaves a gap or is off the frame grid", c.ID, c.StartUS, c.DurationUS)
		}
		end = c.EndUS()
	}
}

func TestRevisionCheckAndDryRun(t *testing.T) {
	path := setup(t)
	stale := int64(0)
	ops := []edit.Operation{op("track.add", `{"kind":"audio"}`)}
	_, err := Edit(context.Background(), path, env, Request{BaseRevision: &stale, Operations: ops})
	var e *edit.Error
	if !errors.As(err, &e) || e.Code != edit.CodeRevision {
		t.Errorf("stale edit: %v", err)
	}
	out, err := Edit(context.Background(), path, env, Request{DryRun: true, Operations: ops})
	if err != nil || out.Revision != 1 || len(out.Results) != 1 {
		t.Errorf("dry run: %+v, %v", out, err)
	}
	if p, _ := Load(path); len(p.Timeline.Tracks) != 1 {
		t.Error("dry run changed the project")
	}
}

func TestConcurrentEditsAreSerialized(t *testing.T) {
	path := setup(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{op("track.add", `{"kind":"audio"}`)}}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if p, err := Load(path); err != nil || len(p.Timeline.Tracks) != 9 || p.Revision != 9 {
		t.Errorf("tracks %d, revision %d, %v", len(p.Timeline.Tracks), p.Revision, err)
	}
}

func TestNewEditClearsRedoAndCreateNeverOverwrites(t *testing.T) {
	path := setup(t)
	if _, err := Undo(path); err != nil {
		t.Fatal(err)
	}
	commit(t, path, op("track.add", `{"kind":"audio"}`))
	if _, err := Redo(path); err == nil {
		t.Error("redo survived a new edit")
	}
	if err := Create(path, project.New("Other")); err == nil {
		t.Error("Create replaced a project")
	}
}
