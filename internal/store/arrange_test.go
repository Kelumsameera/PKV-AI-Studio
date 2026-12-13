package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

func TestShiftGroupAndDetach(t *testing.T) {
	path := setup(t)
	// Neighbours may move through each other's old place, as one step.
	commit(t, path, op("clip.group", `{"clipIds":["1","2"]}`), op("clip.shift", `{"clipIds":["1","2"],"deltaUs":1000000}`))
	v := clips(t, path, 0)
	if v[0].StartUS != 1_000_000 || v[1].StartUS != 5_000_000 || v[0].Group == "" || v[0].Group != v[1].Group {
		t.Fatalf("got %+v", v)
	}
	if _, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{op("clip.shift", `{"clipIds":["1"],"deltaUs":500000}`)}}); err == nil {
		t.Error("a shift onto another clip was accepted")
	}
	commit(t, path, op("clip.ungroup", `{"clipId":"2"}`), op("clip.update", `{"clipId":"1","props":{"volume":80}}`), op("clip.detach", `{"clipId":"1","newId":"s"}`))
	sound, video := clips(t, path, 0), clips(t, path, 1)
	if len(sound) != 1 || sound[0].ID != "s" || sound[0].StartUS != 1_000_000 || sound[0].Props["volume"] != 80 || video[0].Props["volume"] != 0 || video[0].Group != "" {
		t.Fatalf("got %+v and %+v", sound, video)
	}
}

func TestTrackAudioAndMarkers(t *testing.T) {
	path := setup(t)
	commit(t, path, op("track.add", `{"id":"voice","kind":"audio"}`), op("track.audio", `{"trackId":"v","lowDb":3,"duckUnder":"voice"}`),
		op("marker.add", `{"id":"b","timeUs":2000000}`), op("marker.add", `{"id":"a","timeUs":1000000,"label":"Start"}`))
	p, _ := Load(path)
	if got := p.Timeline.Tracks[0].Audio; got == nil || *got != (project.AudioSettings{LowDB: 3, DuckUnder: "voice", DuckDB: 12}) {
		t.Errorf("got %+v", got)
	}
	if m := p.Timeline.Markers; len(m) != 2 || m[0].ID != "a" {
		t.Errorf("got %+v", m)
	}
	for _, bad := range []edit.Operation{op("track.audio", `{"trackId":"v","duckUnder":"v"}`), op("track.audio", `{"trackId":"v","midDb":40}`), op("marker.delete", `{"markerIds":["x"]}`)} {
		if _, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{bad}}); err == nil {
			t.Errorf("%s %s was accepted", bad.Op, bad.Params)
		}
	}
	commit(t, path, op("track.delete", `{"trackId":"voice"}`), op("track.audio", `{"trackId":"v","lowDb":0,"duckDb":0}`), op("marker.delete", `{}`))
	if p, _ = Load(path); p.Timeline.Tracks[0].Audio != nil || len(p.Timeline.Markers) != 0 {
		t.Errorf("got %+v", p.Timeline)
	}
}

// Every look must be valid on clips of any length.
func TestLooksAreValid(t *testing.T) {
	for _, us := range []int64{40_000, 900_000, 10_000_000} {
		for _, look := range project.Presets {
			p := project.New("looks")
			p.Assets = []project.Asset{{ID: "a", Kind: project.KindVideo, Path: "a.mp4", DurationUS: 20_000_000, Width: 640, Height: 360}}
			p.Timeline.Tracks = []project.Track{{ID: "v", Kind: project.TrackVideo, Clips: []project.Clip{{ID: "c", AssetID: "a", DurationUS: us}}}}
			file := filepath.Join(t.TempDir(), "p.json")
			if err := Create(file, p); err != nil {
				t.Fatal(err)
			}
			params, _ := json.Marshal(map[string]string{"clipId": "c", "look": look.ID})
			if _, err := Edit(t.Context(), file, edit.Env{}, Request{Operations: []edit.Operation{{Op: "look.apply", Params: params}}}); err != nil {
				t.Errorf("%s on %d us: %v", look.ID, us, err)
			}
		}
	}
}

func TestCaptionsFromAFileStayInAllowedFolders(t *testing.T) {
	path := setup(t)
	dir := filepath.Dir(path)
	text := []byte("1\n00:00:01,000 --> 00:00:02,000\nආයුබෝවන්\n")
	for _, name := range []string{"subs.srt", "secret.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), text, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	open := edit.Env{}
	closed := edit.Env{CheckPath: func(string) error { return errors.New("outside the workspace") }}
	if _, err := Edit(t.Context(), path, open, Request{Operations: []edit.Operation{op("captions.import", `{"path":"subs.srt"}`)}}); err != nil {
		t.Error(err)
	}
	for name, c := range map[string]struct {
		env    edit.Env
		params string
	}{"another file type": {open, `{"path":"secret.txt"}`}, "outside": {closed, `{"path":"subs.srt"}`}, "neither": {open, `{}`}} {
		if _, err := Edit(t.Context(), path, c.env, Request{Operations: []edit.Operation{op("captions.import", c.params)}}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
