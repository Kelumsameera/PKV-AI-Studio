package project

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RampPoint sets a relative speed at a place in a clip. The speed changes evenly
// between points and the whole curve is scaled so that its average is the clip's
// Speed. A ramp therefore never changes a clip's duration or its source range.
type RampPoint struct {
	At    float64 `json:"at" jsonschema:"place in the clip, from 0 at the start to 1 at the end"`
	Speed float64 `json:"speed" jsonschema:"relative speed from 0.05 to 20"`
}

// Ramps are ready-made speed curves.
var Ramps = []struct {
	Choice
	Points []RampPoint `json:"points"`
}{
	{Choice{"fast-slow", "Fast to slow", "Ramp"}, []RampPoint{{0, 3}, {0.35, 3}, {0.6, 0.6}, {1, 0.6}}},
	{Choice{"slow-fast", "Slow to fast", "Ramp"}, []RampPoint{{0, 0.6}, {0.4, 0.6}, {0.65, 3}, {1, 3}}},
	{Choice{"hero", "Hero moment", "Ramp"}, []RampPoint{{0, 3}, {0.25, 3}, {0.4, 0.5}, {0.6, 0.5}, {0.75, 3}, {1, 3}}},
	{Choice{"bullet", "Bullet time", "Ramp"}, []RampPoint{{0, 5}, {0.3, 5}, {0.38, 0.3}, {0.62, 0.3}, {0.7, 5}, {1, 5}}},
	{Choice{"accelerate", "Smooth acceleration", "Smooth"}, []RampPoint{{0, 0.4}, {1, 2}}},
	{Choice{"decelerate", "Smooth deceleration", "Smooth"}, []RampPoint{{0, 2}, {1, 0.4}}},
	{Choice{"pulse", "Pulse", "Smooth"}, []RampPoint{{0, 2}, {0.25, 0.6}, {0.5, 2}, {0.75, 0.6}, {1, 2}}},
}

const maxRampPoints = 64

func validateRamp(points []RampPoint) error {
	if len(points) == 0 {
		return nil
	}
	if len(points) < 2 || len(points) > maxRampPoints {
		return fmt.Errorf("a speed ramp needs between 2 and %d points", maxRampPoints)
	}
	for i, p := range points {
		if !(p.At >= 0 && p.At <= 1) || (i > 0 && p.At <= points[i-1].At) {
			return fmt.Errorf("speed ramp points must increase from 0 to 1")
		}
		if !(p.Speed >= 0.05 && p.Speed <= 20) {
			return fmt.Errorf("speed ramp points must be between 0.05 and 20")
		}
	}
	return nil
}

// rampSpeed is the relative speed at u.
func rampSpeed(points []RampPoint, u float64) float64 {
	last := points[0]
	for _, p := range points {
		if u <= p.At {
			if p.At == last.At {
				return p.Speed
			}
			return last.Speed + (p.Speed-last.Speed)*(u-last.At)/(p.At-last.At)
		}
		last = p
	}
	return last.Speed
}

// rampArea is the distance covered from 0 to u at the relative speeds.
func rampArea(points []RampPoint, u float64) float64 {
	area, at, speed := 0.0, 0.0, points[0].Speed
	for _, p := range points {
		if u <= p.At {
			break
		}
		area += (p.At - at) * (speed + p.Speed) / 2
		at, speed = p.At, p.Speed
	}
	return area + (u-at)*(speed+rampSpeed(points, u))/2
}

// PlayedUS is how much source has played at an offset from the clip start.
func (c Clip) PlayedUS(us int64) int64 {
	if len(c.Ramp) == 0 {
		return c.SourceOffsetUS(us)
	}
	total := c.SourceOffsetUS(c.DurationUS)
	done := float64(total) * rampArea(c.Ramp, float64(us)/float64(c.DurationUS)) / rampArea(c.Ramp, 1)
	return min(max(int64(math.Floor(done)), 0), total)
}

// SourceTimeUS is the source position shown at an offset from the clip start.
func (c Clip) SourceTimeUS(us int64) int64 {
	if c.Reverse {
		return max(c.SourceEndUS()-1-c.PlayedUS(us), 0)
	}
	return c.SourceStartUS + c.PlayedUS(us)
}

// CutAt returns the two parts of a clip on either side of an offset. They play
// exactly what the whole clip played.
func (c Clip) CutAt(us int64) (left, right Clip) {
	left, right = c, c
	left.DurationUS, right.DurationUS = us, c.DurationUS-us
	right.StartUS = c.StartUS + us
	played, total := c.PlayedUS(us), c.SourceOffsetUS(c.DurationUS)
	if len(c.Ramp) > 0 && played > 0 && played < total {
		u := float64(us) / float64(c.DurationUS)
		left.Ramp, right.Ramp = []RampPoint{{0, rampSpeed(c.Ramp, 0)}}, []RampPoint{{0, rampSpeed(c.Ramp, u)}}
		for _, p := range c.Ramp {
			if p.At > 0 && p.At < u-1e-9 {
				left.Ramp = append(left.Ramp, RampPoint{p.At / u, p.Speed})
			} else if p.At > u+1e-9 && p.At < 1 {
				right.Ramp = append(right.Ramp, RampPoint{(p.At - u) / (1 - u), p.Speed})
			}
		}
		left.Ramp = append(left.Ramp, RampPoint{1, rampSpeed(c.Ramp, u)})
		right.Ramp = append(right.Ramp, RampPoint{1, rampSpeed(c.Ramp, 1)})
		left.Speed = &Rational{played, left.DurationUS}
		right.Speed = &Rational{total - played, right.DurationUS}
	}
	if c.AssetID == "" {
		return left, right
	}
	if c.Reverse {
		// Rounding may leave one microsecond; it stays with the part before the cut.
		left.SourceStartUS = c.SourceEndUS() - left.SourceOffsetUS(left.DurationUS)
	} else {
		right.SourceStartUS = c.SourceStartUS + played
	}
	return left, right
}

var eases = []string{"", "linear", "hold", "in", "out"}

// validEase accepts the named shapes and cubic-bezier(x1,y1,x2,y2) as in CSS.
func validEase(e string) bool {
	for _, known := range eases {
		if e == known {
			return true
		}
	}
	list, ok := strings.CutPrefix(e, "cubic-bezier(")
	if list, ok = strings.CutSuffix(list, ")"); !ok || len(e) > 100 || !strings.HasPrefix(e, "cubic-bezier(") {
		return false
	}
	parts := strings.Split(list, ",")
	if len(parts) != 4 {
		return false
	}
	for i, part := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || (i%2 == 0 && (v < 0 || v > 1)) || v < -5 || v > 5 {
			return false
		}
	}
	return true
}

// ValueAt is a property's value at an offset from the clip start.
func (c Clip) ValueAt(name string, us int64) float64 {
	keys := c.Keys[name]
	if len(keys) == 0 {
		if v, ok := c.Props[name]; ok {
			return v
		}
		return Properties[name].Default
	}
	if us <= keys[0].AtUS {
		return keys[0].Value
	}
	for i := 1; i < len(keys); i++ {
		a, b := keys[i-1], keys[i]
		if us < b.AtUS {
			t := float64(us-a.AtUS) / float64(b.AtUS-a.AtUS)
			return a.Value + (b.Value-a.Value)*eased(a.Ease, t)
		}
	}
	return keys[len(keys)-1].Value
}

func eased(e string, t float64) float64 {
	switch e {
	case "hold":
		return 0
	case "linear":
		return t
	case "in":
		return t * t
	case "out":
		return t * (2 - t)
	case "":
		return t * t * (3 - 2*t)
	}
	var v [4]float64
	list := strings.Split(strings.TrimSuffix(strings.TrimPrefix(e, "cubic-bezier("), ")"), ",")
	for i := range min(len(list), 4) {
		v[i], _ = strconv.ParseFloat(strings.TrimSpace(list[i]), 64)
	}
	at := func(p1, p2, s float64) float64 { return s * (3*(1-s)*((1-s)*p1+s*p2) + s*s) }
	// x rises with s, so halving always finds it.
	lo, hi := 0.0, 1.0
	for range 40 {
		if mid := (lo + hi) / 2; at(v[0], v[2], mid) < t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return at(v[1], v[3], lo)
}
