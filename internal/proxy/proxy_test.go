package proxy

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
)

func TestProxyKeepsTimingAndIsReused(t *testing.T) {
	ffmpeg, err := media.Tool("ffmpeg")
	if err != nil {
		t.Skip(err)
	}
	src := filepath.Join(t.TempDir(), "big.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=1080x1920:r=30000/1001:d=2", "-c:v", "mpeg4", "-q:v", "5", src).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	a, err := media.Probe(t.Context(), src)
	if err != nil {
		t.Fatal(err)
	}
	a.ID = "a"
	c := New(filepath.Join(t.TempDir(), "proxies"))
	defer c.Close()
	find := func(project.Asset) (string, error) { return src, nil }
	if got := c.States([]project.Asset{a}, false, find); len(got) != 0 {
		t.Fatalf("a proxy was made without being asked for: %v", got)
	}
	for began := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		s := c.States([]project.Asset{a}, true, find)
		if len(s) == 1 && s[0].State == "ready" {
			break
		}
		if len(s) != 1 || s[0].State == "failed" || time.Since(began) > time.Minute {
			t.Fatalf("got %+v", s)
		}
	}
	p, err := media.Probe(t.Context(), c.File(a))
	if err != nil {
		t.Fatal(err)
	}
	if p.Width != 540 || p.Height != 960 || *p.FPS != *a.FPS || p.DurationUS-a.DurationUS > 40_000 || a.DurationUS-p.DurationUS > 40_000 {
		t.Errorf("got %+v from %+v", p, a)
	}
	a.Fingerprint = "changed"
	if c.File(a) != "" {
		t.Error("a changed source kept its old proxy")
	}
	if left, _ := os.ReadDir(c.dir); len(left) != 1 {
		t.Errorf("left %v", left)
	}
}
