package edit

import (
	"pkv-ai-studio/internal/captions"
	"pkv-ai-studio/internal/project"
)

type captionsImportParams struct {
	Content  string `json:"content" jsonschema:"complete text of an SRT or VTT file"`
	TrackID  string `json:"trackId,omitempty" jsonschema:"caption track to fill; a new one is added when omitted"`
	OffsetUS int64  `json:"offsetUs,omitempty" jsonschema:"time added to every caption in microseconds"`
	Replace  bool   `json:"replace,omitempty" jsonschema:"remove the captions already on the track first"`
}

func init() {
	define("captions.import", "Add captions from SRT or VTT text. Cues that overlap end when the next one starts.", captionsImport)
}

func captionsImport(s *state, p captionsImportParams) (any, error) {
	cues, err := captions.Parse(p.Content)
	if err != nil {
		return nil, fail(CodeInvalid, "%v", err)
	}
	if p.TrackID == "" {
		p.TrackID = newID("", "track")
		s.Timeline.Tracks = append(s.Timeline.Tracks, project.Track{ID: p.TrackID, Kind: project.TrackCaption, Name: "Captions"})
	}
	t, err := s.editableTrack(p.TrackID)
	if err != nil {
		return nil, err
	}
	if t.Kind != project.TrackCaption {
		return nil, fail(CodeInvalid, "track %q is not a caption track", t.ID)
	}
	if p.Replace {
		t.Clips = nil
	}
	added := 0
	for i, cue := range cues {
		start, end := cue.StartUS, cue.EndUS
		if i+1 < len(cues) {
			end = min(end, cues[i+1].StartUS)
		}
		if start += p.OffsetUS; start < 0 {
			start = 0
		}
		start, end = s.snap(t, start), s.snap(t, end+p.OffsetUS)
		if end <= start {
			continue // shorter than a frame, or moved before the start
		}
		if _, err := textAdd(s, textAddParams{TrackID: t.ID, Content: cue.Text, StartUS: start, DurationUS: new(end - start)}); err != nil {
			return nil, err
		}
		added++
	}
	if added == 0 {
		return nil, fail(CodeInvalid, "no caption would be visible at that offset")
	}
	return map[string]any{"trackId": t.ID, "added": added, "skipped": len(cues) - added}, nil
}
