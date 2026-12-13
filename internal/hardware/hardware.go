// Package hardware verifies codec support by running real encodes.
package hardware

import (
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/proc"
)

// System describes the machine as reported by the operating system.
type System struct {
	CPU      string `json:"cpu,omitempty"`
	RAMBytes uint64 `json:"ramBytes,omitempty"`
	GPUs     []GPU  `json:"gpus,omitempty"`
}

type GPU struct {
	Name   string `json:"name"`
	Driver string `json:"driver,omitempty"`
}

type Report struct {
	System
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	LogicalCPUs int    `json:"logicalCpus"`
	// ProbedWith records that these results describe the FFmpeg executable only.
	ProbedWith string    `json:"probedWith"`
	Encoders   []Encoder `json:"encoders"`
}

type Encoder struct {
	Name     string `json:"name"`
	Vendor   string `json:"vendor"`
	Verified bool   `json:"verified"`
	ProbeMS  int64  `json:"probeMs"`
	Error    string `json:"error,omitempty"`
}

// Detect encodes a short clip with each hardware encoder. A listed encoder may
// still be unusable, so only a successful encode counts as verified.
func Detect(ctx context.Context) (Report, error) {
	ffmpeg, err := media.Tool("ffmpeg")
	if err != nil {
		return Report{}, err
	}
	r := Report{System: systemInfo(), OS: runtime.GOOS, Arch: runtime.GOARCH, LogicalCPUs: runtime.NumCPU(), ProbedWith: "ffmpeg executable"}
	for _, vendor := range []struct{ name, suffix string }{{"Intel Quick Sync", "qsv"}, {"NVIDIA NVENC", "nvenc"}, {"AMD AMF", "amf"}} {
		for _, codec := range []string{"h264", "hevc", "av1"} {
			e := Encoder{Name: codec + "_" + vendor.suffix, Vendor: vendor.name}
			start := time.Now()
			err := probe(ctx, ffmpeg, e.Name)
			if ctx.Err() != nil {
				return Report{}, ctx.Err()
			}
			e.ProbeMS = time.Since(start).Milliseconds()
			e.Verified = err == ""
			e.Error = err
			r.Encoders = append(r.Encoders, e)
		}
	}
	return r, nil
}

func probe(ctx context.Context, ffmpeg, encoder string) string {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := proc.Quiet(exec.CommandContext(ctx, ffmpeg, "-v", "error", "-nostdin", "-f", "lavfi", "-i", "testsrc2=s=640x360:r=30",
		"-frames:v", "15", "-pix_fmt", "nv12", "-c:v", encoder, "-f", "null", "-"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return ""
	}
	if line, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); line != "" {
		return strings.TrimSpace(line)
	}
	return err.Error()
}
