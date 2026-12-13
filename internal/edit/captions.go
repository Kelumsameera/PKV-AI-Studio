package edit

import (
	"os"
	"path/filepath"
	"strings"

	"pkv-ai-studio/internal/captions"
	"pkv-ai-studio/internal/project"
)

type captionsImportParams struct {
	Path     string `json:"path,omitempty" jsonschema:"SRT or VTT file, absolute or relative to the project; give this or content"`
	Content  string `json:"content,omitempty" jsonschema:"complete text of an SRT or VTT file"`
	TrackID  string `json:"trackId,omitempty" jsonschema:"caption track to fill; a new one is added when omitted"`
	OffsetUS int64  `json:"offsetUs,omitempty" jsonschema:"time added to every caption in microseconds"`
	Replace  bool   `json:"replace,omitempty" jsonschema:"remove the captions already on the track first"`
}

func init() {
	define("captions.import", "Add captions from an SRT or VTT file or its text. Cues that overlap end when the next one starts.", captionsImport)
}

func captionsImport(s *state, p captionsImportParams) (any, error) {
	if (p.Path == "") == (p.Content == "") {
		return nil, fail(CodeInvalid, "give either path or content")
	}
	if p.Path != "" {
		var err error
		if p.Content, err = s.captionFile(p.Path); err != nil {
			return nil, err
		}
	}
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

const maxCaptionBytes = 8 << 20

// captionFile reads only subtitle files, and only where the caller may read media.
func (s *state) captionFile(path string) (string, error) {
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".srt" && ext != ".vtt" {
		return "", fail(CodeInvalid, "captions need an .srt or .vtt file")
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.env.ProjectDir, path)
	}
	if s.env.CheckPath != nil {
		if err := s.env.CheckPath(path); err != nil {
			return "", fail(CodeMedia, "%v", err)
		}
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxCaptionBytes {
		return "", fail(CodeMedia, "the caption file is missing or too large")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fail(CodeMedia, "the caption file could not be read")
	}
	return string(data), nil
}
