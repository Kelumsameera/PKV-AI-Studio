package media

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAnalyzeFindsTheCutAndTheSound(t *testing.T) {
	ffmpeg, err := Tool("ffmpeg")
	if err != nil {
		t.Skip(err)
	}
	file := filepath.Join(t.TempDir(), "cut.mp4")
	// Two seconds of black, then two of white, with a tone.
	run(t, ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=black:s=160x90:r=25:d=2", "-f", "lavfi", "-i", "color=white:s=160x90:r=25:d=2",
		"-f", "lavfi", "-i", "sine=f=440:d=4", "-filter_complex", "[0][1]concat=n=2:v=1[v]", "-map", "[v]", "-map", "2", "-c:v", "mpeg4", "-c:a", "aac", file)
	a, err := Analyze(t.Context(), file, Span{}, true, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.CutsUS) != 1 || a.CutsUS[0] < 1_800_000 || a.CutsUS[0] > 2_200_000 {
		t.Errorf("cuts %v, want one near 2 s", a.CutsUS)
	}
	if a.Brightness < 40 || a.Brightness > 60 || a.MeanDB < -40 || a.PeakDB > 0 || a.Frames < 40 {
		t.Errorf("unexpected %+v", a)
	}
	_ = os.Remove(file)
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
