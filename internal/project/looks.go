package project

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Choice is one named effect or transition.
type Choice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
}

// Effects and Transitions are part of the project contract: a renderer must
// implement every entry, and projects cannot use anything else.
var Effects = []Choice{
	{"blur", "Gaussian blur", "Lens"}, {"vignette", "Vignette", "Lens"}, {"sharpen", "Sharpen", "Lens"}, {"flare", "Lens flare", "Lens"},
	{"glow", "Glow", "Light"}, {"leak", "Light leak", "Light"}, {"flicker", "Flicker", "Light"},
	{"grain", "Film grain", "Film"}, {"letterbox", "Letterbox 2.39:1", "Film"}, {"mono", "Black and white", "Film"}, {"sepia", "Sepia", "Film"},
	{"shake", "Camera shake", "Motion"}, {"handheld", "Handheld camera", "Motion"},
	{"mirror", "Mirror", "Stylize"}, {"pixelate", "Pixelate", "Stylize"}, {"rgb", "RGB split", "Stylize"},
}

var Transitions = []Choice{
	{"dissolve", "Cross dissolve", "Basic"}, {"fade-black", "Fade through black", "Basic"}, {"fade-white", "Fade through white", "Basic"}, {"blur", "Blur", "Basic"},
	{"flash", "White flash", "Light"}, {"burn", "Film burn", "Light"},
	{"wipe", "Wipe", "Wipe"}, {"iris", "Iris open", "Wipe"}, {"shutter", "Shutter", "Wipe"},
	{"slide", "Slide", "Motion"}, {"push", "Push", "Motion"}, {"whip", "Whip pan", "Motion"}, {"zoom", "Zoom in", "Motion"},
	{"zoom-out", "Zoom out", "Motion"}, {"spin", "Spin", "Motion"},
}

func known(list []Choice, id string) bool {
	return slices.ContainsFunc(list, func(c Choice) bool { return c.ID == id })
}

// Property describes one numeric clip property.
type Property struct {
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	Unit    string  `json:"unit"`
}

// Properties lists every numeric clip property. Positions and crops are percentages
// of the frame, so they survive resolution changes.
var Properties = map[string]Property{
	"x": {-1000, 1000, 0, "% of width"}, "y": {-1000, 1000, 0, "% of height"},
	"scale": {0, 2000, 100, "%"}, "rotation": {-36000, 36000, 0, "degrees"}, "opacity": {0, 100, 100, "%"},
	"anchorX": {0, 100, 50, "%"}, "anchorY": {0, 100, 50, "%"},
	"cropL": {0, 100, 0, "%"}, "cropT": {0, 100, 0, "%"}, "cropR": {0, 100, 0, "%"}, "cropB": {0, 100, 0, "%"},
	"exposure": {-100, 100, 0, ""}, "brightness": {-100, 100, 0, ""}, "contrast": {-100, 100, 0, ""}, "saturation": {-100, 100, 0, ""},
	"temperature": {-100, 100, 0, ""}, "tint": {-100, 100, 0, ""}, "whites": {-100, 100, 0, ""}, "blacks": {-100, 100, 0, ""}, "hue": {-180, 180, 0, "degrees"},
	"highlights": {-100, 100, 0, ""}, "shadows": {-100, 100, 0, ""},
	"volume": {0, 400, 100, "%"}, "fadeInUs": {0, maxTimestampUS, 0, "microseconds"}, "fadeOutUs": {0, maxTimestampUS, 0, "microseconds"},
	"maskSize": {0, 100, 70, "%"}, "maskFeather": {0, 100, 20, "%"},
}

// EffectAmount names the property that sets how strong an effect is, such as fxBlur.
// Mirror has none: it is either on or off.
func EffectAmount(id string) string {
	if id == "mirror" {
		return ""
	}
	return "fx" + strings.ToUpper(id[:1]) + id[1:]
}

func init() {
	for _, e := range Effects {
		if name := EffectAmount(e.ID); name != "" {
			Properties[name] = Property{0, 300, 100, "% of the effect's normal strength"}
		}
	}
}

// Keyframe times are relative to the clip start. They may lie outside the clip
// after a trim or split, so the remaining part of a move keeps its shape.
type Keyframe struct {
	AtUS  int64   `json:"atUs" jsonschema:"time from the clip start in microseconds"`
	Value float64 `json:"value"`
	// Ease shapes the change from this keyframe to the next one.
	Ease string `json:"ease,omitempty" jsonschema:"linear, hold, in, out or cubic-bezier(x1,y1,x2,y2); ease in and out when omitted"`
}

type Transition struct {
	Type       string `json:"type"`
	DurationUS int64  `json:"durationUs"`
}

// Text is laid out by the renderer as whole lines, so complex scripts shape correctly.
type Text struct {
	Content       string  `json:"content"`
	Size          float64 `json:"size" jsonschema:"percent of the frame height"`
	Weight        int     `json:"weight" jsonschema:"100 to 900"`
	Color         string  `json:"color" jsonschema:"#rrggbb"`
	Align         string  `json:"align" jsonschema:"left, center or right"`
	LetterSpacing float64 `json:"letterSpacing" jsonschema:"in em"`
	Background    bool    `json:"background"`
	Animation     string  `json:"animation" jsonschema:"none, fade, rise, typewriter or tracking"`
}

func DefaultText(content string) Text {
	return Text{Content: content, Size: 9, Weight: 600, Color: "#ffffff", Align: "center", Animation: "none"}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

const (
	maxTextBytes    = 20_000
	maxKeyframes    = 10_000
	maxTransitionUS = 10_000_000
)

func (t Text) validate() error {
	switch {
	case len(t.Content) > maxTextBytes || !utf8.ValidString(t.Content):
		return fmt.Errorf("text must be valid UTF-8 of at most %d bytes", maxTextBytes)
	case !(t.Size > 0 && t.Size <= 100):
		return fmt.Errorf("text size must be above 0 and at most 100")
	case t.Weight < 100 || t.Weight > 900:
		return fmt.Errorf("text weight must be between 100 and 900")
	case !hexColor.MatchString(t.Color):
		return fmt.Errorf("text color %q must look like #rrggbb", t.Color)
	case !slices.Contains([]string{"left", "center", "right"}, t.Align):
		return fmt.Errorf("unknown text alignment %q", t.Align)
	case !(t.LetterSpacing >= -1 && t.LetterSpacing <= 5):
		return fmt.Errorf("letter spacing must be between -1 and 5")
	case !slices.Contains([]string{"none", "fade", "rise", "typewriter", "tracking"}, t.Animation):
		return fmt.Errorf("unknown text animation %q", t.Animation)
	}
	return nil
}

func checkProperty(name string, v float64) error {
	p, ok := Properties[name]
	if !ok {
		return fmt.Errorf("unknown property %q", name)
	}
	if !(v >= p.Min && v <= p.Max) {
		return fmt.Errorf("%s must be between %g and %g", name, p.Min, p.Max)
	}
	return nil
}

// validateLook checks everything that changes how a clip looks or sounds.
func (c Clip) validateLook(kind TrackKind) error {
	for name, v := range c.Props {
		if err := checkProperty(name, v); err != nil {
			return err
		}
	}
	for name, keys := range c.Keys {
		if len(keys) == 0 || len(keys) > maxKeyframes {
			return fmt.Errorf("%s needs between 1 and %d keyframes", name, maxKeyframes)
		}
		for i, k := range keys {
			if err := checkProperty(name, k.Value); err != nil {
				return err
			}
			if k.AtUS < -maxTimestampUS || k.AtUS > maxTimestampUS || (i > 0 && k.AtUS <= keys[i-1].AtUS) {
				return fmt.Errorf("%s keyframes must have increasing times", name)
			}
			if !validEase(k.Ease) {
				return fmt.Errorf("unknown easing %q", k.Ease)
			}
		}
	}
	if !slices.Contains([]string{"", "ellipse", "rectangle", "split"}, c.Mask) {
		return fmt.Errorf("unknown mask %q", c.Mask)
	}
	for i, e := range c.Effects {
		if !known(Effects, e) {
			return fmt.Errorf("unknown effect %q", e)
		}
		if slices.Contains(c.Effects[:i], e) {
			return fmt.Errorf("effect %q is applied twice", e)
		}
	}
	if len(c.Effects) > 0 && kind != TrackVideo && kind != TrackAdjustment {
		return fmt.Errorf("effects need a video or adjustment track")
	}
	if t := c.Transition; t != nil {
		if !known(Transitions, t.Type) {
			return fmt.Errorf("unknown transition %q", t.Type)
		}
		if t.DurationUS <= 0 || t.DurationUS > maxTransitionUS {
			return fmt.Errorf("a transition must last between 1 and %d microseconds", maxTransitionUS)
		}
		if kind != TrackVideo {
			return fmt.Errorf("transitions need a video track")
		}
	}
	if c.Text != nil {
		return c.Text.validate()
	}
	return nil
}
