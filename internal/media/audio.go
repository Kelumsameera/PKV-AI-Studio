package media

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"pkv-ai-studio/internal/proc"
)

// Span is a part of a file; a zero duration means the rest of it.
type Span struct{ StartUS, DurationUS int64 }

// Loudness is measured as EBU R 128 defines it.
type Loudness struct {
	// LUFS is the integrated loudness.
	LUFS float64 `json:"lufs"`
	// PeakDB is the true peak in dBTP.
	PeakDB float64 `json:"peakDb"`
}

// Beats are the pulses found in a recording, as source times.
type Beats struct {
	BPM     float64 `json:"bpm"`
	TimesUS []int64 `json:"timesUs"`
	// Confidence is how much stronger the pulse is than the rest, from 0 to 1.
	Confidence float64 `json:"confidence"`
}

func decodeArgs(path string, s Span) []string {
	args := []string{"-nostdin", "-hide_banner", "-ss", seconds(s.StartUS)}
	if s.DurationUS > 0 {
		args = append(args, "-t", seconds(s.DurationUS))
	}
	return append(append(args, SafeInput(path)...), "-vn", "-sn", "-dn")
}

func seconds(us int64) string { return strconv.FormatFloat(float64(us)/1e6, 'f', 6, 64) }

var (
	integrated = regexp.MustCompile(`(?m)^\s+I:\s+(-?[\d.]+|-inf) LUFS`)
	truePeak   = regexp.MustCompile(`(?m)^\s+Peak:\s+(-?[\d.]+|-inf) dBFS`)
)

// MeasureLoudness reads the audio of a span once.
func MeasureLoudness(ctx context.Context, path string, s Span) (Loudness, error) {
	ffmpeg, err := Tool("ffmpeg")
	if err != nil {
		return Loudness{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	cmd := proc.Quiet(exec.CommandContext(ctx, ffmpeg, append(decodeArgs(path, s), "-af", "ebur128=peak=true:framelog=quiet", "-f", "null", "-")...))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return Loudness{}, fmt.Errorf("measure loudness: %s", lastLine(out))
	}
	last := func(re *regexp.Regexp) float64 {
		m := re.FindAllSubmatch(out, -1)
		if len(m) == 0 {
			return math.Inf(-1)
		}
		v, err := strconv.ParseFloat(string(m[len(m)-1][1]), 64)
		if err != nil {
			return math.Inf(-1)
		}
		return v
	}
	l := Loudness{last(integrated), last(truePeak)}
	if l.LUFS <= -70 || math.IsInf(l.PeakDB, 0) {
		return Loudness{}, fmt.Errorf("there is no audible sound to measure")
	}
	return l, nil
}

const (
	beatRate  = 11025
	beatHop   = 128 // 11.6 ms
	maxBeatUS = 30 * 60 * 1_000_000
)

// beatFrame is the number of hops per second.
var beatFrame = float64(beatRate) / beatHop

// FindBeats tracks the pulse: it looks for sudden rises in energy, finds the tempo
// they repeat at, then picks the evenly spaced series that lands on the strongest ones.
func FindBeats(ctx context.Context, path string, s Span) (Beats, error) {
	if s.DurationUS <= 0 || s.DurationUS > maxBeatUS {
		s.DurationUS = maxBeatUS
	}
	ffmpeg, err := Tool("ffmpeg")
	if err != nil {
		return Beats{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := proc.Quiet(exec.CommandContext(ctx, ffmpeg, append(decodeArgs(path, s), "-v", "error", "-ac", "1", "-ar", strconv.Itoa(beatRate), "-f", "s16le", "-")...))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return Beats{}, err
	}
	if err := cmd.Start(); err != nil {
		return Beats{}, err
	}
	onset := onsets(pipe)
	if err := cmd.Wait(); err != nil {
		return Beats{}, fmt.Errorf("find beats: %s", lastLine(stderr.Bytes()))
	}
	b := track(onset)
	for i := range b.TimesUS {
		b.TimesUS[i] += s.StartUS
	}
	if len(b.TimesUS) == 0 {
		return Beats{}, fmt.Errorf("no steady beat was found")
	}
	return b, nil
}

// onsets measures, per hop, how much the energy rose in a low and a high band.
func onsets(r io.Reader) []float64 {
	in := bufio.NewReaderSize(r, 1<<16)
	buf := make([]byte, beatHop*2)
	var out []float64
	var low, lastLow, lastHigh float64
	for {
		if _, err := io.ReadFull(in, buf); err != nil {
			break
		}
		var el, eh float64
		for i := 0; i < len(buf); i += 2 {
			v := float64(int16(binary.LittleEndian.Uint16(buf[i:]))) / 32768
			low += (v - low) * 0.08 // about 150 Hz
			el += low * low
			eh += (v - low) * (v - low)
		}
		ll, lh := math.Log1p(1000*el/beatHop), math.Log1p(1000*eh/beatHop)
		out = append(out, max(0, ll-lastLow)+max(0, lh-lastHigh))
		lastLow, lastHigh = ll, lh
	}
	// Compare each rise with its surroundings, so loud passages do not dominate.
	const around = 43 // half a second
	res := make([]float64, len(out))
	for i := range out {
		var sum float64
		a, b := max(0, i-around), min(len(out), i+around+1)
		for _, v := range out[a:b] {
			sum += v
		}
		res[i] = max(0, out[i]-sum/float64(b-a))
	}
	return res
}

func track(onset []float64) Beats {
	n := len(onset)
	minLag, maxLag := int(beatFrame*60/200), int(beatFrame*60/55)
	if n < maxLag*4 {
		return Beats{}
	}
	var energy float64
	for _, v := range onset {
		energy += v * v
	}
	if energy == 0 {
		return Beats{}
	}
	corr := func(lag int) float64 {
		var sum float64
		for i := lag; i < n; i++ {
			sum += onset[i] * onset[i-lag]
		}
		return sum / energy
	}
	best, score := 0, 0.0
	for lag := minLag; lag <= maxLag; lag++ {
		// Tempos near 120 are likeliest; half and double tempo correlate just as well.
		octaves := math.Log2(beatFrame * 60 / float64(lag) / 120)
		if v := corr(lag) * math.Exp(-0.5*octaves*octaves/0.49); v > score {
			best, score = lag, v
		}
	}
	confidence := corr(best)
	if best == 0 || confidence < 0.08 {
		return Beats{}
	}
	// Each beat follows the earlier one that gives the best total, allowing small drift.
	total, from := make([]float64, n), make([]int, n)
	for i := range onset {
		from[i] = -1
		var gain float64
		for d := best * 3 / 4; d <= best*5/4 && i-d >= 0; d++ {
			off := math.Log(float64(d) / float64(best))
			if v := total[i-d] - 200*off*off; v > gain {
				gain, from[i] = v, i-d
			}
		}
		total[i] = onset[i] + gain
	}
	last := n - best
	for i := n - best; i < n; i++ {
		if total[i] > total[last] {
			last = i
		}
	}
	var frames []int
	for i := last; i >= 0; i = from[i] {
		frames = append(frames, i)
	}
	b := Beats{Confidence: min(1, confidence)}
	for i := len(frames) - 1; i >= 0; i-- {
		b.TimesUS = append(b.TimesUS, int64(float64(frames[i])/beatFrame*1e6))
	}
	if k := len(frames) - 1; k > 0 {
		b.BPM = math.Round(600*beatFrame*float64(k)/float64(frames[0]-frames[k])) / 10
	}
	return b
}

func lastLine(out []byte) string {
	s := strings.TrimSpace(string(out))
	return s[strings.LastIndexByte(s, '\n')+1:]
}
