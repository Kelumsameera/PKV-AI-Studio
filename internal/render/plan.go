// Package render exports projects through the native engine. The engine runs in a
// separate worker process, so a codec or driver crash cannot take the caller down.
package render

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
)

// Options choose the output. Zero values mean the project's own settings.
type Options struct {
	// ShortSide scales the output keeping its shape: 1080 means 1920x1080, or
	// 1080x1920 for a vertical project.
	ShortSide    int               `json:"shortSide,omitempty" jsonschema:"size of the shorter side in pixels, such as 720 or 1080; default is the project size"`
	FPS          *project.Rational `json:"fps,omitempty" jsonschema:"frame rate, default is the project frame rate"`
	Codec        string            `json:"codec,omitempty" jsonschema:"h264 (default) or hevc"`
	Encoder      string            `json:"encoder,omitempty" jsonschema:"auto (default: hardware if it works, otherwise software), software, or one encoder such as h264_qsv"`
	Renderer     string            `json:"renderer,omitempty" jsonschema:"what draws the pictures: auto (default: the GPU if it works, otherwise the CPU), cpu or d3d11"`
	Quality      string            `json:"quality,omitempty" jsonschema:"draft, standard (default) or high"`
	VideoBitrate int64             `json:"videoBitrate,omitempty" jsonschema:"bits per second, overrides quality"`
	StartUS      int64             `json:"startUs,omitempty" jsonschema:"start of the exported range in microseconds"`
	EndUS        int64             `json:"endUs,omitempty" jsonschema:"end of the exported range, default is the end of the timeline"`
}

var (
	hardwareEncoders = map[string][]string{"h264": {"h264_qsv", "h264_nvenc", "h264_amf"}, "hevc": {"hevc_qsv", "hevc_nvenc", "hevc_amf"}}
	softwareEncoders = map[string][]string{"h264": {"libopenh264", "h264_mf"}, "hevc": {"libkvazaar"}}
)

const (
	maxExportUS  = 24 * 3600 * 1_000_000
	audioBitrate = 192_000
	sampleRate   = 48_000
)

// plan is the job description read by native-engine/src/model.cpp.
type plan struct {
	Version      int              `json:"version"`
	Mode         string           `json:"mode"`
	Output       string           `json:"output"`
	Width        int              `json:"width"`
	Height       int              `json:"height"`
	FPS          project.Rational `json:"fps"`
	StartUS      int64            `json:"startUs"`
	Frames       int64            `json:"frames"`
	Encoders     []string         `json:"encoders"`
	Renderer     string           `json:"renderer"`
	VideoBitrate int64            `json:"videoBitrate"`
	AudioBitrate int64            `json:"audioBitrate"`
	Assets       []planAsset      `json:"assets"`
	Tracks       []planTrack      `json:"tracks"`
}

type planAsset struct {
	ID       string            `json:"id"`
	Kind     project.AssetKind `json:"kind"`
	Path     string            `json:"path"`
	HasAudio bool              `json:"hasAudio"`
}

type planTrack struct {
	ID      string                 `json:"id"`
	Kind    project.TrackKind      `json:"kind"`
	Hidden  bool                   `json:"hidden"`
	Audible bool                   `json:"audible"`
	Audio   *project.AudioSettings `json:"audio,omitempty"`
	Clips   []project.Clip         `json:"clips"`
}

func invalid(format string, args ...any) error {
	return &edit.Error{Code: edit.CodeInvalid, Message: fmt.Sprintf(format, args...)}
}

// Resolver turns an asset path from a project into a readable absolute path.
type Resolver func(assetPath string) (string, error)

// FilesBeside resolves relative paths against the project file's directory.
func FilesBeside(projectFile string) Resolver {
	return func(path string) (string, error) {
		path = filepath.FromSlash(path)
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(projectFile), path)
		}
		return filepath.Abs(path)
	}
}

func newPlan(p project.Project, o Options, resolve Resolver) (plan, error) {
	s := p.Settings
	if o.ShortSide != 0 {
		short := min(s.Width, s.Height)
		even := func(v int) int { return (v*o.ShortSide + short) / (2 * short) * 2 }
		s.Width, s.Height = even(s.Width), even(s.Height)
		if o.ShortSide < 0 || o.ShortSide > 8192 || min(s.Width, s.Height) < 16 || max(s.Width, s.Height) > 8192 {
			return plan{}, invalid("unsupported output size %d", o.ShortSide)
		}
	}
	if o.FPS != nil {
		s.FPS = *o.FPS
		check := project.New("output")
		check.Settings = s
		if err := check.Validate(); err != nil {
			return plan{}, invalid("%v", err)
		}
	}
	out := plan{Version: 1, Mode: "video", Width: s.Width, Height: s.Height, FPS: s.FPS, StartUS: o.StartUS, AudioBitrate: audioBitrate}

	codec := o.Codec
	if codec == "" {
		codec = "h264"
	}
	if hardwareEncoders[codec] == nil {
		return plan{}, invalid("unknown codec %q; use h264 or hevc", o.Codec)
	}
	all := append(slices.Clone(hardwareEncoders[codec]), softwareEncoders[codec]...)
	switch {
	case o.Encoder == "" || o.Encoder == "auto":
		out.Encoders = all
	case o.Encoder == "software":
		out.Encoders = softwareEncoders[codec]
	case slices.Contains(all, o.Encoder):
		out.Encoders = []string{o.Encoder}
	default:
		return plan{}, invalid("unknown %s encoder %q; use auto, software or one of %s", codec, o.Encoder, strings.Join(all, ", "))
	}

	switch o.Renderer {
	case "":
		out.Renderer = "auto"
	case "auto", "cpu", "d3d11":
		out.Renderer = o.Renderer
	default:
		return plan{}, invalid("unknown renderer %q; use auto, cpu or d3d11", o.Renderer)
	}

	bitsPerPixel, ok := map[string]float64{"draft": 0.06, "": 0.12, "standard": 0.12, "high": 0.22}[o.Quality]
	if !ok {
		return plan{}, invalid("unknown quality %q; use draft, standard or high", o.Quality)
	}
	if codec == "hevc" {
		bitsPerPixel *= 0.65
	}
	fps := float64(s.FPS.Num) / float64(s.FPS.Den)
	out.VideoBitrate = max(500_000, int64(float64(s.Width*s.Height)*fps*bitsPerPixel))
	if o.VideoBitrate != 0 {
		if o.VideoBitrate < 100_000 || o.VideoBitrate > 400_000_000 {
			return plan{}, invalid("the video bitrate must be between 100000 and 400000000 bits per second")
		}
		out.VideoBitrate = o.VideoBitrate
	}

	var timelineEnd int64
	solo := slices.ContainsFunc(p.Timeline.Tracks, func(t project.Track) bool { return t.Solo })
	needed := map[string]bool{}
	for _, t := range p.Timeline.Tracks {
		audible := !t.Muted && (!solo || t.Solo)
		for _, c := range t.Clips {
			timelineEnd = max(timelineEnd, c.EndUS())
			if c.AssetID != "" && (audible || (t.Kind == project.TrackVideo && !t.Hidden)) {
				needed[c.AssetID] = true
			}
		}
		out.Tracks = append(out.Tracks, planTrack{t.ID, t.Kind, t.Hidden, audible, t.Audio, t.Clips})
	}
	end := o.EndUS
	if end == 0 {
		end = timelineEnd
	}
	if timelineEnd == 0 {
		return plan{}, invalid("the timeline is empty")
	}
	if o.StartUS < 0 || end <= o.StartUS || end > timelineEnd {
		return plan{}, invalid("the exported range must lie inside the timeline, which ends at %d microseconds", timelineEnd)
	}
	if end-o.StartUS > maxExportUS {
		return plan{}, invalid("exports are limited to 24 hours")
	}
	out.Frames = s.FrameAt(end-o.StartUS-1) + 1

	for _, a := range p.Assets {
		// The engine needs every referenced asset, but opens only those it uses.
		item := planAsset{ID: a.ID, Kind: a.Kind, HasAudio: a.HasAudio}
		if needed[a.ID] {
			if a.Kind == project.KindOffline || a.Path == "" {
				return plan{}, &edit.Error{Code: edit.CodeMedia, Message: fmt.Sprintf("asset %q is offline; relink it before exporting", a.ID)}
			}
			path, err := resolve(a.Path)
			if err == nil {
				var info os.FileInfo
				if info, err = os.Stat(path); err == nil && !info.Mode().IsRegular() {
					err = fmt.Errorf("%s is not a file", path)
				}
			}
			if err != nil {
				return plan{}, &edit.Error{Code: edit.CodeMedia, Message: fmt.Sprintf("asset %q cannot be read: %v", a.ID, err)}
			}
			item.Path = path
		}
		out.Assets = append(out.Assets, item)
	}
	return out, nil
}
