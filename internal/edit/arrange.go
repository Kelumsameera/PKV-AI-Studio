package edit

import (
	"cmp"
	"maps"
	"math"
	"path/filepath"
	"slices"

	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
)

type clipShiftParams struct {
	ClipIDs []string `json:"clipIds" jsonschema:"clips to move together"`
	DeltaUS int64    `json:"deltaUs" jsonschema:"how far to move them in microseconds; negative is earlier"`
}

type clipGroupParams struct {
	ClipIDs []string `json:"clipIds" jsonschema:"clips to group"`
}

type clipOnlyParams struct {
	ClipID string `json:"clipId" jsonschema:"clip ID"`
}

type clipDetachParams struct {
	ClipID  string `json:"clipId" jsonschema:"video clip whose sound to extract"`
	TrackID string `json:"trackId,omitempty" jsonschema:"audio track to place it on; a free one is found or added when omitted"`
	NewID   string `json:"newId,omitempty" jsonschema:"ID for the audio clip; generated when omitted"`
}

type clipNormalizeParams struct {
	ClipID string   `json:"clipId" jsonschema:"clip ID"`
	LUFS   *float64 `json:"lufs,omitempty" jsonschema:"loudness to reach, from -40 to -5; -16 when omitted"`
}

type trackAudioParams struct {
	TrackID   string   `json:"trackId" jsonschema:"track ID"`
	GainDB    *float64 `json:"gainDb,omitempty" jsonschema:"track volume in dB, -24 to 24"`
	LowDB     *float64 `json:"lowDb,omitempty" jsonschema:"bass below about 120 Hz in dB, -24 to 24"`
	MidDB     *float64 `json:"midDb,omitempty" jsonschema:"middle around 1 kHz in dB, -24 to 24"`
	HighDB    *float64 `json:"highDb,omitempty" jsonschema:"treble above about 8 kHz in dB, -24 to 24"`
	Compress  *float64 `json:"compress,omitempty" jsonschema:"evens out loud and quiet parts, 0 to 100"`
	DuckUnder *string  `json:"duckUnder,omitempty" jsonschema:"track, usually the voice, that lowers this one while it sounds; empty to stop"`
	DuckDB    *float64 `json:"duckDb,omitempty" jsonschema:"how much to lower it in dB, 0 to 60; 12 is a good start"`
}

type markerAddParams struct {
	ID     string `json:"id,omitempty" jsonschema:"marker ID to assign; generated when omitted"`
	TimeUS int64  `json:"timeUs" jsonschema:"timeline position in microseconds"`
	Label  string `json:"label,omitempty" jsonschema:"short name"`
}

type markerDeleteParams struct {
	MarkerIDs []string `json:"markerIds,omitempty" jsonschema:"markers to delete; all of them when omitted"`
}

type markerBeatsParams struct {
	ClipID string `json:"clipId" jsonschema:"clip with music at constant speed"`
	Every  int    `json:"every,omitempty" jsonschema:"mark every n-th beat, such as 4 for each bar; every beat when omitted"`
}

type lookApplyParams struct {
	ClipID string `json:"clipId" jsonschema:"clip on a video, text or adjustment track"`
	Look   string `json:"look" jsonschema:"ID of a look from the catalog"`
}

func init() {
	define("look.apply", "Apply a ready-made look: effects, color and keyframes that stay editable.", lookApply)
	define("clip.shift", "Move several clips by the same amount, keeping their tracks and distances.", clipShift)
	define("clip.group", "Group clips so they are selected and moved together.", func(s *state, p clipGroupParams) (any, error) {
		if len(p.ClipIDs) < 2 {
			return nil, fail(CodeInvalid, "a group needs at least two clips")
		}
		id := newID("", "group")
		for _, c := range p.ClipIDs {
			_, clip, err := s.editableClip(c)
			if err != nil {
				return nil, err
			}
			clip.Group = id
		}
		return map[string]string{"group": id}, nil
	})
	define("clip.ungroup", "Release every clip in the group that a clip belongs to.", func(s *state, p clipOnlyParams) (any, error) {
		_, clip, err := s.editableClip(p.ClipID)
		if err != nil {
			return nil, err
		}
		group := clip.Group
		if group == "" {
			return nil, fail(CodeInvalid, "clip %q is not in a group", p.ClipID)
		}
		for i := range s.Timeline.Tracks {
			for j := range s.Timeline.Tracks[i].Clips {
				if c := &s.Timeline.Tracks[i].Clips[j]; c.Group == group {
					c.Group = ""
				}
			}
		}
		return nil, nil
	})
	define("clip.detach", "Extract a video clip's sound to an audio track and silence the video clip.", clipDetach)
	define("clip.normalize", "Measure a clip's loudness and set its volume to reach a target without clipping.", clipNormalize)
	define("track.audio", "Set a track's volume, equaliser, compression and automatic ducking under another track. Omitted values stay as they are.", trackAudio)
	define("marker.add", "Mark a place on the timeline.", func(s *state, p markerAddParams) (any, error) {
		m := project.Marker{ID: newID(p.ID, "marker"), TimeUS: p.TimeUS, Label: p.Label}
		s.addMarkers(m)
		return m, nil
	})
	define("marker.delete", "Delete markers.", func(s *state, p markerDeleteParams) (any, error) {
		before := len(s.Timeline.Markers)
		s.Timeline.Markers = slices.DeleteFunc(s.Timeline.Markers, func(m project.Marker) bool {
			return len(p.MarkerIDs) == 0 || slices.Contains(p.MarkerIDs, m.ID)
		})
		if len(p.MarkerIDs) > before-len(s.Timeline.Markers) {
			return nil, fail(CodeNotFound, "one of the markers does not exist")
		}
		return nil, nil
	})
	define("marker.beats", "Find the beat in a music clip and mark it on the timeline.", markerBeats)
}

func lookApply(s *state, p lookApplyParams) (any, error) {
	track, clip, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(project.Presets, func(l project.Preset) bool { return l.ID == p.Look })
	if i < 0 {
		return nil, fail(CodeInvalid, "unknown look %q", p.Look)
	}
	look := project.Presets[i]
	video, adjustment := track.Kind == project.TrackVideo, track.Kind == project.TrackAdjustment
	switch {
	case track.Kind == project.TrackAudio:
		return nil, fail(CodeInvalid, "a look needs a clip with a picture")
	case len(look.Effects)+len(look.Props) > 0 && !video && !adjustment:
		return nil, fail(CodeInvalid, "%s uses effects, which need a video or adjustment clip", look.Name)
	}
	if adjustment {
		for _, name := range []string{"x", "y", "scale", "rotation", "opacity"} {
			if look.Keys[name] != nil {
				return nil, fail(CodeInvalid, "%s moves the picture, which needs a video or text clip", look.Name)
			}
		}
	}
	for _, e := range look.Effects {
		if !slices.Contains(clip.Effects, e) {
			clip.Effects = append(clip.Effects, e)
		}
	}
	if clip.Props == nil {
		clip.Props = map[string]float64{}
	}
	maps.Copy(clip.Props, look.Props)
	if clip.Keys == nil {
		clip.Keys = map[string][]project.Keyframe{}
	}
	maps.Copy(clip.Keys, look.KeysFor(clip.DurationUS))
	return clip, nil
}

func (s *state) addMarkers(m ...project.Marker) {
	s.Timeline.Markers = append(s.Timeline.Markers, m...)
	slices.SortStableFunc(s.Timeline.Markers, func(a, b project.Marker) int { return cmp.Compare(a.TimeUS, b.TimeUS) })
}

func clipShift(s *state, p clipShiftParams) (any, error) {
	if len(p.ClipIDs) == 0 {
		return nil, fail(CodeInvalid, "no clips were given")
	}
	moved := map[string]bool{}
	for _, id := range p.ClipIDs {
		t, c, err := s.editableClip(id)
		if err != nil {
			return nil, err
		}
		if moved[id] {
			return nil, fail(CodeInvalid, "clip %q is listed twice", id)
		}
		moved[id] = true
		duration := c.DurationUS
		if c.StartUS = s.snap(t, c.StartUS+p.DeltaUS); c.StartUS < 0 {
			return nil, fail(CodeInvalid, "clip %q would start before zero", id)
		}
		if err := s.setEnd(t, c, c.StartUS+duration); err != nil {
			return nil, err
		}
	}
	// Check for overlaps only once everything has moved.
	for i := range s.Timeline.Tracks {
		t := &s.Timeline.Tracks[i]
		for _, c := range slices.Clone(t.Clips) {
			if moved[c.ID] {
				if _, err := settle(t, c.ID); err != nil {
					return nil, err
				}
			}
		}
	}
	return nil, nil
}

func clipDetach(s *state, p clipDetachParams) (any, error) {
	t, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	if a := s.Asset(c.AssetID); t.Kind != project.TrackVideo || a == nil || !a.HasAudio || c.Freeze {
		return nil, fail(CodeInvalid, "clip %q has no sound to extract", c.ID)
	}
	sound := project.Clip{ID: newID(p.NewID, "clip"), AssetID: c.AssetID, Name: c.Name, StartUS: c.StartUS, SourceStartUS: c.SourceStartUS,
		DurationUS: c.DurationUS, Speed: c.Speed, Ramp: slices.Clone(c.Ramp), Reverse: c.Reverse}
	for _, name := range []string{"volume", "fadeInUs", "fadeOutUs"} {
		if v, ok := c.Props[name]; ok {
			if sound.Props == nil {
				sound.Props = map[string]float64{}
			}
			sound.Props[name] = v
		}
	}
	if keys := c.Keys["volume"]; keys != nil {
		sound.Keys = map[string][]project.Keyframe{"volume": slices.Clone(keys)}
		delete(c.Keys, "volume")
	}
	if c.Props == nil {
		c.Props = map[string]float64{}
	}
	c.Props["volume"] = 0

	i := -1
	if p.TrackID != "" {
		if i, err = s.trackIndex(p.TrackID); err != nil {
			return nil, err
		}
		if s.Timeline.Tracks[i].Kind != project.TrackAudio {
			return nil, fail(CodeInvalid, "track %q is not an audio track", p.TrackID)
		}
		if s.Timeline.Tracks[i].Locked {
			return nil, fail(CodeLocked, "track %q is locked", p.TrackID)
		}
	} else {
		i = slices.IndexFunc(s.Timeline.Tracks, func(t project.Track) bool {
			return t.Kind == project.TrackAudio && !t.Locked && !slices.ContainsFunc(t.Clips, func(o project.Clip) bool {
				return o.StartUS < sound.EndUS() && sound.StartUS < o.EndUS()
			})
		})
		if i < 0 {
			i = 0
			s.Timeline.Tracks = slices.Insert(s.Timeline.Tracks, 0, project.Track{ID: newID("", "track"), Kind: project.TrackAudio, Name: "Extracted audio"})
		}
	}
	to := &s.Timeline.Tracks[i]
	to.Clips = append(to.Clips, sound)
	return settle(to, sound.ID)
}

// soundFile is the readable path of a clip's media.
func (s *state) soundFile(c *project.Clip) (string, error) {
	a := s.Asset(c.AssetID)
	if a == nil || !a.HasAudio || a.Path == "" || c.Freeze {
		return "", fail(CodeInvalid, "clip %q has no sound", c.ID)
	}
	path := filepath.FromSlash(a.Path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.env.ProjectDir, path)
	}
	path = filepath.Clean(path)
	if s.env.CheckPath != nil {
		if err := s.env.CheckPath(path); err != nil {
			return "", fail(CodeMedia, "%v", err)
		}
	}
	return path, nil
}

func clipNormalize(s *state, p clipNormalizeParams) (any, error) {
	_, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	target := -16.0
	if p.LUFS != nil {
		target = *p.LUFS
	}
	if !(target >= -40 && target <= -5) {
		return nil, fail(CodeInvalid, "the loudness must be between -40 and -5 LUFS")
	}
	if len(c.Keys["volume"]) > 0 {
		return nil, fail(CodeInvalid, "clip %q has volume keyframes; remove them first", c.ID)
	}
	path, err := s.soundFile(c)
	if err != nil {
		return nil, err
	}
	l, err := media.MeasureLoudness(s, path, media.Span{StartUS: c.SourceStartUS, DurationUS: c.SourceOffsetUS(c.DurationUS)})
	if err != nil {
		return nil, fail(CodeMedia, "%v", err)
	}
	gain := min(target-l.LUFS, -1-l.PeakDB)
	volume := math.Round(min(project.Properties["volume"].Max, 100*math.Pow(10, gain/20))*10) / 10
	if c.Props == nil {
		c.Props = map[string]float64{}
	}
	c.Props["volume"] = volume
	return map[string]any{"measured": l, "gainDb": math.Round(gain*10) / 10, "volume": volume}, nil
}

func trackAudio(s *state, p trackAudioParams) (any, error) {
	i, err := s.trackIndex(p.TrackID)
	if err != nil {
		return nil, err
	}
	t := &s.Timeline.Tracks[i]
	if !t.Kind.HoldsMedia() {
		return nil, fail(CodeInvalid, "track %q has no sound", t.ID)
	}
	var a project.AudioSettings
	if t.Audio != nil {
		a = *t.Audio
	}
	for _, v := range []struct{ dst, src *float64 }{{&a.GainDB, p.GainDB}, {&a.LowDB, p.LowDB}, {&a.MidDB, p.MidDB}, {&a.HighDB, p.HighDB}, {&a.Compress, p.Compress}, {&a.DuckDB, p.DuckDB}} {
		if v.src != nil {
			*v.dst = *v.src
		}
	}
	if p.DuckUnder != nil {
		a.DuckUnder = *p.DuckUnder
		if a.DuckUnder != "" && a.DuckDB == 0 && p.DuckDB == nil {
			a.DuckDB = 12
		}
	}
	t.Audio = &a
	if a == (project.AudioSettings{}) {
		t.Audio = nil
	}
	return t, nil
}

func markerBeats(s *state, p markerBeatsParams) (any, error) {
	_, c, err := s.editableClip(p.ClipID)
	if err != nil {
		return nil, err
	}
	if p.Every < 0 || p.Every > 64 {
		return nil, fail(CodeInvalid, "every must be between 1 and 64")
	}
	if len(c.Ramp) > 0 || c.Reverse {
		return nil, fail(CodeInvalid, "beats need a clip that plays forward at constant speed")
	}
	path, err := s.soundFile(c)
	if err != nil {
		return nil, err
	}
	b, err := media.FindBeats(s, path, media.Span{StartUS: c.SourceStartUS, DurationUS: c.SourceOffsetUS(c.DurationUS)})
	if err != nil {
		return nil, fail(CodeMedia, "%v", err)
	}
	var marks []project.Marker
	for i, at := range b.TimesUS {
		if us := c.StartUS + c.TimelineSpanUS(at-c.SourceStartUS); i%max(1, p.Every) == 0 && us < c.EndUS() {
			marks = append(marks, project.Marker{ID: newID("", "marker"), TimeUS: us, Label: "Beat"})
		}
	}
	s.addMarkers(marks...)
	return map[string]any{"bpm": b.BPM, "confidence": math.Round(b.Confidence*100) / 100, "markers": marks}, nil
}
