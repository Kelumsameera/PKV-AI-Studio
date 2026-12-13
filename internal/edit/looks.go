package edit

import (
	"cmp"
	"maps"
	"slices"

	"pkv-ai-studio/internal/project"
)

type clipInsertParams struct {
	TrackID string       `json:"trackId" jsonschema:"destination track"`
	Clip    project.Clip `json:"clip" jsonschema:"complete clip; its ID is generated when empty"`
}

type clipUpdateParams struct {
	ClipID     string                        `json:"clipId" jsonschema:"clip ID"`
	Name       *string                       `json:"name,omitempty" jsonschema:"display name"`
	Props      map[string]float64            `json:"props,omitempty" jsonschema:"property values to change, such as opacity, scale or exposure; others are kept"`
	Keys       map[string][]project.Keyframe `json:"keys,omitempty" jsonschema:"all keyframes by property; replaces every existing keyframe"`
	Mask       *string                       `json:"mask,omitempty" jsonschema:"none, ellipse, rectangle or split"`
	Effects    []string                      `json:"effects,omitempty" jsonschema:"effect IDs in order; replaces the existing list"`
	Transition *project.Transition           `json:"transition,omitempty" jsonschema:"transition at the clip start; type none removes it"`
	Text       *project.Text                 `json:"text,omitempty" jsonschema:"complete text and style of a text clip"`
}

type textAddParams struct {
	ID         string   `json:"id,omitempty" jsonschema:"clip ID to assign; generated when omitted"`
	TrackID    string   `json:"trackId" jsonschema:"text or caption track"`
	Content    string   `json:"content" jsonschema:"text to show; any script, including Sinhala"`
	StartUS    int64    `json:"startUs,omitempty" jsonschema:"timeline start in microseconds"`
	DurationUS *int64   `json:"durationUs,omitempty" jsonschema:"duration in microseconds; 4 seconds when omitted"`
	Size       *float64 `json:"size,omitempty" jsonschema:"size in percent of the frame height"`
	Weight     *int     `json:"weight,omitempty" jsonschema:"font weight from 100 to 900"`
	Spacing    *float64 `json:"letterSpacing,omitempty" jsonschema:"space between letters in em, such as 0.3 for a cinematic title"`
	Color      string   `json:"color,omitempty" jsonschema:"color as #rrggbb"`
	Align      string   `json:"align,omitempty" jsonschema:"left, center or right"`
	Background bool     `json:"background,omitempty" jsonschema:"draw a dark box behind the text"`
	Animation  string   `json:"animation,omitempty" jsonschema:"none, fade, rise, typewriter or tracking"`
	X          *float64 `json:"x,omitempty" jsonschema:"horizontal offset from the center in percent of the width"`
	Y          *float64 `json:"y,omitempty" jsonschema:"vertical offset from the center in percent of the height"`
}

type effectParams struct {
	ClipID string `json:"clipId" jsonschema:"clip on a video or adjustment track"`
	Effect string `json:"effect" jsonschema:"effect ID"`
}

type effectApplyParams struct {
	ClipID string   `json:"clipId" jsonschema:"clip on a video or adjustment track"`
	Effect string   `json:"effect" jsonschema:"effect ID"`
	Amount *float64 `json:"amount,omitempty" jsonschema:"strength from 0 to 300 percent of the normal look; animate it with keyframes on the property fx plus the capitalised effect ID, such as fxBlur"`
}

type transitionAddParams struct {
	ClipID     string `json:"clipId" jsonschema:"clip that the transition leads into"`
	Type       string `json:"type" jsonschema:"transition ID"`
	DurationUS int64  `json:"durationUs,omitempty" jsonschema:"duration in microseconds; 0.6 seconds when omitted"`
}

type clipRef struct {
	ClipID string `json:"clipId" jsonschema:"clip ID"`
}

type keyframeAddParams struct {
	ClipID   string  `json:"clipId" jsonschema:"clip ID"`
	Property string  `json:"property" jsonschema:"property to animate, such as scale, x, opacity or volume"`
	AtUS     int64   `json:"atUs" jsonschema:"time from the clip start in microseconds"`
	Value    float64 `json:"value" jsonschema:"value at that time"`
	Ease     string  `json:"ease,omitempty" jsonschema:"linear, hold, in, out or cubic-bezier(x1,y1,x2,y2); ease in and out when omitted"`
}

type keyframeRemoveParams struct {
	ClipID   string `json:"clipId" jsonschema:"clip ID"`
	Property string `json:"property" jsonschema:"animated property"`
	AtUS     *int64 `json:"atUs,omitempty" jsonschema:"exact keyframe time; all keyframes of the property when omitted"`
}

func init() {
	define("clip.insert", "Place a complete clip, including its look, on a track. Use it for adjustment clips and copies.", clipInsert)
	define("clip.update", "Change a clip's look, sound, keyframes, effects, transition or text in one step.", clipUpdate)
	define("text.add", "Add a title to a text track or a caption to a caption track.", textAdd)
	define("effect.apply", "Add an effect to a clip, or change the strength of one it has.", func(s *state, p effectApplyParams) (any, error) {
		_, c, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(c.Effects, p.Effect) {
			c.Effects = append(c.Effects, p.Effect)
		}
		if p.Amount != nil {
			name := project.EffectAmount(p.Effect)
			if name == "" {
				return nil, fail(CodeInvalid, "effect %q has no strength", p.Effect)
			}
			props := maps.Clone(c.Props)
			if props == nil {
				props = map[string]float64{}
			}
			props[name] = *p.Amount
			c.Props = withoutDefaults(props)
		}
		return c, nil
	})
	define("effect.remove", "Remove an effect from a clip.", func(s *state, p effectParams) (any, error) {
		_, c, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(c.Effects, p.Effect) {
			return nil, fail(CodeNotFound, "clip %q does not use effect %q", c.ID, p.Effect)
		}
		c.Effects = slices.DeleteFunc(c.Effects, func(e string) bool { return e == p.Effect })
		return c, nil
	})
	define("transition.add", "Set the transition that leads into a clip.", func(s *state, p transitionAddParams) (any, error) {
		_, c, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		c.Transition = &project.Transition{Type: p.Type, DurationUS: cmp.Or(p.DurationUS, 600_000)}
		return c, nil
	})
	define("transition.remove", "Remove the transition that leads into a clip.", func(s *state, p clipRef) (any, error) {
		_, c, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		c.Transition = nil
		return c, nil
	})
	define("keyframe.add", "Set a property's value at a time. A keyframe already at that time is replaced.", func(s *state, p keyframeAddParams) (any, error) {
		_, c, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		keys := slices.DeleteFunc(c.Keys[p.Property], func(k project.Keyframe) bool { return k.AtUS == p.AtUS })
		keys = append(keys, project.Keyframe{AtUS: p.AtUS, Value: p.Value, Ease: p.Ease})
		slices.SortFunc(keys, func(a, b project.Keyframe) int { return cmp.Compare(a.AtUS, b.AtUS) })
		if c.Keys == nil {
			c.Keys = map[string][]project.Keyframe{}
		}
		c.Keys[p.Property] = keys
		return c, nil
	})
	define("keyframe.remove", "Remove one keyframe, or all keyframes of a property.", func(s *state, p keyframeRemoveParams) (any, error) {
		_, c, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		old := c.Keys[p.Property]
		keys := slices.DeleteFunc(slices.Clone(old), func(k project.Keyframe) bool { return p.AtUS == nil || k.AtUS == *p.AtUS })
		if len(keys) == len(old) {
			return nil, fail(CodeNotFound, "clip %q has no such %s keyframe", c.ID, p.Property)
		}
		if len(keys) == 0 {
			delete(c.Keys, p.Property)
		} else {
			c.Keys[p.Property] = keys
		}
		return c, nil
	})
}

func clipInsert(s *state, p clipInsertParams) (any, error) {
	t, err := s.editableTrack(p.TrackID)
	if err != nil {
		return nil, err
	}
	c := p.Clip
	c.ID = newID(c.ID, "clip")
	if slices.ContainsFunc(t.Clips, func(o project.Clip) bool { return o.ID == c.ID }) {
		return nil, fail(CodeConflict, "duplicate clip ID %q", c.ID)
	}
	if c.AssetID != "" && s.Asset(c.AssetID) == nil {
		return nil, fail(CodeNotFound, "asset %q does not exist", c.AssetID)
	}
	if !c.SpeedRatio().ValidSpeed() {
		return nil, fail(CodeInvalid, "speed must be between 1/100 and 100")
	}
	if c.Mask == "none" {
		c.Mask = ""
	}
	c.Props = withoutDefaults(c.Props)
	end := c.EndUS()
	c.StartUS = s.snap(t, c.StartUS)
	if err := s.setEnd(t, &c, end); err != nil {
		return nil, err
	}
	t.Clips = append(t.Clips, c)
	return settle(t, c.ID)
}

func clipUpdate(s *state, p clipUpdateParams) (any, error) {
	_, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	if p.Name != nil {
		c.Name = *p.Name
	}
	if p.Props != nil {
		props := maps.Clone(c.Props)
		if props == nil {
			props = map[string]float64{}
		}
		maps.Copy(props, p.Props)
		c.Props = withoutDefaults(props)
	}
	if p.Keys != nil {
		c.Keys = p.Keys
	}
	if p.Mask != nil {
		if c.Mask = *p.Mask; c.Mask == "none" {
			c.Mask = ""
		}
	}
	if p.Effects != nil {
		c.Effects = p.Effects
	}
	if p.Transition != nil {
		if c.Transition = p.Transition; c.Transition.Type == "none" {
			c.Transition = nil
		}
	}
	if p.Text != nil {
		c.Text = p.Text
	}
	return c, nil
}

func textAdd(s *state, p textAddParams) (any, error) {
	text := project.DefaultText(p.Content)
	props := map[string]float64{}
	// Captions sit near the bottom of the frame in a smaller size.
	if i, err := s.trackIndex(p.TrackID); err == nil && s.Timeline.Tracks[i].Kind == project.TrackCaption {
		text.Size, text.Weight, text.Background = 4.6, 500, true
		props["y"] = 39
	}
	if p.Size != nil {
		text.Size = *p.Size
	}
	if p.Spacing != nil {
		text.LetterSpacing = *p.Spacing
	}
	if p.Weight != nil {
		text.Weight = *p.Weight
	}
	if p.X != nil {
		props["x"] = *p.X
	}
	if p.Y != nil {
		props["y"] = *p.Y
	}
	text.Color = cmp.Or(p.Color, text.Color)
	text.Align = cmp.Or(p.Align, text.Align)
	text.Animation = cmp.Or(p.Animation, text.Animation)
	text.Background = text.Background || p.Background
	duration := int64(4_000_000)
	if p.DurationUS != nil {
		duration = *p.DurationUS
	}
	return clipInsert(s, clipInsertParams{TrackID: p.TrackID, Clip: project.Clip{
		ID: p.ID, StartUS: p.StartUS, DurationUS: duration, Text: &text, Props: props,
	}})
}

// withoutDefaults drops values that say nothing. Unknown names stay, so that
// validation reports them.
func withoutDefaults(props map[string]float64) map[string]float64 {
	out := maps.Clone(props)
	maps.DeleteFunc(out, func(name string, v float64) bool {
		p, ok := project.Properties[name]
		return ok && p.Default == v
	})
	return out
}

// shiftKeys keeps keyframes at the same moments when a clip's start moves.
func shiftKeys(keys map[string][]project.Keyframe, by int64) map[string][]project.Keyframe {
	if keys == nil {
		return nil
	}
	out := make(map[string][]project.Keyframe, len(keys))
	for name, list := range keys {
		out[name] = slices.Clone(list)
		for i := range out[name] {
			out[name][i].AtUS += by
		}
	}
	return out
}
