package project

import (
	"fmt"
	"strings"
)

// Timeline positions are integer microseconds. Track order is preserved.
type Timeline struct {
	Tracks []Track `json:"tracks"`
}

type Track struct {
	ID    string `json:"id"`
	Clips []Clip `json:"clips"`
}

// A clip occupies the half-open interval [StartUS, StartUS + DurationUS).
type Clip struct {
	ID            string `json:"id"`
	AssetID       string `json:"assetId"`
	StartUS       int64  `json:"startUs"`
	SourceStartUS int64  `json:"sourceStartUs"`
	DurationUS    int64  `json:"durationUs"`
}

// Keep serialized timestamps exact in JavaScript as well as Go.
const maxTimestampUS = 1<<53 - 1

func (t Timeline) validate() error {
	tracks := make(map[string]struct{})
	clips := make(map[string]struct{})
	for _, track := range t.Tracks {
		if err := registerID(tracks, track.ID, "track"); err != nil {
			return err
		}
		for _, clip := range track.Clips {
			if err := registerID(clips, clip.ID, "clip"); err != nil {
				return err
			}
			if strings.TrimSpace(clip.AssetID) == "" {
				return fmt.Errorf("clip %q requires an asset ID", clip.ID)
			}
			if clip.DurationUS <= 0 || !validInterval(clip.StartUS, clip.DurationUS) ||
				!validInterval(clip.SourceStartUS, clip.DurationUS) {
				return fmt.Errorf("clip %q has an invalid time interval", clip.ID)
			}
		}
	}
	return nil
}

func validInterval(start, duration int64) bool {
	return start >= 0 && start <= maxTimestampUS && duration <= maxTimestampUS-start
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
