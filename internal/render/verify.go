package render

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"

	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/proc"
	"pkv-ai-studio/internal/project"
)

// Report is what FFprobe finds in an exported file.
type Report struct {
	DurationUS   int64            `json:"durationUs"`
	SizeBytes    int64            `json:"sizeBytes"`
	VideoCodec   string           `json:"videoCodec"`
	Width        int              `json:"width"`
	Height       int              `json:"height"`
	FPS          project.Rational `json:"fps"`
	Frames       int64            `json:"frames"`
	AudioCodec   string           `json:"audioCodec,omitempty"`
	SampleRate   int              `json:"sampleRate,omitempty"`
	AudioUS      int64            `json:"audioUs,omitempty"`
	PeakDB       *float64         `json:"peakDb,omitempty"`
	BlackSeconds float64          `json:"blackSeconds"`
	Problems     []string         `json:"problems"`
}

// Verify decodes the whole file and reports its contents and any defects.
func Verify(ctx context.Context, path string) (Report, error) {
	r := Report{Problems: []string{}}
	ffprobe, err := media.Tool("ffprobe")
	if err != nil {
		return r, err
	}
	var stdout, stderr bytes.Buffer
	cmd := proc.Quiet(exec.CommandContext(ctx, ffprobe, append([]string{"-v", "error", "-show_streams", "-show_format", "-of", "json"}, media.SafeInput(path)...)...))
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		return r, fmt.Errorf("unreadable file %s: %s", path, strings.TrimSpace(stderr.String()))
	}
	var out struct {
		Streams []struct {
			Type     string `json:"codec_type"`
			Codec    string `json:"codec_name"`
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Rate     string `json:"r_frame_rate"`
			Samples  string `json:"sample_rate"`
			Duration string `json:"duration"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			Size     string `json:"size"`
		} `json:"format"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return r, err
	}
	us := func(s string) int64 {
		v, _ := strconv.ParseFloat(s, 64)
		return int64(math.Round(v * 1e6))
	}
	r.DurationUS = us(out.Format.Duration)
	r.SizeBytes, _ = strconv.ParseInt(out.Format.Size, 10, 64)
	for _, s := range out.Streams {
		switch {
		case s.Type == "video" && r.VideoCodec == "":
			r.VideoCodec, r.Width, r.Height = s.Codec, s.Width, s.Height
			r.FPS, _ = project.ParseRational(s.Rate)
		case s.Type == "audio" && r.AudioCodec == "":
			r.AudioCodec, r.AudioUS = s.Codec, us(s.Duration)
			r.SampleRate, _ = strconv.Atoi(s.Samples)
		}
	}
	if r.VideoCodec == "" {
		r.Problems = append(r.Problems, "there is no video stream")
		return r, nil
	}
	return r, r.decode(ctx, path)
}

// decode reads every frame, which proves the file plays to its end.
func (r *Report) decode(ctx context.Context, path string) error {
	ffmpeg, err := media.Tool("ffmpeg")
	if err != nil {
		return err
	}
	args := append([]string{"-hide_banner", "-nostdin", "-nostats"}, media.SafeInput(path)...)
	args = append(args,
		"-map", "0:v:0", "-vf", "blackdetect=d=0.1:pix_th=0.04", "-fps_mode", "passthrough", "-progress", "pipe:1")
	if r.AudioCodec != "" {
		args = append(args, "-map", "0:a:0", "-af", "volumedetect")
	}
	cmd := proc.Quiet(exec.CommandContext(ctx, ffmpeg, append(args, "-f", "null", "-")...))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		r.Problems = append(r.Problems, "the file cannot be decoded to its end")
	}
	for line := range strings.Lines(stdout.String()) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "frame="); ok {
			r.Frames, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		}
	}
	for line := range strings.Lines(stderr.String()) {
		line = strings.TrimSpace(line)
		if _, v, ok := strings.Cut(line, "black_duration:"); ok {
			d, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
			r.BlackSeconds += d
		}
		if _, v, ok := strings.Cut(line, "max_volume: "); ok {
			if db, err := strconv.ParseFloat(strings.TrimSuffix(v, " dB"), 64); err == nil {
				r.PeakDB = &db
			}
		}
		if strings.Contains(line, "Error while decoding") || strings.Contains(line, "Invalid data found") {
			r.Problems = append(r.Problems, line)
		}
	}
	return nil
}

// compare adds a problem for every difference from what was requested.
func (r *Report) compare(job plan) {
	bad := func(format string, args ...any) { r.Problems = append(r.Problems, fmt.Sprintf(format, args...)) }
	if r.Width != job.Width || r.Height != job.Height {
		bad("the size is %dx%d, not %dx%d", r.Width, r.Height, job.Width, job.Height)
	}
	if r.Frames != job.Frames {
		bad("there are %d frames, not %d", r.Frames, job.Frames)
	}
	want := float64(job.Frames) * float64(job.FPS.Den) / float64(job.FPS.Num) * 1e6
	if math.Abs(float64(r.AudioUS)-want) > 50_000 {
		bad("the audio lasts %.3f s, not %.3f s", float64(r.AudioUS)/1e6, want/1e6)
	}
}
