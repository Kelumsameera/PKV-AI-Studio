package render

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
)

func sample(t *testing.T, name string, assets ...project.Asset) project.Project {
	t.Helper()
	p := project.New(name)
	p.Settings.Width, p.Settings.Height, p.Settings.FPS = 320, 180, project.Rational{Num: 30, Den: 1}
	p.Assets = assets
	return p
}

func code(err error) string {
	var e *edit.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestPlan(t *testing.T) {
	p := sample(t, "plan")
	p.Timeline.Tracks = []project.Track{
		{ID: "a", Kind: project.TrackText, Clips: []project.Clip{{ID: "c", DurationUS: 1_000_000}}},
		{ID: "b", Kind: project.TrackAudio, Solo: true},
	}
	none := func(string) (string, error) { return "", os.ErrNotExist }
	got, err := newPlan(p, Options{}, none)
	if err != nil || got.Frames != 30 || got.Tracks[0].Audible || !got.Tracks[1].Audible {
		t.Fatalf("%+v %v", got, err)
	}
	p.Settings.Width, p.Settings.Height = 1080, 1920
	if got, _ = newPlan(p, Options{ShortSide: 720, FPS: &project.Rational{Num: 30000, Den: 1001}}, none); got.Width != 720 || got.Height != 1280 || got.Frames != 30 {
		t.Fatalf("%dx%d, %d frames", got.Width, got.Height, got.Frames)
	}
	for name, o := range map[string]Options{"size": {ShortSide: -2}, "codec": {Codec: "av9"}, "encoder": {Encoder: "x"}, "renderer": {Renderer: "x"}, "quality": {Quality: "x"}, "range": {StartUS: 5, EndUS: 2_000_000}} {
		if _, err := newPlan(p, o, none); code(err) != edit.CodeInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	p.Assets = []project.Asset{{ID: "m", Kind: project.KindVideo, Path: "gone.mp4"}}
	p.Timeline.Tracks[0] = project.Track{ID: "a", Kind: project.TrackVideo, Clips: []project.Clip{{ID: "c", AssetID: "m", DurationUS: 1_000_000}}}
	if _, err := newPlan(p, Options{}, none); code(err) != edit.CodeMedia {
		t.Errorf("missing media: %v", err)
	}
}

func TestFinalizeKeepsExistingFiles(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	os.WriteFile(from, []byte("new"), 0o600)
	os.WriteFile(to, []byte("old"), 0o600)
	if err := finalize(from, to, false); code(err) != edit.CodeConflict {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); string(b) != "old" {
		t.Fatal("the existing file was replaced")
	}
	if err := finalize(from, to, true); err != nil {
		t.Fatal(err)
	}
}

// Runs the real engine; skipped where it has not been built.
func TestExport(t *testing.T) {
	if err := ready(); err != nil {
		t.Skip(err)
	}
	dir, ctx := t.TempDir(), context.Background()
	ffmpeg, _ := media.Tool("ffmpeg")
	src := filepath.Join(dir, "src.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=red:s=320x180:r=30:d=2", "-f", "lavfi", "-i", "sine=d=2", "-c:v", "mpeg4", "-c:a", "aac", src).CombinedOutput(); err != nil {
		t.Skipf("no test media: %s", out)
	}
	p := sample(t, "export", project.Asset{ID: "m", Kind: project.KindVideo, Path: "src.mp4", HasAudio: true, DurationUS: 2_000_000})
	p.Timeline.Tracks = []project.Track{{ID: "v", Kind: project.TrackVideo, Clips: []project.Clip{{ID: "c", AssetID: "m", DurationUS: 1_000_000}}}}
	resolve := FilesBeside(filepath.Join(dir, "p.json"))
	out := filepath.Join(dir, "out.mp4")
	r, err := Export(ctx, p, Options{Encoder: "software", Renderer: "cpu"}, resolve, out, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.File.Frames != 30 || r.File.AudioCodec != "aac" || r.Encoder == "" || r.Renderer != "cpu" {
		t.Errorf("%+v", r)
	}
	if _, err := Export(ctx, p, Options{}, resolve, out, false, nil); code(err) != edit.CodeConflict {
		t.Errorf("existing output: %v", err)
	}
	p.Timeline.Tracks[0].Hidden, p.Timeline.Tracks[0].Muted = true, true
	if _, err := Export(ctx, p, Options{}, resolve, src, true, nil); code(err) != edit.CodeInvalid {
		t.Errorf("unused source media was not protected: %v", err)
	}
	p.Timeline.Tracks[0].Hidden = false

	data, err := Frame(ctx, p, Options{}, resolve, 500_000)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, _ := img.At(160, 90).RGBA(); r>>8 < 240 || g>>8 > 15 || b>>8 > 15 {
		t.Errorf("the picture is not red: %d %d %d", r>>8, g>>8, b>>8)
	}

	ctx, cancel := context.WithCancel(ctx)
	if _, err := Export(ctx, p, Options{}, resolve, filepath.Join(dir, "cancelled.mp4"), false, func(Progress) { cancel() }); !IsCancelled(err) {
		t.Errorf("cancel: %v", err)
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if strings.Contains(f.Name(), "partial") || f.Name() == "cancelled.mp4" {
			t.Errorf("%s was left behind", f.Name())
		}
	}
}

func TestVerifyRefusesPlaylists(t *testing.T) {
	if _, err := media.Tool("ffprobe"); err != nil {
		t.Skip(err)
	}
	list := filepath.Join(t.TempDir(), "list.m3u8")
	os.WriteFile(list, []byte("#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2,\nother.ts\n#EXT-X-ENDLIST\n"), 0o600)
	if _, err := Verify(context.Background(), list); err == nil || !strings.Contains(strings.ToLower(err.Error()), "whitelist") {
		t.Errorf("a playlist was opened: %v", err)
	}
}

func TestEstimateCoversPeakRate(t *testing.T) {
	j := plan{Frames: 300, FPS: project.Rational{Num: 30, Den: 1}, VideoBitrate: 8_000_000, AudioBitrate: 192_000}
	// 10 s at 12 Mb/s peak plus 192 kb/s is 15.24 MB, plus 16 MiB for the container.
	if got, want := j.estimate(), uint64(15_240_000+16<<20); got != want {
		t.Fatalf("estimate %d, want %d", got, want)
	}
	huge := plan{Frames: 1 << 40, FPS: project.Rational{Num: 30, Den: 1}, VideoBitrate: 50_000_000}
	if err := room(t.TempDir(), huge); err == nil || !strings.Contains(err.Error(), "not enough disk space") {
		t.Fatalf("room = %v", err)
	}
}

func TestCleanPartialsKeepsFreshAndForeignFiles(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "film.mp4")
	old := filepath.Join(dir, ".film.ABCDEFGH.partial.mp4")
	fresh := filepath.Join(dir, ".film.IJKLMNOP.partial.mp4")
	foreign := filepath.Join(dir, ".film.notours.partial.mp4x")
	for _, f := range []string{old, fresh, foreign} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(old, past, past)
	_ = os.Chtimes(foreign, past, past)
	cleanPartials(out, ".mp4")
	for f, want := range map[string]bool{old: false, fresh: true, foreign: true} {
		if _, err := os.Stat(f); (err == nil) != want {
			t.Errorf("%s exists=%v, want %v", filepath.Base(f), err == nil, want)
		}
	}
}
