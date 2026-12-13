package edit

import (
	"slices"

	"pkv-ai-studio/internal/project"
)

type settingsParams struct {
	Width      *int              `json:"width,omitempty" jsonschema:"output width in pixels, even"`
	Height     *int              `json:"height,omitempty" jsonschema:"output height in pixels, even"`
	FPS        *project.Rational `json:"fps,omitempty" jsonschema:"frame rate as an exact ratio, for example 30000/1001"`
	SampleRate *int              `json:"sampleRate,omitempty" jsonschema:"audio sample rate in Hz"`
}

type importParams struct {
	ID   string `json:"id,omitempty" jsonschema:"asset ID to assign; generated when omitted"`
	Path string `json:"path" jsonschema:"media file, absolute or relative to the project file"`
}

type relinkParams struct {
	AssetID string `json:"assetId" jsonschema:"asset whose file changed location"`
	Path    string `json:"path" jsonschema:"new media file, absolute or relative to the project file"`
}

type assetRef struct {
	AssetID string `json:"assetId" jsonschema:"asset ID"`
}

type trackAddParams struct {
	ID    string            `json:"id,omitempty" jsonschema:"track ID to assign; generated when omitted"`
	Kind  project.TrackKind `json:"kind" jsonschema:"video, audio, text, caption or adjustment"`
	Name  string            `json:"name,omitempty" jsonschema:"display name"`
	Index *int              `json:"index,omitempty" jsonschema:"position in the track list; appended (topmost) when omitted"`
}

type trackUpdateParams struct {
	TrackID string  `json:"trackId" jsonschema:"track ID"`
	Name    *string `json:"name,omitempty" jsonschema:"display name"`
	Muted   *bool   `json:"muted,omitempty" jsonschema:"silence the track's audio"`
	Hidden  *bool   `json:"hidden,omitempty" jsonschema:"hide the track's video"`
	Locked  *bool   `json:"locked,omitempty" jsonschema:"reject edits to the track's clips"`
	Solo    *bool   `json:"solo,omitempty" jsonschema:"play only solo tracks"`
}

type trackMoveParams struct {
	TrackID string `json:"trackId" jsonschema:"track ID"`
	Index   int    `json:"index" jsonschema:"new position in the track list"`
}

type trackRef struct {
	TrackID string `json:"trackId" jsonschema:"track ID"`
}

func init() {
	define("settings.update", "Change the project's resolution, frame rate or sample rate.", func(s *state, p settingsParams) (any, error) {
		if p.Width != nil {
			s.Settings.Width = *p.Width
		}
		if p.Height != nil {
			s.Settings.Height = *p.Height
		}
		if p.FPS != nil {
			s.Settings.FPS = *p.FPS
		}
		if p.SampleRate != nil {
			s.Settings.SampleRate = *p.SampleRate
		}
		return s.Settings, nil
	})

	define("media.import", "Inspect a media file and add it to the project. The file itself is never changed.", func(s *state, p importParams) (any, error) {
		a, err := s.importFile(p.Path)
		if err != nil {
			return nil, err
		}
		a.ID = newID(p.ID, "asset")
		s.Assets = append(s.Assets, a)
		return a, nil
	})
	define("media.relink", "Point an asset at a different file, for example after media was moved.", func(s *state, p relinkParams) (any, error) {
		old := s.Asset(p.AssetID)
		if old == nil {
			return nil, fail(CodeNotFound, "asset %q does not exist", p.AssetID)
		}
		a, err := s.importFile(p.Path)
		if err != nil {
			return nil, err
		}
		a.ID = old.ID
		*old = a
		return a, nil
	})
	define("media.remove", "Remove an unused asset from the project. The file is not deleted.", func(s *state, p assetRef) (any, error) {
		for _, t := range s.Timeline.Tracks {
			for _, c := range t.Clips {
				if c.AssetID == p.AssetID {
					return nil, fail(CodeConflict, "asset %q is used by clip %q", p.AssetID, c.ID)
				}
			}
		}
		i := slices.IndexFunc(s.Assets, func(a project.Asset) bool { return a.ID == p.AssetID })
		if i < 0 {
			return nil, fail(CodeNotFound, "asset %q does not exist", p.AssetID)
		}
		s.Assets = slices.Delete(s.Assets, i, i+1)
		return nil, nil
	})

	define("track.add", "Add an empty track. Later tracks appear above earlier ones; adjustment tracks change everything below them.", func(s *state, p trackAddParams) (any, error) {
		t := project.Track{ID: newID(p.ID, "track"), Kind: p.Kind, Name: p.Name, Clips: []project.Clip{}}
		i := len(s.Timeline.Tracks)
		if p.Index != nil {
			if *p.Index < 0 || *p.Index > i {
				return nil, fail(CodeInvalid, "index %d is outside 0 to %d", *p.Index, i)
			}
			i = *p.Index
		}
		s.Timeline.Tracks = slices.Insert(s.Timeline.Tracks, i, t)
		return t, nil
	})
	define("track.update", "Rename a track or change its mute, hidden, locked or solo state.", func(s *state, p trackUpdateParams) (any, error) {
		i, err := s.trackIndex(p.TrackID)
		if err != nil {
			return nil, err
		}
		t := &s.Timeline.Tracks[i]
		if p.Name != nil {
			t.Name = *p.Name
		}
		for _, flag := range []struct{ dst, src *bool }{
			{&t.Muted, p.Muted}, {&t.Hidden, p.Hidden}, {&t.Locked, p.Locked}, {&t.Solo, p.Solo},
		} {
			if flag.src != nil {
				*flag.dst = *flag.src
			}
		}
		return t, nil
	})
	define("track.move", "Change a track's position in the stacking order.", func(s *state, p trackMoveParams) (any, error) {
		i, err := s.trackIndex(p.TrackID)
		if err != nil {
			return nil, err
		}
		if p.Index < 0 || p.Index >= len(s.Timeline.Tracks) {
			return nil, fail(CodeInvalid, "index %d is outside 0 to %d", p.Index, len(s.Timeline.Tracks)-1)
		}
		t := s.Timeline.Tracks[i]
		s.Timeline.Tracks = slices.Insert(slices.Delete(s.Timeline.Tracks, i, i+1), p.Index, t)
		return t, nil
	})
	define("track.delete", "Delete a track and its clips.", func(s *state, p trackRef) (any, error) {
		if _, err := s.editableTrack(p.TrackID); err != nil {
			return nil, err
		}
		s.Timeline.Tracks = slices.DeleteFunc(s.Timeline.Tracks, func(t project.Track) bool { return t.ID == p.TrackID })
		for i := range s.Timeline.Tracks {
			if a := s.Timeline.Tracks[i].Audio; a != nil && a.DuckUnder == p.TrackID {
				a.DuckUnder = ""
			}
		}
		return nil, nil
	})
}

func (s *state) trackIndex(id string) (int, error) {
	i := slices.IndexFunc(s.Timeline.Tracks, func(t project.Track) bool { return t.ID == id })
	if i < 0 {
		return 0, fail(CodeNotFound, "track %q does not exist", id)
	}
	return i, nil
}

func (s *state) editableTrack(id string) (*project.Track, error) {
	i, err := s.trackIndex(id)
	if err != nil {
		return nil, err
	}
	t := &s.Timeline.Tracks[i]
	if t.Locked {
		return nil, fail(CodeLocked, "track %q is locked", id)
	}
	return t, nil
}
