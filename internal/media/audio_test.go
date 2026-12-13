package media

import (
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func generate(t *testing.T, filter string) string {
	t.Helper()
	ffmpeg, err := Tool("ffmpeg")
	if err != nil {
		t.Skip(err)
	}
	path := filepath.Join(t.TempDir(), "sound.wav")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", filter, path).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return path
}

func TestFindBeats(t *testing.T) {
	// A 100 BPM click: a short decaying burst every 0.6 s, starting at 0.3 s.
	path := generate(t, `aevalsrc=0.8*sin(2*PI*180*t)*exp(-40*mod(t+0.3\,0.6))+0.02*(random(0)-0.5):s=44100:d=20`)
	b, err := FindBeats(t.Context(), path, Span{})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(b.BPM-100) > 1 || len(b.TimesUS) < 30 {
		t.Fatalf("got %v BPM and %d beats", b.BPM, len(b.TimesUS))
	}
	for _, us := range b.TimesUS[1:] {
		if off := math.Abs(math.Remainder(float64(us)/1e6-0.3, 0.6)); off > 0.03 {
			t.Errorf("beat at %d is %.0f ms off", us, off*1000)
		}
	}
}

func TestNoBeatInNoise(t *testing.T) {
	if b, err := FindBeats(t.Context(), generate(t, "sine=f=300:d=20"), Span{}); err == nil {
		t.Errorf("found %v BPM in a steady tone", b.BPM)
	}
}

func TestMeasureLoudness(t *testing.T) {
	// EBU Tech 3341: a stereo 1 kHz sine at -23 dBFS reads -23 LUFS.
	path := generate(t, "aevalsrc=0.0708*sin(2*PI*1000*t)|0.0708*sin(2*PI*1000*t):s=48000:d=10")
	l, err := MeasureLoudness(t.Context(), path, Span{StartUS: 1_000_000, DurationUS: 5_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(l.LUFS+23) > 0.3 || math.Abs(l.PeakDB+23) > 0.3 {
		t.Errorf("got %+v", l)
	}
	if _, err := MeasureLoudness(t.Context(), generate(t, "anullsrc=d=3"), Span{}); err == nil {
		t.Error("silence has no loudness")
	}
}
