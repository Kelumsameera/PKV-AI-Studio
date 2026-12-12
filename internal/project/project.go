// Package project defines the versioned project document shared by every
// interface (CLI, MCP, desktop) and by the render engine.
package project

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

const CurrentVersion = 2

type Project struct {
	SchemaVersion int    `json:"schemaVersion"`
	Name          string `json:"name"`
	// Revision increases by one on every committed edit, including undo and redo.
	Revision int64     `json:"revision"`
	Settings Settings  `json:"settings"`
	Assets   []Asset   `json:"assets"`
	Timeline *Timeline `json:"timeline,omitempty"`
}

type Settings struct {
	Width      int      `json:"width"`
	Height     int      `json:"height"`
	FPS        Rational `json:"fps"`
	SampleRate int      `json:"sampleRate"`
}

type AssetKind string

const (
	KindVideo AssetKind = "video"
	KindAudio AssetKind = "audio"
	KindImage AssetKind = "image"
	// KindOffline marks an asset whose media is not known yet, such as those
	// referenced by version 1 projects, which had no asset table.
	KindOffline AssetKind = "offline"
)

// Asset describes source media. Source files are never modified.
type Asset struct {
	ID   string    `json:"id"`
	Kind AssetKind `json:"kind"`
	// Path uses forward slashes; relative paths are relative to the project file.
	Path        string    `json:"path,omitempty"`
	DurationUS  int64     `json:"durationUs,omitempty"`
	Width       int       `json:"width,omitempty"`
	Height      int       `json:"height,omitempty"`
	FPS         *Rational `json:"fps,omitempty"`
	HasAudio    bool      `json:"hasAudio,omitempty"`
	SizeBytes   int64     `json:"sizeBytes,omitempty"`
	Fingerprint string    `json:"fingerprint,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{Width: 1920, Height: 1080, FPS: Rational{30, 1}, SampleRate: 48000}
}

func New(name string) Project {
	return Project{
		SchemaVersion: CurrentVersion, Name: name, Settings: DefaultSettings(),
		Assets: []Asset{}, Timeline: &Timeline{Tracks: []Track{}},
	}
}

func (p Project) Asset(id string) *Asset {
	for i := range p.Assets {
		if p.Assets[i].ID == id {
			return &p.Assets[i]
		}
	}
	return nil
}

func (p Project) Validate() error {
	if p.SchemaVersion != CurrentVersion {
		return fmt.Errorf("unsupported project schema version %d", p.SchemaVersion)
	}
	if strings.TrimSpace(p.Name) == "" {
		return fmt.Errorf("project name is required")
	}
	if p.Revision < 0 {
		return fmt.Errorf("revision must not be negative")
	}
	if err := p.Settings.validate(); err != nil {
		return err
	}
	assets := make(map[string]struct{})
	for _, a := range p.Assets {
		if err := registerID(assets, a.ID, "asset"); err != nil {
			return err
		}
		switch a.Kind {
		case KindVideo, KindAudio, KindImage:
			if a.Path == "" {
				return fmt.Errorf("asset %q requires a path", a.ID)
			}
		case KindOffline:
		default:
			return fmt.Errorf("asset %q has unknown kind %q", a.ID, a.Kind)
		}
		if a.DurationUS < 0 || a.DurationUS > maxTimestampUS {
			return fmt.Errorf("asset %q has an invalid duration", a.ID)
		}
	}
	if p.Timeline != nil {
		return p.Timeline.validate(p)
	}
	return nil
}

func (s Settings) validate() error {
	// Even dimensions are required by 4:2:0 video formats.
	if s.Width < 16 || s.Height < 16 || s.Width > 8192 || s.Height > 8192 || s.Width%2 != 0 || s.Height%2 != 0 {
		return fmt.Errorf("resolution %dx%d must be even and between 16 and 8192", s.Width, s.Height)
	}
	if !s.FPS.within(1, 240) {
		return fmt.Errorf("frame rate %s must be between 1 and 240", s.FPS)
	}
	if s.SampleRate < 8000 || s.SampleRate > 192000 {
		return fmt.Errorf("sample rate %d must be between 8000 and 192000", s.SampleRate)
	}
	return nil
}

// Decode reads any supported schema version and returns a current-version project.
func Decode(r io.Reader) (Project, error) {
	var raw json.RawMessage
	decoder := json.NewDecoder(r)
	if err := decoder.Decode(&raw); err != nil {
		return Project{}, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return Project{}, fmt.Errorf("expected one JSON document")
		}
		return Project{}, err
	}
	var header struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return Project{}, err
	}
	var p Project
	var err error
	switch header.SchemaVersion {
	case 1:
		p, err = migrateV1(raw)
	case CurrentVersion:
		// Reject unknown fields: saving would silently discard them.
		strict := json.NewDecoder(bytes.NewReader(raw))
		strict.DisallowUnknownFields()
		err = strict.Decode(&p)
	default:
		err = fmt.Errorf("unsupported project schema version %d", header.SchemaVersion)
	}
	if err != nil {
		return Project{}, err
	}
	p.normalize()
	return p, p.Validate()
}

func (p *Project) normalize() {
	if p.Assets == nil {
		p.Assets = []Asset{}
	}
	if p.Timeline == nil {
		p.Timeline = &Timeline{}
	}
	if p.Timeline.Tracks == nil {
		p.Timeline.Tracks = []Track{}
	}
	for i := range p.Timeline.Tracks {
		if p.Timeline.Tracks[i].Clips == nil {
			p.Timeline.Tracks[i].Clips = []Clip{}
		}
	}
}

// Version 1 had neither an asset table nor track kinds. Its tracks become video
// tracks and each referenced asset becomes an offline asset awaiting a relink.
func migrateV1(raw []byte) (Project, error) {
	var old struct {
		Name     string    `json:"name"`
		Timeline *Timeline `json:"timeline"`
	}
	if err := json.Unmarshal(raw, &old); err != nil {
		return Project{}, err
	}
	p := New(old.Name)
	if old.Timeline == nil {
		return p, nil
	}
	p.Timeline = old.Timeline
	for i := range p.Timeline.Tracks {
		t := &p.Timeline.Tracks[i]
		t.Kind = TrackVideo
		for _, c := range t.Clips {
			if strings.TrimSpace(c.AssetID) != "" && p.Asset(c.AssetID) == nil {
				p.Assets = append(p.Assets, Asset{ID: c.AssetID, Kind: KindOffline})
			}
		}
	}
	return p, nil
}

// Clone returns a deep copy.
func (p Project) Clone() (Project, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return Project{}, err
	}
	var c Project
	err = json.Unmarshal(data, &c)
	return c, err
}
