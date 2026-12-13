package edit

import (
	"cmp"
	"slices"

	"pkv-ai-studio/internal/project"
)

const defaultImageUS = 5_000_000

type clipAddParams struct {
	ID            string `json:"id,omitempty" jsonschema:"clip ID to assign; generated when omitted"`
	TrackID       string `json:"trackId" jsonschema:"destination track"`
	AssetID       string `json:"assetId" jsonschema:"imported asset"`
	StartUS       *int64 `json:"startUs,omitempty" jsonschema:"timeline start in microseconds; end of track when omitted"`
	SourceStartUS int64  `json:"sourceStartUs,omitempty" jsonschema:"in point in the source media in microseconds"`
	DurationUS    *int64 `json:"durationUs,omitempty" jsonschema:"timeline duration in microseconds; the rest of the source when omitted"`
}

type clipMoveParams struct {
	ClipID  string `json:"clipId" jsonschema:"clip ID"`
	StartUS *int64 `json:"startUs,omitempty" jsonschema:"new timeline start in microseconds"`
	TrackID string `json:"trackId,omitempty" jsonschema:"new track"`
}

type clipTrimParams struct {
	ClipID string `json:"clipId" jsonschema:"clip ID"`
	Edge   string `json:"edge" jsonschema:"start or end"`
	ToUS   int64  `json:"toUs" jsonschema:"new timeline position of that edge in microseconds"`
	Ripple bool   `json:"ripple,omitempty" jsonschema:"shift later clips on the track to follow the change"`
}

type clipSplitParams struct {
	ClipID string `json:"clipId" jsonschema:"clip ID; the left part keeps it"`
	AtUS   int64  `json:"atUs" jsonschema:"timeline position of the cut in microseconds"`
	NewID  string `json:"newId,omitempty" jsonschema:"ID for the right part; generated when omitted"`
}

type clipSlipParams struct {
	ClipID        string `json:"clipId" jsonschema:"clip ID"`
	SourceStartUS int64  `json:"sourceStartUs" jsonschema:"new in point in the source media in microseconds"`
}

type clipSpeedParams struct {
	ClipID string           `json:"clipId" jsonschema:"clip ID"`
	Speed  project.Rational `json:"speed" jsonschema:"source time per timeline time: 2/1 is twice as fast, 1/2 is slow motion"`
	Ripple bool             `json:"ripple,omitempty" jsonschema:"shift later clips on the track to follow the change"`
}

type clipDeleteParams struct {
	ClipID string `json:"clipId" jsonschema:"clip ID"`
	Ripple bool   `json:"ripple,omitempty" jsonschema:"close the gap left by the clip"`
}

func init() {
	define("clip.add", "Place part of an asset on a track. Edges on video tracks snap to frames.", clipAdd)
	define("clip.move", "Move a clip in time, to another track, or both.", clipMove)
	define("clip.trim", "Move one edge of a clip, revealing or hiding source media.", clipTrim)
	define("clip.split", "Cut a clip in two at a timeline position.", clipSplit)
	define("clip.slip", "Change which part of the source a clip shows, without moving the clip.", clipSlip)
	define("clip.speed", "Set constant playback speed. The same source range plays, so the duration changes.", clipSpeed)
	define("clip.delete", "Remove a clip, optionally closing the gap.", clipDelete)
}

func (s *state) editableClip(id string) (*project.Track, *project.Clip, error) {
	for i := range s.Timeline.Tracks {
		t := &s.Timeline.Tracks[i]
		for j := range t.Clips {
			if t.Clips[j].ID == id {
				if t.Locked {
					return nil, nil, fail(CodeLocked, "track %q is locked", t.ID)
				}
				return t, &t.Clips[j], nil
			}
		}
	}
	return nil, nil, fail(CodeNotFound, "clip %q does not exist", id)
}

// snap rounds a position to a frame on video tracks; audio stays exact.
func (s *state) snap(t *project.Track, us int64) int64 {
	if t.Kind == project.TrackAudio || us < 0 {
		return us
	}
	return s.Settings.SnapUS(us)
}

// setEnd sets a clip's end to the snapped position. Media rarely ends exactly on
// a frame, so an end that snapping pushed past the source drops to the frame before.
func (s *state) setEnd(t *project.Track, c *project.Clip, end int64) error {
	requested := *c
	requested.DurationUS = end - c.StartUS
	if requested.DurationUS <= 0 {
		return fail(CodeInvalid, "clip %q would have no duration", c.ID)
	}
	a := s.Asset(c.AssetID)
	c.DurationUS = s.snap(t, end) - c.StartUS
	if a.TimeBounded() && t.Kind == project.TrackVideo && c.DurationUS > 0 &&
		c.SourceEndUS() > a.DurationUS && requested.SourceEndUS() <= a.DurationUS {
		c.DurationUS = s.Settings.FrameTimeUS(s.Settings.FrameAt(end)) - c.StartUS
	}
	if c.DurationUS <= 0 {
		return fail(CodeInvalid, "clip %q would be shorter than one frame", c.ID)
	}
	return nil
}

// settle orders a track's clips and rejects any overlap with the changed clip.
// Overlaps already present in files from older versions are left alone.
func settle(t *project.Track, id string) (any, error) {
	slices.SortStableFunc(t.Clips, func(a, b project.Clip) int { return cmp.Compare(a.StartUS, b.StartUS) })
	i := slices.IndexFunc(t.Clips, func(c project.Clip) bool { return c.ID == id })
	c := &t.Clips[i]
	for _, o := range t.Clips {
		if o.ID != id && o.StartUS < c.EndUS() && c.StartUS < o.EndUS() {
			return nil, fail(CodeConflict, "clip %q would overlap clip %q on track %q", id, o.ID, t.ID)
		}
	}
	return c, nil
}

// ripple shifts every clip starting at or after from by delta.
func (s *state) ripple(t *project.Track, from, delta int64, except string) error {
	for i := range t.Clips {
		c := &t.Clips[i]
		if c.ID == except || c.StartUS < from {
			continue
		}
		// Snapping both edges keeps clips frame-aligned at fractional rates.
		start, end := s.snap(t, c.StartUS+delta), s.snap(t, c.EndUS()+delta)
		if start < 0 {
			return fail(CodeInvalid, "clip %q would start before zero", c.ID)
		}
		old := c.DurationUS
		c.StartUS, c.DurationUS = start, end-start
		// A one-microsecond rounding gain must not read past the source.
		if a := s.Asset(c.AssetID); a.TimeBounded() && c.SourceEndUS() > a.DurationUS {
			c.DurationUS = old
		}
	}
	return nil
}

func clipAdd(s *state, p clipAddParams) (any, error) {
	t, err := s.editableTrack(p.TrackID)
	if err != nil {
		return nil, err
	}
	a := s.Asset(p.AssetID)
	if a == nil {
		return nil, fail(CodeNotFound, "asset %q does not exist", p.AssetID)
	}
	c := project.Clip{ID: newID(p.ID, "clip"), AssetID: a.ID, SourceStartUS: p.SourceStartUS}
	for _, other := range t.Clips {
		if other.ID == c.ID {
			return nil, fail(CodeConflict, "duplicate clip ID %q", c.ID)
		}
		c.StartUS = max(c.StartUS, other.EndUS())
	}
	if p.StartUS != nil {
		c.StartUS = s.snap(t, *p.StartUS)
	}
	duration := int64(defaultImageUS)
	switch {
	case p.DurationUS != nil:
		duration = *p.DurationUS
	case a.Kind == project.KindOffline:
		return nil, fail(CodeInvalid, "durationUs is required because asset %q is offline", a.ID)
	case a.TimeBounded():
		duration = a.DurationUS - p.SourceStartUS
	}
	if err := s.setEnd(t, &c, c.StartUS+duration); err != nil {
		return nil, err
	}
	t.Clips = append(t.Clips, c)
	return settle(t, c.ID)
}

func clipMove(s *state, p clipMoveParams) (any, error) {
	if p.StartUS == nil && p.TrackID == "" {
		return nil, fail(CodeInvalid, "startUs or trackId is required")
	}
	from, found, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	to, c := from, *found
	if p.TrackID != "" {
		if to, err = s.editableTrack(p.TrackID); err != nil {
			return nil, err
		}
	}
	duration := c.DurationUS
	if p.StartUS != nil {
		c.StartUS = *p.StartUS
	}
	c.StartUS = s.snap(to, c.StartUS)
	if err := s.setEnd(to, &c, c.StartUS+duration); err != nil {
		return nil, err
	}
	from.Clips = slices.DeleteFunc(from.Clips, func(o project.Clip) bool { return o.ID == c.ID })
	to.Clips = append(to.Clips, c)
	return settle(to, c.ID)
}

func clipTrim(s *state, p clipTrimParams) (any, error) {
	t, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	oldStart, oldEnd := c.StartUS, c.EndUS()
	switch p.Edge {
	case "end":
		played := c.SourceOffsetUS(c.DurationUS)
		if c.Reverse {
			// Revealing more of a reversed clip takes source from before its in point.
			to := s.snap(t, p.ToUS)
			c.DurationUS = to - c.StartUS
			if c.DurationUS <= 0 {
				return nil, fail(CodeInvalid, "clip %q would have no duration", c.ID)
			}
			if c.SourceStartUS += played - c.SourceOffsetUS(c.DurationUS); c.SourceStartUS < 0 {
				return nil, fail(CodeInvalid, "clip %q has no more source media", c.ID)
			}
		} else if err := s.setEnd(t, c, p.ToUS); err != nil {
			return nil, err
		}
	case "start":
		to := s.snap(t, p.ToUS)
		if to < 0 || to >= oldEnd {
			return nil, fail(CodeInvalid, "the start of clip %q must be between 0 and %d", c.ID, oldEnd-1)
		}
		switch {
		case c.Reverse: // the start of a reversed clip is the end of its source
		case to >= oldStart:
			c.SourceStartUS += c.SourceOffsetUS(to - oldStart)
		default:
			c.SourceStartUS -= c.SourceOffsetUS(oldStart - to)
		}
		if a := s.Asset(c.AssetID); a == nil {
			c.SourceStartUS = 0
		} else if c.SourceStartUS < 0 {
			if a.Kind != project.KindImage {
				return nil, fail(CodeInvalid, "clip %q has no more source media before its start", c.ID)
			}
			c.SourceStartUS = 0
		}
		c.Keys = shiftKeys(c.Keys, oldStart-to)
		c.StartUS, c.DurationUS = to, oldEnd-to
	default:
		return nil, fail(CodeInvalid, "edge must be start or end")
	}
	if p.Ripple {
		if p.Edge == "start" {
			// The clip keeps its position and everything after it follows.
			duration := c.DurationUS
			c.StartUS = oldStart
			if err := s.setEnd(t, c, oldStart+duration); err != nil {
				return nil, err
			}
		}
		if err := s.ripple(t, oldEnd, c.EndUS()-oldEnd, c.ID); err != nil {
			return nil, err
		}
	}
	return settle(t, p.ClipID)
}

func clipSplit(s *state, p clipSplitParams) (any, error) {
	t, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	at := s.snap(t, p.AtUS)
	if at <= c.StartUS || at >= c.EndUS() {
		return nil, fail(CodeInvalid, "position %d is not inside clip %q (%d to %d)", at, c.ID, c.StartUS, c.EndUS())
	}
	left, right := c.CutAt(at - c.StartUS)
	right.ID = newID(p.NewID, "clip")
	if right.ID == c.ID {
		return nil, fail(CodeConflict, "duplicate clip ID %q", c.ID)
	}
	right.Keys = shiftKeys(c.Keys, c.StartUS-at)
	right.Transition = nil
	*c = left
	t.Clips = append(t.Clips, right)
	return settle(t, right.ID)
}

func clipSlip(s *state, p clipSlipParams) (any, error) {
	_, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	c.SourceStartUS = p.SourceStartUS
	return c, nil
}

func clipSpeed(s *state, p clipSpeedParams) (any, error) {
	if !p.Speed.ValidSpeed() {
		return nil, fail(CodeInvalid, "speed must be between 1/100 and 100")
	}
	t, c, err := s.timedClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	oldEnd := c.EndUS()
	source := c.SourceOffsetUS(c.DurationUS)
	c.Speed = &p.Speed
	if p.Speed.Num == p.Speed.Den {
		c.Speed = nil
	}
	if err := s.setEnd(t, c, c.StartUS+c.TimelineSpanUS(source)); err != nil {
		return nil, err
	}
	if p.Ripple {
		if err := s.ripple(t, oldEnd, c.EndUS()-oldEnd, c.ID); err != nil {
			return nil, err
		}
	}
	return settle(t, p.ClipID)
}

func clipDelete(s *state, p clipDeleteParams) (any, error) {
	t, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	end, duration := c.EndUS(), c.DurationUS
	t.Clips = slices.DeleteFunc(t.Clips, func(o project.Clip) bool { return o.ID == p.ClipID })
	if p.Ripple {
		return nil, s.ripple(t, end, -duration, "")
	}
	return nil, nil
}
