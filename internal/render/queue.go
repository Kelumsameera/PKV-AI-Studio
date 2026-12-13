package render

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/store"
	"pkv-ai-studio/internal/workspace"
)

// Job is one queued export. Jobs are kept until the program ends.
type Job struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	// Output is relative to the workspace.
	Output string `json:"output"`
	// State is queued, running, verifying, done, failed or cancelled.
	State       string    `json:"state"`
	FramesDone  int64     `json:"framesDone"`
	FramesTotal int64     `json:"framesTotal"`
	Encoder     string    `json:"encoder,omitempty"`
	Renderer    string    `json:"renderer,omitempty"`
	Error       string    `json:"error,omitempty"`
	Created     time.Time `json:"created"`
	// RemainingMS estimates the time left; it is absent until there is a basis for it.
	RemainingMS int64   `json:"remainingMs,omitempty"`
	Result      *Result `json:"result,omitempty"`

	cancel context.CancelFunc
}

const (
	exportFolder = "exports"
	maxJobs      = 100
)

// Queue runs exports one at a time, so they do not compete for the same hardware.
type Queue struct {
	paths *workspace.Access
	turn  chan struct{}
	mu    sync.Mutex
	jobs  []*Job
}

func NewQueue(paths *workspace.Access) *Queue {
	return &Queue{paths: paths, turn: make(chan struct{}, 1)}
}

// Request asks for an export into the workspace's exports folder.
type Request struct {
	Options
	File string `json:"file" jsonschema:"output file name ending in .mp4 or .mov; it is written to the workspace's exports folder, and numbered if it exists"`
}

func (q *Queue) resolver(projectPath string) Resolver {
	return func(path string) (string, error) { return q.paths.Media(filepath.Dir(projectPath), path) }
}

func (q *Queue) load(name string) (project.Project, string, error) {
	path, err := q.paths.Project(name)
	if err != nil {
		return project.Project{}, "", invalid("%v", err)
	}
	p, err := store.Load(path)
	return p, path, err
}

// Start queues an export of the project as it is now; later edits do not affect it.
func (q *Queue) Start(name string, r Request) (Job, error) {
	p, path, err := q.load(name)
	if err != nil {
		return Job{}, err
	}
	if err := workspace.FileName(r.File); err != nil {
		return Job{}, invalid("%v", err)
	}
	ext := filepath.Ext(r.File)
	if !strings.EqualFold(ext, ".mp4") && !strings.EqualFold(ext, ".mov") {
		return Job{}, invalid("the output must end in .mp4 or .mov")
	}
	resolve := q.resolver(path)
	plan, err := newPlan(p, r.Options, resolve)
	if err != nil {
		return Job{}, err
	}
	if err := ready(); err != nil {
		return Job{}, err
	}
	dir, err := q.paths.Folder(exportFolder)
	if err != nil {
		return Job{}, err
	}

	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.jobs) >= maxJobs {
		i := slices.IndexFunc(q.jobs, (*Job).over)
		if i < 0 {
			return Job{}, invalid("the render queue is full")
		}
		q.jobs = slices.Delete(q.jobs, i, i+1)
	}
	taken := func(file string) bool {
		_, err := os.Lstat(filepath.Join(dir, file))
		return err == nil || slices.ContainsFunc(q.jobs, func(j *Job) bool { return !j.over() && strings.EqualFold(filepath.Base(j.Output), file) })
	}
	file := workspace.Numbered(r.File, taken)
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{ID: "render-" + strings.ToLower(rand.Text()[:10]), Project: name, Output: exportFolder + "/" + file, State: "queued",
		FramesTotal: plan.Frames, Created: time.Now(), cancel: cancel}
	q.jobs = append(q.jobs, j)
	go q.run(ctx, j, p, r.Options, resolve, filepath.Join(dir, file))
	return *j, nil
}

func (j *Job) over() bool { return j.State == "done" || j.State == "failed" || j.State == "cancelled" }

func (q *Queue) run(ctx context.Context, j *Job, p project.Project, o Options, resolve Resolver, output string) {
	defer j.cancel()
	update := func(f func()) {
		q.mu.Lock()
		defer q.mu.Unlock()
		f()
	}
	select {
	case q.turn <- struct{}{}:
		defer func() { <-q.turn }()
	case <-ctx.Done():
		update(func() { j.State = "cancelled" })
		return
	}
	update(func() { j.State = "running" })
	var first time.Time
	var firstFrames int64
	result, err := Export(ctx, p, o, resolve, output, false, func(s Progress) {
		update(func() {
			if s.FramesDone < j.FramesDone || (first.IsZero() && s.FramesDone > 0) {
				first, firstFrames = time.Now(), s.FramesDone
			}
			j.FramesDone, j.Encoder, j.Renderer = s.FramesDone, s.Encoder, s.Renderer
			if done := s.FramesDone - firstFrames; done > 0 {
				j.RemainingMS = int64(float64(time.Since(first).Milliseconds()) / float64(done) * float64(s.FramesTotal-s.FramesDone))
			}
			if s.State == "done" {
				j.State, j.RemainingMS = "verifying", 0
			}
		})
	})
	update(func() {
		j.RemainingMS = 0
		switch {
		case ctx.Err() != nil && err != nil:
			j.State = "cancelled"
		case err != nil:
			j.State, j.Error = "failed", err.Error()
		default:
			j.Output = exportFolder + "/" + filepath.Base(result.Output)
			result.Output = j.Output
			j.State, j.Encoder, j.Renderer, j.Result = "done", result.Encoder, result.Renderer, &result
		}
	})
}

// Jobs lists every export, oldest first.
func (q *Queue) Jobs() []Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := make([]Job, len(q.jobs))
	for i, j := range q.jobs {
		list[i] = *j
	}
	return list
}

func (q *Queue) find(id string) (*Job, error) {
	for _, j := range q.jobs {
		if j.ID == id {
			return j, nil
		}
	}
	return nil, &edit.Error{Code: edit.CodeNotFound, Message: "there is no render job " + id}
}

func (q *Queue) Job(id string) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, err := q.find(id)
	if err != nil {
		return Job{}, err
	}
	return *j, nil
}

// Cancel stops a queued or running export and leaves no partial file.
func (q *Queue) Cancel(id string) (Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, err := q.find(id)
	if err != nil {
		return Job{}, err
	}
	j.cancel()
	return *j, nil
}

// Close cancels everything and waits briefly, so no worker or partial file is left.
func (q *Queue) Close() {
	q.mu.Lock()
	for _, j := range q.jobs {
		j.cancel()
	}
	q.mu.Unlock()
	for range 100 {
		if !slices.ContainsFunc(q.Jobs(), func(j Job) bool { return !j.over() }) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// File is the path of a finished export.
func (q *Queue) File(id string) (string, error) {
	j, err := q.Job(id)
	if err != nil {
		return "", err
	}
	if j.State != "done" {
		return "", &edit.Error{Code: edit.CodeNotFound, Message: "the export is not finished"}
	}
	path := filepath.Join(q.paths.Root(), filepath.FromSlash(j.Output))
	return path, q.paths.CheckMedia(path)
}

// Frame renders one picture of a workspace project as PNG.
func (q *Queue) Frame(ctx context.Context, name string, o Options, atUS int64) ([]byte, error) {
	p, path, err := q.load(name)
	if err != nil {
		return nil, err
	}
	return Frame(ctx, p, o, q.resolver(path), atUS)
}

// IsCancelled reports whether err came from a cancelled export.
func IsCancelled(err error) bool { return errors.Is(err, context.Canceled) }
