package media

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"pkv-ai-studio/internal/proc"
)

// Analysis describes what a file looks and sounds like, measured from its content.
type Analysis struct {
	// CutsUS are source times where the picture changes completely.
	CutsUS []int64 `json:"cutsUs"`
	// Motion is how much the picture changes from frame to frame, from 0 (still) to 100.
	Motion float64 `json:"motion"`
	// Brightness is the average luma from 0 (black) to 100 (white).
	Brightness float64 `json:"brightness"`
	// MeanDB and PeakDB describe the sound; both are -inf for silence or no sound.
	MeanDB float64 `json:"meanDb"`
	PeakDB float64 `json:"peakDb"`
	// Frames is the number of pictures analysed.
	Frames int `json:"frames"`
}

const sceneCut = 0.35

// Analyze reads a span of a video once at a small size: scene changes, motion and
// brightness from the picture, mean and peak level from the sound.
func Analyze(ctx context.Context, path string, s Span, video, audio bool) (Analysis, error) {
	ffmpeg, err := Tool("ffmpeg")
	if err != nil {
		return Analysis{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	args := []string{"-nostdin", "-hide_banner", "-ss", seconds(s.StartUS)}
	if s.DurationUS > 0 {
		args = append(args, "-t", seconds(s.DurationUS))
	}
	args = append(args, SafeInput(path)...)
	if video {
		args = append(args, "-map", "0:v:0", "-vf", "scale=160:-2,fps=12,select='gte(scene,0)',signalstats,metadata=print:file=-")
	} else {
		args = append(args, "-vn")
	}
	if audio {
		args = append(args, "-map", "0:a:0?", "-af", "volumedetect")
	} else {
		args = append(args, "-an")
	}
	cmd := proc.Quiet(exec.CommandContext(ctx, ffmpeg, append(args, "-f", "null", "-")...))
	var out, log bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &log
	if err := cmd.Run(); err != nil {
		return Analysis{}, fmt.Errorf("analyse media: %s", lastLine(log.Bytes()))
	}
	a := Analysis{MeanDB: math.Inf(-1), PeakDB: math.Inf(-1)}
	var motion, light float64
	var at int64
	scan := bufio.NewScanner(&out)
	for scan.Scan() {
		line := scan.Text()
		if rest, ok := strings.CutPrefix(line, "frame:"); ok {
			a.Frames++
			if i := strings.Index(rest, "pts_time:"); i >= 0 {
				t, _ := strconv.ParseFloat(strings.TrimSpace(rest[i+9:]), 64)
				at = s.StartUS + int64(math.Round(t*1e6))
			}
		} else if v, ok := value(line, "lavfi.scene_score="); ok {
			motion += v
			if v >= sceneCut && a.Frames > 1 {
				a.CutsUS = append(a.CutsUS, at)
			}
		} else if v, ok := value(line, "lavfi.signalstats.YAVG="); ok {
			light += v
		}
	}
	if a.Frames > 0 {
		a.Motion = math.Round(min(100, motion/float64(a.Frames)*400)*10) / 10
		a.Brightness = math.Round(light/float64(a.Frames)/2.55*10) / 10
	}
	for _, line := range strings.Split(log.String(), "\n") {
		if v, ok := after(line, "mean_volume:"); ok {
			a.MeanDB = v
		} else if v, ok := after(line, "max_volume:"); ok {
			a.PeakDB = v
		}
	}
	if a.CutsUS == nil {
		a.CutsUS = []int64{}
	}
	return a, nil
}

func value(line, key string) (float64, bool) {
	rest, ok := strings.CutPrefix(line, key)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
	return v, err == nil
}

// after reads "... mean_volume: -20.5 dB".
func after(line, key string) (float64, bool) {
	i := strings.Index(line, key)
	if i < 0 {
		return 0, false
	}
	f := strings.Fields(line[i+len(key):])
	if len(f) == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(f[0], 64)
	return v, err == nil
}
