package store

import (
	"context"
	"errors"
	"math"
	"testing"

	"pkv-ai-studio/internal/captions"
	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

func clips(t *testing.T, path string, track int) []project.Clip {
	t.Helper()
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return p.Timeline.Tracks[track].Clips
}

func TestCuttingKeepsWhatPlays(t *testing.T) {
	for _, setupOps := range [][]edit.Operation{
		{op("clip.speed", `{"clipId":"1","speed":{"num":3,"den":2}}`)},
		{op("clip.ramp", `{"clipId":"1","preset":"hero"}`)},
		{op("clip.reverse", `{"clipId":"1"}`)},
		{op("clip.ramp", `{"clipId":"1","preset":"fast-slow"}`), op("clip.reverse", `{"clipId":"1"}`)},
	} {
		path := setup(t)
		commit(t, path, setupOps...)
		whole := clips(t, path, 0)[0]
		commit(t, path, op("clip.split", `{"clipId":"1","atUs":1500000,"newId":"1b"}`), op("clip.split", `{"clipId":"1b","atUs":2100000,"newId":"1c"}`))
		for _, part := range clips(t, path, 0)[:3] {
			for at := int64(0); at < part.DurationUS; at += 100_000 {
				want, got := whole.SourceTimeUS(part.StartUS+at), part.SourceTimeUS(at)
				if math.Abs(float64(want-got)) > 3 {
					t.Errorf("%v: %s at %d plays %d, want %d", setupOps[0].Op, part.ID, at, got, want)
				}
			}
		}
	}
}

func TestTrimsReversedClips(t *testing.T) {
	path := setup(t)
	commit(t, path, op("clip.slip", `{"clipId":"1","sourceStartUs":1000000}`), op("clip.reverse", `{"clipId":"1"}`))
	before := clips(t, path, 0)[0]
	commit(t, path, op("clip.trim", `{"clipId":"1","edge":"start","toUs":1000000}`), op("clip.trim", `{"clipId":"1","edge":"end","toUs":3000000}`))
	after := clips(t, path, 0)[0]
	for at := int64(1_000_000); at < 3_000_000; at += 250_000 {
		if want, got := before.SourceTimeUS(at), after.SourceTimeUS(at-after.StartUS); want != got {
			t.Errorf("at %d plays %d, want %d", at, got, want)
		}
	}
}

func TestFreeze(t *testing.T) {
	path := setup(t)
	commit(t, path,
		op("clip.update", `{"clipId":"1","keys":{"scale":[{"atUs":0,"value":100,"ease":"cubic-bezier(0,0,1,1)"},{"atUs":4000000,"value":200}]}}`),
		op("clip.freeze", `{"clipId":"1","atUs":1000000,"durationUs":500000,"newId":"still"}`))
	got := clips(t, path, 0)
	still := got[1]
	if len(got) != 4 || still.ID != "still" || still.StartUS != 1_000_000 || still.DurationUS != 500_000 || still.SourceTimeUS(400_000) != 1_000_000 {
		t.Fatalf("timeline = %+v", got)
	}
	if got[2].StartUS != 1_500_000 || got[2].SourceStartUS != 1_000_000 || got[3].StartUS != 4_500_000 {
		t.Errorf("later clips did not follow: %+v", got[2:])
	}
	if math.Abs(still.Props["scale"]-125) > 0.01 || len(still.Keys) != 0 {
		t.Errorf("the still should keep the look of its moment: %+v", still)
	}
	commit(t, path, op("clip.trim", `{"clipId":"still","edge":"end","toUs":1200000}`), op("clip.split", `{"clipId":"still","atUs":1100000}`))
}

func TestRejectsInvalidTiming(t *testing.T) {
	path := setup(t)
	commit(t, path, op("clip.freeze", `{"clipId":"1","atUs":0,"newId":"still"}`))
	for _, o := range []edit.Operation{
		op("clip.ramp", `{"clipId":"1","preset":"nope"}`), op("clip.ramp", `{"clipId":"1"}`),
		op("clip.ramp", `{"clipId":"1","points":[{"at":0,"speed":1}]}`),
		op("clip.ramp", `{"clipId":"1","points":[{"at":0.5,"speed":1},{"at":0.5,"speed":2}]}`),
		op("clip.ramp", `{"clipId":"1","points":[{"at":0,"speed":0},{"at":1,"speed":2}]}`),
		op("clip.speed", `{"clipId":"still","speed":{"num":2,"den":1}}`), op("clip.reverse", `{"clipId":"still"}`),
		op("clip.freeze", `{"clipId":"1","atUs":90000000}`),
		op("keyframe.add", `{"clipId":"1","property":"scale","atUs":0,"value":1,"ease":"cubic-bezier(2,0,1,1)"}`),
		op("keyframe.add", `{"clipId":"1","property":"scale","atUs":0,"value":1,"ease":"cubic-bezier(0,0,1)"}`),
		op("effect.apply", `{"clipId":"1","effect":"mirror","amount":50}`), op("effect.apply", `{"clipId":"1","effect":"blur","amount":301}`),
		op("captions.import", `{"content":"hello"}`), op("captions.import", `{"trackId":"v","content":"00:01.000 --> 00:02.000\nx"}`),
	} {
		var e *edit.Error
		if _, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{o}}); !errors.As(err, &e) {
			t.Errorf("%s %s: got %v, want an edit error", o.Op, o.Params, err)
		}
	}
}

func TestCaptions(t *testing.T) {
	path := setup(t)
	commit(t, path,
		op("captions.import", `{"content":"1\n00:00:01,000 --> 00:00:03,000\nශ්‍රී ලංකාව\n\n2\n00:00:02,000 --> 00:00:04,000\nsecond\n","offsetUs":500000}`),
		op("effect.apply", `{"clipId":"1","effect":"blur","amount":40}`))
	p, _ := Load(path)
	cues := captions.FromProject(p)
	want := []captions.Cue{{StartUS: 1_500_000, EndUS: 2_500_000, Text: "ශ්‍රී ලංකාව"}, {StartUS: 2_500_000, EndUS: 4_500_000, Text: "second"}}
	if len(cues) != 2 || cues[0] != want[0] || cues[1] != want[1] {
		t.Errorf("captions = %+v", cues)
	}
	if c := p.Timeline.Tracks[0].Clips[0]; c.Props["fxBlur"] != 40 || c.Effects[0] != "blur" {
		t.Errorf("effect = %+v", c)
	}
}
