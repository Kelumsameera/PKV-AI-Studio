package project

import (
	_ "embed"
	"encoding/json"
)

// Preset combines effects, properties and keyframes. Applying one writes ordinary
// settings, which stay editable.
type Preset struct {
	Choice
	Effects []string               `json:"effects,omitempty"`
	Props   map[string]float64     `json:"props,omitempty"`
	Keys    map[string][]PresetKey `json:"keys,omitempty"`
}

// PresetKey is timed as a fraction of the clip, or in seconds from its start, or
// from its end when negative.
type PresetKey struct {
	At    float64  `json:"at,omitempty"`
	Sec   *float64 `json:"sec,omitempty"`
	Value float64  `json:"value"`
	Ease  string   `json:"ease,omitempty"`
}

// The interface reads the same file.
//
//go:embed presets.json
var presetsJSON []byte

var Presets = func() (out []Preset) {
	if err := json.Unmarshal(presetsJSON, &out); err != nil {
		panic(err)
	}
	return out
}()

// KeysFor places the preset's keyframes on a clip. On a short clip, keyframes that
// would coincide or run backwards are left out.
func (p Preset) KeysFor(durationUS int64) map[string][]Keyframe {
	out := map[string][]Keyframe{}
	for name, keys := range p.Keys {
		for _, k := range keys {
			at := int64(k.At * float64(durationUS))
			if k.Sec != nil {
				at = int64(*k.Sec * 1e6)
				if at < 0 {
					at += durationUS
				}
				at = min(max(at, 0), durationUS)
			}
			if n := len(out[name]); n == 0 || at > out[name][n-1].AtUS {
				out[name] = append(out[name], Keyframe{AtUS: at, Value: k.Value, Ease: k.Ease})
			}
		}
	}
	return out
}
