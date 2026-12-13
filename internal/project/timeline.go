package project

import (
	"fmt"
	"strings"
)

// Timeline positions are integer microseconds. Track order is preserved; later
// video tracks are composited above earlier ones.
type Timeline struct {
	Tracks []Track `json:"tracks"`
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
	ID     string    `json:"id"`
	Kind   TrackKind `json:"kind"`
	Name   string    `json:"name,omitempty"`
	Muted  bool      `json:"muted,omitempty"`
	Hidden bool      `json:"hidden,omitempty"`
	Locked bool      `json:"locked,omitempty"`
	Solo   bool      `json:"solo,omitempty"`
	Clips  []Clip    `json:"clips"`
}

// A clip occupies the half-open interval [StartUS, StartUS + DurationUS).
type Clip struct {
	ID string `json:"id"`
	// AssetID is empty on text, caption and adjustment tracks.
	AssetID       string `json:"assetId,omitempty"`
	Name          string `json:"name,omitempty"`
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
