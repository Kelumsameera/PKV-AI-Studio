package render

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"pkv-ai-studio/internal/disk"
	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/proc"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/workspace"
)

// Progress is one report from the engine.
type Progress struct {
	State       string `json:"state"`
	FramesDone  int64  `json:"framesDone"`
	FramesTotal int64  `json:"framesTotal"`
	// Encoder is the encoder really in use.
	Encoder string `json:"encoder,omitempty"`
	// Renderer is cpu, d3d11, or d3d11-shared if the encoder reads the GPU's pictures directly.
	Renderer string `json:"renderer,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Result describes a finished, verified export.
type Result struct {
	Output    string `json:"output"`
	Encoder   string `json:"encoder"`
	Renderer  string `json:"renderer"`
	ElapsedMS int64  `json:"elapsedMs"`
	// Note explains a change of encoder during the export.
	Note string `json:"note,omitempty"`
	File Report `json:"file"`
}

// Engine locates the worker: PKV_ENGINE_DIR, next to this program, or the build folder.
func Engine() (string, error) {
	var dirs []string
	if dir := os.Getenv("PKV_ENGINE_DIR"); dir != "" {
		dirs = []string{dir}
	} else {
		if exe, err := os.Executable(); err == nil {
			dirs = append(dirs, filepath.Dir(exe))
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			dirs = append(dirs, filepath.Join(local, "PKV-AI-Studio", "Build"))
		}
	}
	for _, dir := range dirs {
		if path, err := exec.LookPath(filepath.Join(dir, "pkv-render")); err == nil {
			return path, nil
		}
	}
	return "", errors.New("the render engine was not found; build it with scripts/build.ps1 or set PKV_ENGINE_DIR")
}

// ready checks every program an export needs, before any time is spent on it.
func ready() error {
	if _, err := Engine(); err != nil {
		return err
	}
	if _, err := media.Tool("ffprobe"); err != nil {
		return err
	}
	_, err := media.Tool("ffmpeg")
	return err
}

// Available reports whether the engine is installed and starts.
func Available(ctx context.Context) bool {
	path, err := Engine()
	if err != nil || ready() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return proc.Quiet(exec.CommandContext(ctx, path, "--version")).Run() == nil
}

// Export renders p to output and verifies the file before giving it its final name.
// An existing file is only replaced if overwrite is set.
func Export(ctx context.Context, p project.Project, o Options, resolve Resolver, output string, overwrite bool, report func(Progress)) (Result, error) {
	started := time.Now()
	ext := strings.ToLower(filepath.Ext(output))
	if ext != ".mp4" && ext != ".mov" {
		return Result{}, invalid("the output must end in .mp4 or .mov")
	}
	job, err := newPlan(p, o, resolve)
	if err != nil {
		return Result{}, err
	}
	if output, err = filepath.Abs(output); err != nil {
		return Result{}, err
	}
	for _, a := range p.Assets {
		if a.Path == "" {
			continue
		}
		// Also protects media this export does not use.
		if path, err := resolve(a.Path); err == nil && same(path, output) {
			return Result{}, invalid("the output would replace source media %s", output)
		}
	}
	if err := free(output, overwrite); err != nil {
		return Result{}, err
	}
	cleanPartials(output, ext)
	if err := room(filepath.Dir(output), job); err != nil {
		return Result{}, err
	}
	if err := ready(); err != nil {
		return Result{}, err
	}
	job.Output = partial(output, ext)
	defer os.Remove(job.Output)

	last, err := run(ctx, job, report)
	var note string
	if err != nil && ctx.Err() == nil && len(job.Encoders) > 1 && strings.HasPrefix(err.Error(), "encoding failed") && slices.ContainsFunc([]string{"_qsv", "_nvenc", "_amf"}, func(s string) bool { return strings.HasSuffix(last.Encoder, s) }) {
		// A driver can fail after opening; automatic mode then falls back to software.
		note = fmt.Sprintf("%s failed (%v), so the export was repeated in software", last.Encoder, err)
		codec, _, _ := strings.Cut(last.Encoder, "_")
		job.Encoders = softwareEncoders[codec]
		last, err = run(ctx, job, report)
	}
	if err != nil {
		return Result{}, err
	}
	file, err := Verify(ctx, job.Output)
	if err != nil {
		return Result{}, err
	}
	file.compare(job)
	if len(file.Problems) > 0 {
		return Result{}, fmt.Errorf("the exported file failed verification: %s", strings.Join(file.Problems, "; "))
	}
	if err := finalize(job.Output, output, overwrite); err != nil {
		// The name was taken or locked meanwhile. A finished export is never thrown away.
		wanted := output
		output = filepath.Join(filepath.Dir(output), workspace.Numbered(filepath.Base(output), func(name string) bool {
			_, err := os.Lstat(filepath.Join(filepath.Dir(wanted), name))
			return err == nil
		}))
		if finalize(job.Output, output, false) != nil {
			return Result{}, err
		}
		note = strings.TrimPrefix(note+"; "+filepath.Base(wanted)+" could not be written, so the export has another name", "; ")
	}
	return Result{Output: output, Encoder: last.Encoder, Renderer: last.Renderer, ElapsedMS: time.Since(started).Milliseconds(), Note: note, File: file}, nil
}

// Frame renders the picture at one timeline position and returns it as PNG.
func Frame(ctx context.Context, p project.Project, o Options, resolve Resolver, atUS int64) ([]byte, error) {
	o.StartUS, o.EndUS = 0, 0
	job, err := newPlan(p, o, resolve)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "pkv-frame-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if atUS < 0 || atUS > maxExportUS {
		return nil, invalid("invalid time %d", atUS)
	}
	job.Mode, job.StartUS, job.Frames, job.Output = "frame", atUS, 1, filepath.Join(dir, "frame.png")
	if _, err := run(ctx, job, nil); err != nil {
		return nil, err
	}
	return os.ReadFile(job.Output)
}

func run(ctx context.Context, job plan, report func(Progress)) (Progress, error) {
	var last Progress
	engine, err := Engine()
	if err != nil {
		return last, err
	}
	line, err := json.Marshal(job)
	if err != nil {
		return last, err
	}
	cmd := proc.Quiet(exec.CommandContext(ctx, engine))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return last, err
	}
	// Closing stdin asks the worker to stop; it is killed if it does not.
	cmd.Cancel = stdin.Close
	cmd.WaitDelay = 10 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return last, err
	}
	if err := cmd.Start(); err != nil {
		return last, err
	}
	// A worker that dies early closes the pipe; its exit explains more than this error.
	_, _ = stdin.Write(append(line, '\n'))
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var p Progress
		if json.Unmarshal(scanner.Bytes(), &p) == nil {
			last = p
			if report != nil {
				report(p)
			}
		}
	}
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return last, ctx.Err()
	case last.State == "done" && err == nil:
		return last, nil
	case last.State == "failed" && last.Error != "":
		return last, errors.New(last.Error)
	}
	return last, fmt.Errorf("the render engine stopped unexpectedly (%v) %s", err, strings.TrimSpace(stderr.String()))
}

// Estimate returns the bytes an export may need: the peak video rate, the
// audio rate and room for the container.
func (j plan) estimate() uint64 {
	seconds := float64(j.Frames) * float64(j.FPS.Den) / float64(j.FPS.Num)
	bits := float64(j.VideoBitrate)*1.5 + float64(j.AudioBitrate)
	return uint64(bits*seconds/8) + 16<<20
}

// minFree is kept free beyond the export, so Windows and other programs can work.
const minFree = 256 << 20

// room fails early when the disk cannot hold the export, instead of after
// minutes of rendering.
func room(dir string, j plan) error {
	free, err := disk.Free(dir)
	if err != nil {
		return nil // unknown: let the export try
	}
	if need := j.estimate() + minFree; free < need {
		return fmt.Errorf("not enough disk space in %s: the export needs about %d MB and %d MB must stay free, but only %d MB are free",
			dir, j.estimate()>>20, minFree>>20, free>>20)
	}
	return nil
}

// cleanPartials removes unfinished files that earlier exports to this name
// left when they were killed. Files younger than an hour may still be written.
func cleanPartials(output, ext string) {
	base := "." + strings.TrimSuffix(filepath.Base(output), filepath.Ext(output)) + "."
	list, _ := os.ReadDir(filepath.Dir(output))
	for _, e := range list {
		name := e.Name()
		if e.IsDir() || !strings.HasPrefix(name, base) || !strings.HasSuffix(name, ".partial"+ext) || len(name) != len(base)+8+len(".partial"+ext) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			_ = os.Remove(filepath.Join(filepath.Dir(output), name))
		}
	}
}

func partial(output, ext string) string {
	return filepath.Join(filepath.Dir(output), "."+strings.TrimSuffix(filepath.Base(output), filepath.Ext(output))+"."+rand.Text()[:8]+".partial"+ext)
}

func same(a, b string) bool {
	if a == "" {
		return false
	}
	x, errX := os.Stat(a)
	y, errY := os.Stat(b)
	return errX == nil && errY == nil && os.SameFile(x, y)
}

func free(output string, overwrite bool) error {
	info, err := os.Lstat(output)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return invalid("%s is not a regular file", output)
	}
	if !overwrite {
		return &edit.Error{Code: edit.CodeConflict, Message: output + " already exists"}
	}
	return nil
}

func finalize(from, to string, overwrite bool) error {
	if !overwrite {
		// Unlike a rename, a hard link can never replace a file that appeared meanwhile.
		if err := os.Link(from, to); err == nil {
			return nil // the partial name is removed by the caller
		}
		if err := free(to, false); err != nil {
			return err
		}
	}
	return os.Rename(from, to)
}
