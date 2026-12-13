// Package media inspects source files without modifying them.
package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"pkv-ai-studio/internal/proc"
	"pkv-ai-studio/internal/project"
)

// Tool locates an FFmpeg executable: in PKV_FFMPEG_DIR, beside this program, or in PATH.
func Tool(name string) (string, error) {
	if dir := os.Getenv("PKV_FFMPEG_DIR"); dir != "" {
		return exec.LookPath(filepath.Join(dir, name))
	}
	if self, err := os.Executable(); err == nil {
		if path, err := exec.LookPath(filepath.Join(filepath.Dir(self), name)); err == nil {
			return path, nil
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s was not found; install FFmpeg or set PKV_FFMPEG_DIR: %w", name, err)
	}
	return path, nil
}

// SafeInput returns the FFmpeg options that open path. Media is untrusted, so network
// access and playlists, which open further files, are refused. The formats match
// native-engine/src/video.cpp.
func SafeInput(path string) []string {
	return []string{"-protocol_whitelist", "file", "-format_whitelist", "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,avi,mpegts,mpeg,mpegvideo,flv,ogg,asf,mxf,mp3,wav,w64,flac,aac,ac3,eac3,aiff,caf,amr," +
		"ape,wv,gif,apng,image2,png_pipe,jpeg_pipe,webp_pipe,bmp_pipe,tiff_pipe,h264,hevc,ivf,dv,nut", "-i", "file:" + path}
}

type probeOutput struct {
	Streams []struct {
		CodecType    string `json:"codec_type"`
		Width        int    `json:"width"`
		Height       int    `json:"height"`
		AvgFrameRate string `json:"avg_frame_rate"`
		Duration     string `json:"duration"`
		Disposition  struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
		SideData []struct {
			Rotation int `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
	} `json:"format"`
}

// Probe reads metadata from an absolute path. The returned asset has no ID, and
// its Path is left for the caller to set.
func Probe(ctx context.Context, path string) (project.Asset, error) {
	info, err := os.Stat(path)
	if err != nil {
		return project.Asset{}, err
	}
	if !info.Mode().IsRegular() {
		return project.Asset{}, fmt.Errorf("%s is not a regular file", path)
	}
	ffprobe, err := Tool("ffprobe")
	if err != nil {
		return project.Asset{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := proc.Quiet(exec.CommandContext(ctx, ffprobe, append([]string{"-v", "error", "-show_streams", "-show_format", "-of", "json"}, SafeInput(path)...)...))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return project.Asset{}, ctx.Err()
		}
		return project.Asset{}, fmt.Errorf("unreadable media %s: %s", path, strings.TrimSpace(stderr.String()))
	}
	var out probeOutput
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return project.Asset{}, fmt.Errorf("parse ffprobe output: %w", err)
	}

	a := project.Asset{SizeBytes: info.Size(), DurationUS: microseconds(out.Format.Duration)}
	var videoDuration int64
	for _, s := range out.Streams {
		switch {
		case s.CodecType == "audio":
			a.HasAudio = true
		case s.CodecType == "video" && s.Disposition.AttachedPic == 0 && a.Width == 0:
			a.Kind, a.Width, a.Height = project.KindVideo, s.Width, s.Height
			for _, sd := range s.SideData {
				if sd.Rotation%180 != 0 {
					a.Width, a.Height = a.Height, a.Width
				}
			}
			if fps, err := project.ParseRational(s.AvgFrameRate); err == nil {
				a.FPS = &fps
			}
			videoDuration = microseconds(s.Duration)
		}
	}
	format := out.Format.FormatName
	switch {
	case a.Kind == project.KindVideo && (format == "image2" || strings.HasSuffix(format, "_pipe")):
		a.Kind, a.FPS, a.DurationUS = project.KindImage, nil, 0
	case a.Kind == project.KindVideo:
		if a.DurationUS == 0 {
			a.DurationUS = videoDuration
		}
	case a.HasAudio:
		a.Kind = project.KindAudio
	default:
		return project.Asset{}, fmt.Errorf("%s contains no video, audio or image", path)
	}
	if a.TimeBounded() && a.DurationUS <= 0 {
		return project.Asset{}, fmt.Errorf("%s does not report a duration", path)
	}
	a.Fingerprint, err = Fingerprint(path)
	return a, err
}

func microseconds(seconds string) int64 {
	r, ok := new(big.Rat).SetString(seconds)
	if !ok || r.Sign() <= 0 {
		return 0
	}
	r.Mul(r, big.NewRat(1_000_000, 1))
	q := new(big.Int).Quo(r.Num(), r.Denom())
	if !q.IsInt64() {
		return 0
	}
	return q.Int64()
}

// Fingerprint identifies a file by its size and its first and last MiB, so large
// media is never read in full. It detects replacement, not deliberate tampering.
func Fingerprint(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	const block = 1 << 20
	size := info.Size()
	h := sha256.New()
	if err := binary.Write(h, binary.LittleEndian, size); err != nil {
		return "", err
	}
	if _, err := io.Copy(h, io.NewSectionReader(f, 0, block)); err != nil {
		return "", err
	}
	if size > block {
		if _, err := io.Copy(h, io.NewSectionReader(f, max(block, size-block), block)); err != nil {
			return "", err
		}
	}
	return "qh1:" + hex.EncodeToString(h.Sum(nil)), nil
}
