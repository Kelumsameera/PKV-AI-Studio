package edit

import (
	"slices"

	"pkv-ai-studio/internal/project"
)

type clipRampParams struct {
	ClipID string              `json:"clipId" jsonschema:"video or audio clip"`
	Preset string              `json:"preset,omitempty" jsonschema:"fast-slow, slow-fast, hero, bullet, accelerate, decelerate or pulse; none removes the ramp"`
	Points []project.RampPoint `json:"points,omitempty" jsonschema:"custom curve instead of a preset"`
}

type clipReverseParams struct {
	ClipID  string `json:"clipId" jsonschema:"video or audio clip"`
	Forward bool   `json:"forward,omitempty" jsonschema:"play forwards again"`
}

type clipFreezeParams struct {
	ClipID     string `json:"clipId" jsonschema:"video clip"`
	AtUS       int64  `json:"atUs" jsonschema:"timeline position of the frame to hold, in microseconds"`
	DurationUS int64  `json:"durationUs,omitempty" jsonschema:"how long to hold it; 2 seconds when omitted"`
	NewID      string `json:"newId,omitempty" jsonschema:"ID for the still clip; generated when omitted"`
}

func init() {
	define("clip.ramp", "Vary the speed inside a clip. The average stays at the clip's speed, so its duration and source range do not change.", clipRamp)
	define("clip.reverse", "Play a clip backwards.", clipReverse)
	define("clip.freeze", "Hold one frame of a video clip. The clip is cut there and everything after it on the track moves later.", clipFreeze)
}

// timedClip finds a clip that plays video or sound.
func (s *state) timedClip(id string) (*project.Track, *project.Clip, error) {
	t, c, err := s.editableClip(id)
	if err != nil {
		return nil, nil, err
	}
	if a := s.Asset(c.AssetID); a == nil || a.Kind == project.KindImage {
		return nil, nil, fail(CodeInvalid, "clip %q is not video or audio, so it has no speed", c.ID)
	}
	if c.Freeze {
		return nil, nil, fail(CodeInvalid, "clip %q is a still frame, so it has no speed", c.ID)
	}
	return t, c, nil
}

func clipRamp(s *state, p clipRampParams) (any, error) {
	_, c, err := s.timedClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	switch {
	case (p.Preset != "") == (len(p.Points) > 0):
		return nil, fail(CodeInvalid, "give either a preset or points")
	case p.Preset == "none":
		c.Ramp = nil
	case p.Preset != "":
		for _, r := range project.Ramps {
			if r.ID == p.Preset {
				c.Ramp = slices.Clone(r.Points)
				return c, nil
			}
		}
		return nil, fail(CodeInvalid, "unknown speed ramp %q", p.Preset)
	default:
		c.Ramp = p.Points
	}
	return c, nil
}

func clipReverse(s *state, p clipReverseParams) (any, error) {
	_, c, err := s.timedClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	c.Reverse = !p.Forward
	return c, nil
}

func clipFreeze(s *state, p clipFreezeParams) (any, error) {
	t, c, err := s.timedClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	if t.Kind != project.TrackVideo {
		return nil, fail(CodeInvalid, "only video clips can hold a frame")
	}
	at := s.snap(t, p.AtUS)
	if at < c.StartUS || at >= c.EndUS() {
		return nil, fail(CodeInvalid, "position %d is not inside clip %q (%d to %d)", at, c.ID, c.StartUS, c.EndUS())
	}
	still := *c
	still.ID = newID(p.NewID, "clip")
	if still.ID == c.ID {
		return nil, fail(CodeConflict, "duplicate clip ID %q", c.ID)
	}
	still.SourceStartUS = c.SourceTimeUS(at - c.StartUS)
	still.Freeze, still.Reverse, still.Speed, still.Ramp, still.Transition = true, false, nil, nil, nil
	// The still keeps the look of that moment.
	still.Props, still.Keys = lookAt(*c, at-c.StartUS), nil
	duration := p.DurationUS
	if duration == 0 {
		duration = 2_000_000
	}
	still.StartUS = at
	if err := s.setEnd(t, &still, at+duration); err != nil {
		return nil, err
	}
	if at > c.StartUS {
		if _, err := clipSplit(s, clipSplitParams{ClipID: c.ID, AtUS: at}); err != nil {
			return nil, err
		}
	} else if c.Transition != nil { // the still now leads
		still.Transition, c.Transition = c.Transition, nil
	}
	if err := s.ripple(t, at, still.DurationUS, ""); err != nil {
		return nil, err
	}
	t.Clips = append(t.Clips, still)
	return settle(t, still.ID)
}

func lookAt(c project.Clip, us int64) map[string]float64 {
	props := map[string]float64{}
	for name, v := range c.Props {
		props[name] = v
	}
	for name := range c.Keys {
		props[name] = c.ValueAt(name, us)
	}
	return withoutDefaults(props)
}
