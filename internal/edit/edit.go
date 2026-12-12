// Package edit is the single implementation of every editing operation. All
// interfaces submit the same named JSON operations, applied as one transaction.
package edit

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
)

// Error codes are part of the machine-readable contract.
const (
	CodeInvalid  = "invalid_argument"
	CodeNotFound = "not_found"
	CodeConflict = "conflict"
	CodeRevision = "revision_mismatch"
	CodeLocked   = "track_locked"
	CodeMedia    = "media_error"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// Operation is the zero-based index of the failing operation in a batch.
	Operation *int `json:"operation,omitempty"`
}

func (e *Error) Error() string {
	if e.Operation != nil {
		return fmt.Sprintf("operation %d: %s", *e.Operation, e.Message)
	}
	return e.Message
}

func fail(code, format string, args ...any) error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Env supplies the outside world to operations that import media.
type Env struct {
	// ProjectDir is the base for relative media paths.
	ProjectDir string
	// CheckPath, when set, rejects files the caller may not read.
	CheckPath func(absolute string) error
	// Probe defaults to media.Probe.
	Probe func(context.Context, string) (project.Asset, error)
}

// Operation is one step of an editing script.
type Operation struct {
	Op     string          `json:"op"`
	Params json.RawMessage `json:"params,omitempty"`
}

type Result struct {
	Op string `json:"op"`
	// Value is the created or changed object, or null after a deletion.
	Value any `json:"value"`
}

type state struct {
	context.Context
	*project.Project
	env Env
}

// Definition describes an operation for capability discovery.
type Definition struct {
	Name        string
	Description string
	Params      reflect.Type
	apply       func(*state, json.RawMessage) (any, error)
}

// Schema is the JSON Schema of the operation's parameters.
func (d Definition) Schema() (*jsonschema.Schema, error) { return jsonschema.ForType(d.Params, nil) }

var (
	definitions []Definition
	byName      = map[string]Definition{}
)

// Definitions lists every operation in a stable order.
func Definitions() []Definition { return append([]Definition(nil), definitions...) }

func define[P any](name, description string, apply func(*state, P) (any, error)) {
	d := Definition{Name: name, Description: description, Params: reflect.TypeFor[P]()}
	d.apply = func(s *state, raw json.RawMessage) (any, error) {
		var params P
		if len(raw) > 0 {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&params); err != nil {
				return nil, fail(CodeInvalid, "%s: %v", name, err)
			}
		}
		return apply(s, params)
	}
	definitions = append(definitions, d)
	byName[name] = d
}

// Apply runs all operations against a copy of p and returns the new project with
// its revision advanced. On any error p is unchanged and nothing is returned.
func Apply(ctx context.Context, p project.Project, env Env, ops []Operation) (project.Project, []Result, error) {
	if len(ops) == 0 {
		return project.Project{}, nil, fail(CodeInvalid, "no operations were given")
	}
	next, err := p.Clone()
	if err != nil {
		return project.Project{}, nil, err
	}
	if env.Probe == nil {
		env.Probe = media.Probe
	}
	s := &state{Context: ctx, Project: &next, env: env}
	results := make([]Result, 0, len(ops))
	for i, op := range ops {
		value, err := applyOne(s, op)
		if err != nil {
			var e *Error
			if !errors.As(err, &e) {
				e = &Error{Code: CodeInvalid, Message: err.Error()}
			}
			return project.Project{}, nil, &Error{Code: e.Code, Message: e.Message, Operation: &i}
		}
		results = append(results, Result{Op: op.Op, Value: value})
	}
	next.Revision++
	return next, results, nil
}

func applyOne(s *state, op Operation) (any, error) {
	if err := s.Err(); err != nil {
		return nil, err
	}
	d, ok := byName[op.Op]
	if !ok {
		return nil, fail(CodeInvalid, "unknown operation %q", op.Op)
	}
	value, err := d.apply(s, op.Params)
	if err != nil {
		return nil, err
	}
	if err := s.Validate(); err != nil {
		return nil, fail(CodeInvalid, "%v", err)
	}
	if value == nil {
		return nil, nil
	}
	// Serialize now: later operations may change the object value points to.
	data, err := json.Marshal(value)
	return json.RawMessage(data), err
}

func newID(requested, prefix string) string {
	if requested != "" {
		return requested
	}
	var b [6]byte
	rand.Read(b[:]) // never fails, as documented by crypto/rand
	return prefix + "-" + hex.EncodeToString(b[:])
}

// importFile probes a file and records its path relative to the project if possible.
func (s *state) importFile(path string) (project.Asset, error) {
	if strings.TrimSpace(path) == "" {
		return project.Asset{}, fail(CodeInvalid, "path is required")
	}
	abs := filepath.FromSlash(path)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(s.env.ProjectDir, abs)
	}
	abs = filepath.Clean(abs)
	if s.env.CheckPath != nil {
		if err := s.env.CheckPath(abs); err != nil {
			return project.Asset{}, fail(CodeMedia, "%v", err)
		}
	}
	a, err := s.env.Probe(s, abs)
	if err != nil {
		return project.Asset{}, fail(CodeMedia, "%v", err)
	}
	a.Path = filepath.ToSlash(abs)
	if rel, err := filepath.Rel(s.env.ProjectDir, abs); err == nil && filepath.IsLocal(rel) {
		a.Path = filepath.ToSlash(rel)
	}
	return a, nil
}
