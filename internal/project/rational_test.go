package project

import "testing"

func TestFrameTimesDoNotDrift(t *testing.T) {
	for _, fps := range []Rational{{30, 1}, {24, 1}, {30000, 1001}, {24000, 1001}, {60000, 1001}} {
		s := Settings{FPS: fps}
		for _, n := range []int64{0, 1, 2, 3, 29, 30, 1799, 107892, 10_000_000} {
			us := s.FrameTimeUS(n)
			if got := s.FrameAt(us); got != n {
				t.Errorf("fps %s: FrameAt(FrameTimeUS(%d)) = %d", fps, n, got)
			}
			if n > 0 && s.FrameAt(us-1) != n-1 {
				t.Errorf("fps %s: the microsecond before frame %d is frame %d", fps, n, s.FrameAt(us-1))
			}
			if s.SnapUS(us+5) != us {
				t.Errorf("fps %s: frame %d does not snap", fps, n)
			}
		}
	}
	if got := (Settings{FPS: Rational{30000, 1001}}).FrameTimeUS(30000); got != 1_001_000_000 {
		t.Errorf("30000 NTSC frames = %d us", got)
	}
}

func TestParseRational(t *testing.T) {
	for in, want := range map[string]Rational{"30": {30, 1}, "30000/1001": {30000, 1001}, "0.5": {1, 2}, "1.25": {5, 4}} {
		if got, err := ParseRational(in); err != nil || got != want {
			t.Errorf("%q = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "0", "-1", "1/0", "x", "1/2/3", "0.0000001"} {
		if got, err := ParseRational(in); err == nil {
			t.Errorf("%q accepted as %v", in, got)
		}
	}
}
