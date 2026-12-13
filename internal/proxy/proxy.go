// Package proxy makes small copies of large videos for smooth preview. Exports
// always read the original files.
package proxy

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/proc"
	"pkv-ai-studio/internal/project"
)

const (
	// ShortSide is the size of a proxy's shorter side in pixels.
	ShortSide = 540
	// needsAbove is the size from which decoding a video costs enough to be worth it.
	needsAbove = 720
	maxBytes   = 2 << 30
)

// State of one asset's proxy: queued, making, ready or failed.
type State struct {
	AssetID string `json:"assetId"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
}

// Cache makes proxies one at a time and keeps the most recent ones.
type Cache struct {
	dir  string
	ctx  context.Context
	stop context.CancelFunc
	mu   sync.Mutex
	jobs map[string]*State // by file name
	work sync.WaitGroup
	slot chan struct{}
}

func New(dir string) *Cache {
	ctx, stop := context.WithCancel(context.Background())
	return &Cache{dir: dir, ctx: ctx, stop: stop, jobs: map[string]*State{}, slot: make(chan struct{}, 1)}
}

// Close cancels unfinished proxies and waits for their files to be removed.
func (c *Cache) Close() {
	c.stop()
	c.work.Wait()
}

// Useful reports whether a video is large enough to need a proxy.
func Useful(a project.Asset) bool {
	return a.Kind == project.KindVideo && a.Fingerprint != "" && min(a.Width, a.Height) > needsAbove
}

// name changes with the source's contents, so a replaced file never shows an old proxy.
func name(a project.Asset) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s %d v1", a.Fingerprint, ShortSide))
	return hex.EncodeToString(sum[:12]) + ".mp4"
}

// File returns a finished proxy, or an empty string.
func (c *Cache) File(a project.Asset) string {
	path := filepath.Join(c.dir, name(a))
	if _, err := os.Stat(path); err != nil || !Useful(a) {
		return ""
	}
	return path
}

// States lists the proxies of the assets that need one. With create set, missing
// ones are made in the background; source finds an asset's file.
func (c *Cache) States(assets []project.Asset, create bool, source func(project.Asset) (string, error)) []State {
	out := []State{}
	for _, a := range assets {
		if !Useful(a) {
			continue
		}
		if c.File(a) != "" {
			out = append(out, State{AssetID: a.ID, State: "ready"})
			continue
		}
		c.mu.Lock()
		job := c.jobs[name(a)]
		if job == nil && create && c.ctx.Err() == nil {
			job = &State{State: "queued"}
			c.jobs[name(a)] = job
			c.work.Go(func() { c.make(a, job, source) })
		}
		if job != nil {
			out = append(out, State{a.ID, job.State, job.Error})
		}
		c.mu.Unlock()
	}
	return out
}

func (c *Cache) make(a project.Asset, job *State, source func(project.Asset) (string, error)) {
	set := func(state string, err error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		job.State = state
		if err != nil {
			job.Error = err.Error()
		}
		if state == "ready" {
			delete(c.jobs, name(a))
		}
	}
	select {
	case c.slot <- struct{}{}:
		defer func() { <-c.slot }()
	case <-c.ctx.Done():
		return
	}
	set("making", nil)
	file, err := source(a)
	if err == nil {
		err = os.MkdirAll(c.dir, 0o700)
	}
	if err == nil {
		c.trim()
		err = encode(c.ctx, file, filepath.Join(c.dir, name(a)), a)
	}
	if err != nil {
		set("failed", err)
		return
	}
	set("ready", nil)
}

// encode keeps every frame and timestamp, with a keyframe twice a second so that
// seeking stays quick.
func encode(ctx context.Context, from, to string, a project.Asset) error {
	ffmpeg, err := media.Tool("ffmpeg")
	if err != nil {
		return err
	}
	scale := fmt.Sprintf("scale=-2:%d", ShortSide)
	if a.Width < a.Height {
		scale = fmt.Sprintf("scale=%d:-2", ShortSide)
	}
	part := to + ".part"
	defer os.Remove(part)
	for _, encoder := range [][]string{{"h264_qsv", "-global_quality", "27"}, {"h264_nvenc", "-cq", "27"}, {"h264_amf", "-b:v", "3M"}, {"libopenh264", "-b:v", "3M"}} {
		args := append([]string{"-nostdin", "-v", "error", "-y", "-hwaccel", "auto"}, media.SafeInput(from)...)
		args = append(args, "-map", "0:v:0", "-map", "0:a:0?", "-vf", scale+",format=nv12", "-fps_mode", "passthrough", "-c:v")
		args = append(append(args, encoder...), "-g", "15", "-bf", "0", "-c:a", "aac", "-b:a", "128k", "-ac", "2", "-movflags", "+faststart", "-f", "mp4", part)
		if encoder[0] == "libopenh264" {
			args[slices.Index(args, scale+",format=nv12")] = scale + ",format=yuv420p"
		}
		cmd := proc.Quiet(exec.CommandContext(ctx, ffmpeg, args...))
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err = cmd.Run(); err == nil {
			return os.Rename(part, to)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		text := strings.TrimSpace(stderr.String())
		err = fmt.Errorf("the proxy could not be made: %s", text[strings.LastIndexByte(text, '\n')+1:])
	}
	return err
}

// trim removes the proxies made longest ago once they take too much space.
func (c *Cache) trim() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	type file struct {
		path string
		os.FileInfo
	}
	var files []file
	var total int64
	for _, e := range entries {
		if info, err := e.Info(); err == nil && info.Mode().IsRegular() && filepath.Ext(e.Name()) == ".mp4" {
			files = append(files, file{filepath.Join(c.dir, e.Name()), info})
			total += info.Size()
		}
	}
	slices.SortFunc(files, func(a, b file) int { return cmp.Compare(a.ModTime().UnixNano(), b.ModTime().UnixNano()) })
	for _, f := range files {
		if total <= maxBytes {
			return
		}
		if os.Remove(f.path) == nil {
			total -= f.Size()
		}
	}
}
