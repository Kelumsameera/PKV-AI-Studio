package project

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// Timeline positions are integer microseconds. Track order is preserved; later
// video tracks are composited above earlier ones.
type Timeline struct {
	Tracks []Track `json:"tracks"`
	// Markers are in time order.
	Markers []Marker `json:"markers,omitempty"`
}

// Marker is a named place on the timeline, such as a beat.
type Marker struct {
	ID     string `json:"id"`
	TimeUS int64  `json:"timeUs"`
	Label  string `json:"label,omitempty"`
}

const (
	maxMarkers    = 10_000
	maxLabelBytes = 200
)

// AudioSettings shape the sound of a whole track. A zero field changes nothing.
type AudioSettings struct {
	GainDB float64 `json:"gainDb,omitempty"`
	// Low, Mid and High are equaliser bands around 120 Hz, 1 kHz and 8 kHz, in dB.
	LowDB  float64 `json:"lowDb,omitempty"`
	MidDB  float64 `json:"midDb,omitempty"`
	HighDB float64 `json:"highDb,omitempty"`
	// Compress evens out loud and quiet parts, from 0 to 100.
	Compress float64 `json:"compress,omitempty"`
	// DuckUnder names the track whose sound lowers this one by DuckDB.
	DuckUnder string  `json:"duckUnder,omitempty"`
	DuckDB    float64 `json:"duckDb,omitempty"`
}

func (a AudioSettings) validate() error {
	for _, v := range []struct {
		name     string
		v, limit float64
	}{{"gain", a.GainDB, 24}, {"low band", a.LowDB, 24}, {"mid band", a.MidDB, 24}, {"high band", a.HighDB, 24}} {
		if !(math.Abs(v.v) <= v.limit) {
			return fmt.Errorf("the %s must be between -%g and %g dB", v.name, v.limit, v.limit)
		}
	}
	if !(a.Compress >= 0 && a.Compress <= 100) {
		return fmt.Errorf("compression must be between 0 and 100")
	}
	if !(a.DuckDB >= 0 && a.DuckDB <= 60) {
		return fmt.Errorf("ducking must be between 0 and 60 dB")
	}
	return nil
}

type TrackKind string

const (
	TrackVideo TrackKind = "video"
	TrackAudio TrackKind = "audio"
	// Text and caption tracks hold text clips; captions are kept apart so they can
	// be exported as subtitles.
	TrackText    TrackKind = "text"
	TrackCaption TrackKind = "caption"
	// Adjustment clips change everything below them.
	TrackAdjustment TrackKind = "adjustment"
)

// HoldsMedia reports whether clips on this kind of track show an asset.
func (k TrackKind) HoldsMedia() bool { return k == TrackVideo || k == TrackAudio }

type Track struct {
	ID     string         `json:"id"`
	Kind   TrackKind      `json:"kind"`
	Name   string         `json:"name,omitempty"`
	Muted  bool           `json:"muted,omitempty"`
	Hidden bool           `json:"hidden,omitempty"`
	Locked bool           `json:"locked,omitempty"`
	Solo   bool           `json:"solo,omitempty"`
	Audio  *AudioSettings `json:"audio,omitempty"`
	Clips  []Clip         `json:"clips"`
}

// A clip occupies the half-open interval [StartUS, StartUS + DurationUS).
type Clip struct {
	ID string `json:"id"`
	// AssetID is empty on text, caption and adjustment tracks.
	AssetID string `json:"assetId,omitempty"`
	Name    string `json:"name,omitempty"`
	// Clips with the same group are selected and moved together.
	Group         string `json:"group,omitempty"`
	StartUS       int64  `json:"startUs"`
	SourceStartUS int64  `json:"sourceStartUs"`
	DurationUS    int64  `json:"durationUs"`
	// Speed is source time per timeline time; absent means 1/1.
	Speed *Rational `json:"speed,omitempty"`
	// Ramp varies the speed around that average.
	Ramp    []RampPoint `json:"ramp,omitempty"`
	Reverse bool        `json:"reverse,omitempty"`
	// Freeze holds the frame at SourceStartUS for the whole clip.
	Freeze bool `json:"freeze,omitempty"`
	// Props holds only values that differ from Properties defaults. A property
	// with keyframes ignores its Props value.
	Props map[string]float64    `json:"props,omitempty"`
	Keys  map[string][]Keyframe `json:"keys,omitempty"`
	Mask  string                `json:"mask,omitempty"`
	// Effects are applied in order.
	Effects []string `json:"effects,omitempty"`
	// Transition plays at the start of the clip, over the end of the one before it.
	Transition *Transition `json:"transition,omitempty"`
	Text       *Text       `json:"text,omitempty"`
}

// Keep serialized timestamps exact in JavaScript as well as Go.
const maxTimestampUS = 1<<53 - 1

func (c Clip) EndUS() int64 { return c.StartUS + c.DurationUS }

func (c Clip) SpeedRatio() Rational {
	if c.Speed == nil {
		return Rational{1, 1}
	}
	return *c.Speed
}

// SourceOffsetUS converts an offset from the clip start into source time.
func (c Clip) SourceOffsetUS(us int64) int64 {
	if c.Freeze {
		return 0
	}
	s := c.SpeedRatio()
	return mulDiv(us, s.Num, s.Den, 0)
}

// TimelineSpanUS is the timeline duration covered by a length of source media.
func (c Clip) TimelineSpanUS(sourceUS int64) int64 {
	s := c.SpeedRatio()
	return mulDiv(sourceUS, s.Den, s.Num, 0)
}

func (c Clip) SourceEndUS() int64 { return c.SourceStartUS + c.SourceOffsetUS(c.DurationUS) }

func (t Timeline) validate(p Project) error {
	tracks := make(map[string]struct{})
	if len(t.Markers) > maxMarkers {
		return fmt.Errorf("a project can have at most %d markers", maxMarkers)
	}
	markers := make(map[string]struct{})
	for i, m := range t.Markers {
		if err := registerID(markers, m.ID, "marker"); err != nil {
			return err
		}
		if m.TimeUS < 0 || m.TimeUS > maxTimestampUS || i > 0 && m.TimeUS < t.Markers[i-1].TimeUS {
			return fmt.Errorf("marker %q is out of order", m.ID)
		}
		if len(m.Label) > maxLabelBytes || !utf8.ValidString(m.Label) {
			return fmt.Errorf("the label of marker %q is too long", m.ID)
		}
	}
	clips := make(map[string]struct{})
	assets := make(map[string]Asset, len(p.Assets))
	for _, a := range p.Assets {
		assets[a.ID] = a
	}
	for _, track := range t.Tracks {
		if err := registerID(tracks, track.ID, "track"); err != nil {
			return err
		}
		switch track.Kind {
		case TrackVideo, TrackAudio, TrackText, TrackCaption, TrackAdjustment:
		default:
			return fmt.Errorf("track %q has unknown kind %q", track.ID, track.Kind)
		}
		if a := track.Audio; a != nil {
			if err := a.validate(); err != nil {
				return fmt.Errorf("track %q: %w", track.ID, err)
			}
			if a.DuckUnder != "" && (a.DuckUnder == track.ID || !slices.ContainsFunc(t.Tracks, func(o Track) bool { return o.ID == a.DuckUnder })) {
				return fmt.Errorf("track %q cannot be lowered under track %q", track.ID, a.DuckUnder)
			}
		}
		for _, clip := range track.Clips {
			if err := registerID(clips, clip.ID, "clip"); err != nil {
				return err
			}
			if err := clip.validateLook(track.Kind); err != nil {
				return fmt.Errorf("clip %q: %w", clip.ID, err)
			}
			wantsText := track.Kind == TrackText || track.Kind == TrackCaption
			if wantsText != (clip.Text != nil) || track.Kind.HoldsMedia() != (clip.AssetID != "") {
				return fmt.Errorf("clip %q does not belong on %s track %q", clip.ID, track.Kind, track.ID)
			}
			asset, ok := assets[clip.AssetID]
			if clip.AssetID != "" && !ok {
				return fmt.Errorf("clip %q references unknown asset %q", clip.ID, clip.AssetID)
			}
			if !clip.SpeedRatio().ValidSpeed() {
				return fmt.Errorf("clip %q speed must be between 1/100 and 100", clip.ID)
			}
			if err := validateRamp(clip.Ramp); err != nil {
				return fmt.Errorf("clip %q: %w", clip.ID, err)
			}
			if clip.Freeze && (track.Kind != TrackVideo || clip.Speed != nil || clip.Reverse || len(clip.Ramp) > 0) {
				return fmt.Errorf("clip %q holds a frame, so it needs a video track and has no speed", clip.ID)
			}
			if clip.DurationUS <= 0 || !validInterval(clip.StartUS, clip.DurationUS) ||
				!validInterval(clip.SourceStartUS, clip.SourceOffsetUS(clip.DurationUS)) {
				return fmt.Errorf("clip %q has an invalid time interval", clip.ID)
			}
			if asset.TimeBounded() && (clip.SourceEndUS() > asset.DurationUS || clip.Freeze && clip.SourceStartUS >= asset.DurationUS) {
				return fmt.Errorf("clip %q reads past the end of asset %q", clip.ID, asset.ID)
			}
			if ok && asset.Kind != KindOffline && !track.Accepts(asset) {
				return fmt.Errorf("asset %q cannot be placed on %s track %q", asset.ID, track.Kind, track.ID)
			}
		}
	}
	return nil
}

// TimeBounded reports whether the asset has a known, finite duration.
func (a *Asset) TimeBounded() bool {
	return a != nil && (a.Kind == KindVideo || a.Kind == KindAudio)
}

func (t Track) Accepts(a Asset) bool {
	if t.Kind == TrackAudio {
		return a.HasAudio
	}
	return a.Kind == KindVideo || a.Kind == KindImage
}

// ValidSpeed reports whether r is a usable clip speed.
func (r Rational) ValidSpeed() bool {
	return r.within(0, 100) && Rational{r.Den, r.Num}.within(0, 100)
}

func validInterval(start, duration int64) bool {
	return start >= 0 && start <= maxTimestampUS && duration >= 0 && duration <= maxTimestampUS-start
}

func registerID(ids map[string]struct{}, id, kind string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%s ID is required", kind)
	}
	if _, exists := ids[id]; exists {
		return fmt.Errorf("duplicate %s ID %q", kind, id)
	}
	ids[id] = struct{}{}
	return nil
}
