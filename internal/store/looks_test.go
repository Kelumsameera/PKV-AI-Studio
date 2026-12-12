package store

import (
	"context"
	"errors"
	"testing"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

func TestLooksSurviveSplitTrimAndReload(t *testing.T) {
	path := setup(t)
	commit(t, path,
		op("track.add", `{"id":"t","kind":"text"}`),
		op("text.add", `{"id":"title","trackId":"t","content":"ශ්‍රී ලංකාව","size":14,"y":10}`),
		op("effect.apply", `{"clipId":"1","effect":"grain"}`),
		op("transition.add", `{"clipId":"1","type":"whip"}`),
		op("keyframe.add", `{"clipId":"1","property":"scale","atUs":4000000,"value":120}`),
		op("keyframe.add", `{"clipId":"1","property":"scale","atUs":0,"value":100,"ease":"linear"}`),
		op("clip.update", `{"clipId":"1","props":{"exposure":20,"opacity":100},"mask":"ellipse"}`),
		op("clip.split", `{"clipId":"1","atUs":1000000,"newId":"1b"}`),
		op("clip.trim", `{"clipId":"1b","edge":"start","toUs":2000000}`))
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	left, right := p.Timeline.Tracks[0].Clips[0], p.Timeline.Tracks[0].Clips[1]
	if left.Transition == nil || left.Transition.DurationUS != 600_000 || right.Transition != nil {
		t.Error("the transition should stay on the left part only")
	}
	if len(left.Props) != 1 || right.Props["exposure"] != 20 || right.Mask != "ellipse" || len(right.Effects) != 1 {
		t.Errorf("look was not kept: %+v", right)
	}
	want := []project.Keyframe{{AtUS: -2_000_000, Value: 100, Ease: "linear"}, {AtUS: 2_000_000, Value: 120}}
	if got := right.Keys["scale"]; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("keyframes = %+v, want %+v", got, want)
	}
	if title := p.Timeline.Tracks[1].Clips[0]; title.Text.Content != "ශ්‍රී ලංකාව" || title.Props["y"] != 10 {
		t.Errorf("title = %+v", title)
	}
	commit(t, path, op("clip.update", `{"clipId":"1","transition":{"type":"none","durationUs":0},"keys":{},"effects":[]}`))
	p, _ = Load(path)
	if c := p.Timeline.Tracks[0].Clips[0]; c.Transition != nil || len(c.Keys) != 0 || len(c.Effects) != 0 || len(c.Props) != 1 {
		t.Errorf("look was not cleared: %+v", c)
	}
}

func TestRejectsInvalidLooks(t *testing.T) {
	path := setup(t)
	commit(t, path, op("track.add", `{"id":"t","kind":"text"}`), op("track.add", `{"id":"adj","kind":"adjustment"}`))
	for _, o := range []edit.Operation{
		op("effect.apply", `{"clipId":"1","effect":"nope"}`),
		op("transition.add", `{"clipId":"1","type":"nope"}`),
		op("clip.update", `{"clipId":"1","props":{"opacity":101}}`),
		op("clip.update", `{"clipId":"1","props":{"nope":1}}`),
		op("clip.update", `{"clipId":"1","keys":{"scale":[{"atUs":5,"value":1},{"atUs":5,"value":2}]}}`),
		op("clip.update", `{"clipId":"1","text":{"content":"x","size":9,"weight":600,"color":"#ffffff","align":"center","animation":"none"}}`),
		op("text.add", `{"trackId":"v","content":"x","startUs":60000000}`),
		op("text.add", `{"trackId":"t","content":"x","color":"red"}`),
		op("clip.add", `{"trackId":"t","assetId":"a"}`),
		op("clip.insert", `{"trackId":"v","clip":{"id":"z","startUs":60000000,"sourceStartUs":0,"durationUs":1000000}}`),
		op("clip.insert", `{"trackId":"adj","clip":{"id":"1","startUs":0,"sourceStartUs":0,"durationUs":1000000}}`),
	} {
		_, err := Edit(context.Background(), path, env, Request{Operations: []edit.Operation{o}})
		var e *edit.Error
		if !errors.As(err, &e) {
			t.Errorf("%s %s: got %v, want an edit error", o.Op, o.Params, err)
		}
	}
	commit(t, path,
		op("clip.insert", `{"trackId":"adj","clip":{"id":"g","startUs":0,"sourceStartUs":0,"durationUs":3000000,"effects":["vignette"]}}`),
		op("clip.trim", `{"clipId":"g","edge":"start","toUs":1000000}`),
		op("clip.split", `{"clipId":"g","atUs":2000000}`),
		op("clip.move", `{"clipId":"g","startUs":0}`),
		op("clip.delete", `{"clipId":"g","ripple":true}`))
}
