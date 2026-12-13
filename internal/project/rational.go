package project

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

// Rational is an exact positive ratio, used for frame rates and clip speed.
type Rational struct {
	Num int64 `json:"num"`
	Den int64 `json:"den"`
}

// Bounding both terms keeps every derived timestamp computation within 128 bits.
const maxRationalTerm = 1_000_000_000

func (r Rational) String() string { return fmt.Sprintf("%d/%d", r.Num, r.Den) }

// Float is the value for display; timing math stays in integers.
func (r Rational) Float() float64 {
	if r.Den == 0 {
		return 0
	}
	return float64(r.Num) / float64(r.Den)
}

// within reports whether r is well formed and lo <= r <= hi.
func (r Rational) within(lo, hi int64) bool {
	return r.Num > 0 && r.Den > 0 && r.Num <= maxRationalTerm && r.Den <= maxRationalTerm &&
		r.Num >= lo*r.Den && r.Num <= hi*r.Den
}

// ParseRational accepts "30", "30000/1001" or a decimal such as "0.5".
func ParseRational(s string) (Rational, error) {
	bad := fmt.Errorf("invalid ratio %q; use forms like 30, 30000/1001 or 0.5", s)
	num, den, hasDen := strings.Cut(s, "/")
	r := Rational{Den: 1}
	if !hasDen {
		whole, frac, _ := strings.Cut(num, ".")
		if len(frac) > 6 {
			return Rational{}, bad
		}
		num = whole + frac
		for range frac {
			r.Den *= 10
		}
	}
	var err error
	if r.Num, err = strconv.ParseInt(num, 10, 64); err != nil {
		return Rational{}, bad
	}
	if hasDen {
		if r.Den, err = strconv.ParseInt(den, 10, 64); err != nil {
			return Rational{}, bad
		}
	}
	if r.Num <= 0 || r.Den <= 0 || r.Num > maxRationalTerm || r.Den > maxRationalTerm {
		return Rational{}, bad
	}
	a, b := r.Num, r.Den
	for b != 0 {
		a, b = b, a%b
	}
	return Rational{r.Num / a, r.Den / a}, nil
}

// mulDiv returns floor((v*num + bias) / den) using 128-bit intermediates,
// saturating just above the largest valid timestamp.
func mulDiv(v, num, den, bias int64) int64 {
	hi, lo := bits.Mul64(uint64(v), uint64(num))
	lo, carry := bits.Add64(lo, uint64(bias), 0)
	hi += carry
	if hi >= uint64(den) {
		return maxTimestampUS + 1
	}
	q, _ := bits.Div64(hi, lo, uint64(den))
	if q > maxTimestampUS {
		return maxTimestampUS + 1
	}
	return int64(q)
}

// FrameTimeUS is the timestamp of a frame: n / fps rounded half up to a
// microsecond. It is computed from the index, so errors never accumulate.
func (s Settings) FrameTimeUS(frame int64) int64 {
	den := s.FPS.Num
	return mulDiv(frame, s.FPS.Den*1_000_000, den, den/2)
}

// FrameAt returns the index of the frame displayed at time us.
func (s Settings) FrameAt(us int64) int64 {
	n := mulDiv(us, s.FPS.Num, s.FPS.Den*1_000_000, 0)
	// Rounding can place the next frame's timestamp at or just before us.
	if s.FrameTimeUS(n+1) <= us {
		n++
	}
	return n
}

// SnapUS rounds us to the nearest frame boundary.
func (s Settings) SnapUS(us int64) int64 {
	before := s.FrameTimeUS(s.FrameAt(us))
	after := s.FrameTimeUS(s.FrameAt(us) + 1)
	if us-before < after-us {
		return before
	}
	return after
}
