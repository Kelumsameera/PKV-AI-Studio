// Package api serves the editing engine over loopback HTTP for the desktop UI.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/hardware"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/store"
	"pkv-ai-studio/internal/workspace"
)

const (
	maxJSONBody = 8 << 20
	maxUpload   = 8 << 30
	mediaFolder = "media"
)

type Server struct {
	paths   *workspace.Access
	token   string
	origins []string

	hardwareMu sync.Mutex
	hardware   *hardware.Report
}

// New builds the API. Every request needs the bearer token, and browser requests
// must come from one of the listed origins.
func New(paths *workspace.Access, token string, origins []string) http.Handler {
	s := &Server{paths: paths, token: token, origins: origins}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handle(func(*http.Request) (any, error) {
		return map[string]any{"status": "ok", "schemaVersion": project.CurrentVersion, "renderEngine": false}, nil
	}))
	mux.HandleFunc("GET /api/hardware", s.handle(s.detect))
	mux.HandleFunc("GET /api/operations", s.handle(operations))
	mux.HandleFunc("GET /api/projects", s.handle(s.list))
	mux.HandleFunc("POST /api/projects", s.handle(s.create))
	mux.HandleFunc("GET /api/projects/{name}", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Load(path))
	})))
	mux.HandleFunc("POST /api/projects/{name}/edit", s.handle(s.withProject(s.edit)))
	mux.HandleFunc("POST /api/projects/{name}/undo", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Undo(path))
	})))
	mux.HandleFunc("POST /api/projects/{name}/redo", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Redo(path))
	})))
	mux.HandleFunc("GET /api/projects/{name}/media/{asset}", s.serveMedia)
	mux.HandleFunc("PUT /api/uploads/{name}", s.handle(s.upload))
	return s.guard(mux)
}

// guard blocks DNS rebinding, cross-site requests and unauthenticated clients.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		origin := r.Header.Get("Origin")
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch {
		case host != "127.0.0.1" && host != "localhost":
			writeError(w, http.StatusForbidden, "forbidden", "unexpected host")
		case origin != "" && !slices.Contains(s.origins, origin), r.Header.Get("Sec-Fetch-Site") == "cross-site":
			writeError(w, http.StatusForbidden, "forbidden", "unexpected origin")
		case subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1:
			writeError(w, http.StatusUnauthorized, "unauthorized", "a bearer token is required")
		default:
			w.Header().Set("X-Content-Type-Options", "nosniff")
			next.ServeHTTP(w, r)
		}
	})
}

func (s *Server) handle(f func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := f(r)
		if err != nil {
			status, code := http.StatusInternalServerError, "failed"
			var e *edit.Error
			if errors.As(err, &e) {
				status, code = http.StatusUnprocessableEntity, e.Code
				switch e.Code {
				case edit.CodeNotFound:
					status = http.StatusNotFound
				case edit.CodeConflict, edit.CodeRevision:
					status = http.StatusConflict
				}
			} else if errors.Is(err, fs.ErrNotExist) {
				status, code = http.StatusNotFound, edit.CodeNotFound
			}
			writeError(w, status, code, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, v)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": edit.Error{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func value[T any](v T, err error) (any, error) { return v, err }

func invalid(format string, args ...any) error {
	return &edit.Error{Code: edit.CodeInvalid, Message: fmt.Sprintf(format, args...)}
}

func decode(r *http.Request, v any) error {
	if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
		return invalid("Content-Type must be application/json")
	}
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return invalid("invalid request: %v", err)
	}
	return nil
}

// detect runs the encoder probes once; add ?refresh=1 to repeat them.
func (s *Server) detect(r *http.Request) (any, error) {
	s.hardwareMu.Lock()
	defer s.hardwareMu.Unlock()
	if s.hardware == nil || r.URL.Query().Get("refresh") != "" {
		report, err := hardware.Detect(r.Context())
		if err != nil {
			return nil, err
		}
		s.hardware = &report
	}
	return s.hardware, nil
}

func operations(*http.Request) (any, error) {
	type item struct {
		Op          string `json:"op"`
		Description string `json:"description"`
		Params      any    `json:"params"`
	}
	var items []item
	for _, d := range edit.Definitions() {
		schema, err := d.Schema()
		if err != nil {
			return nil, err
		}
		items = append(items, item{d.Name, d.Description, schema})
	}
	return items, nil
}

func (s *Server) list(*http.Request) (any, error) {
	type item struct {
		File     string           `json:"file"`
		Name     string           `json:"name"`
		Modified time.Time        `json:"modified"`
		Settings project.Settings `json:"settings"`
	}
	found, err := os.ReadDir(s.paths.Root())
	if err != nil {
		return nil, err
	}
	items := []item{}
	for _, f := range found {
		if f.IsDir() || !strings.EqualFold(filepath.Ext(f.Name()), ".json") || strings.HasPrefix(f.Name(), ".") {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		// Other JSON files in the folder are simply not projects.
		if p, err := store.Load(filepath.Join(s.paths.Root(), f.Name())); err == nil {
			items = append(items, item{f.Name(), p.Name, info.ModTime(), p.Settings})
		}
	}
	slices.SortFunc(items, func(a, b item) int { return b.Modified.Compare(a.Modified) })
	return items, nil
}

func (s *Server) create(r *http.Request) (any, error) {
	var in struct {
		File     string            `json:"file"`
		Name     string            `json:"name"`
		Settings *project.Settings `json:"settings"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	path, err := s.paths.Project(in.File)
	if err != nil {
		return nil, invalid("%v", err)
	}
	p := project.New(in.Name)
	if in.Settings != nil {
		p.Settings = *in.Settings
	}
	if err := p.Validate(); err != nil {
		return nil, invalid("%v", err)
	}
	return p, store.Create(path, p)
}

func (s *Server) withProject(f func(*http.Request, string) (any, error)) func(*http.Request) (any, error) {
	return func(r *http.Request) (any, error) {
		path, err := s.paths.Project(r.PathValue("name"))
		if err != nil {
			return nil, invalid("%v", err)
		}
		return f(r, path)
	}
}

func (s *Server) edit(r *http.Request, path string) (any, error) {
	var req store.Request
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	return value(store.Edit(r.Context(), path, edit.Env{CheckPath: s.paths.CheckMedia}, req))
}

// serveMedia streams an imported asset with range support for seeking.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	path, err := s.paths.Project(r.PathValue("name"))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, edit.CodeInvalid, err.Error())
		return
	}
	p, err := store.Load(path)
	if err != nil {
		writeError(w, http.StatusNotFound, edit.CodeNotFound, err.Error())
		return
	}
	a := p.Asset(r.PathValue("asset"))
	if a == nil || a.Path == "" {
		writeError(w, http.StatusNotFound, edit.CodeNotFound, "the asset is missing or offline")
		return
	}
	// A project file is untrusted input: its paths get the same check as imports.
	file, err := s.paths.Media(filepath.Dir(path), a.Path)
	if err != nil {
		writeError(w, http.StatusForbidden, edit.CodeMedia, err.Error())
		return
	}
	http.ServeFile(w, r, file)
}

// upload stores a browser-selected file in the workspace's media folder and
// returns its path for media.import. Existing files are never replaced.
func (s *Server) upload(r *http.Request) (any, error) {
	name := r.PathValue("name")
	if name != filepath.Base(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, `<>:"|?*\/`) || strings.HasPrefix(name, ".") {
		return nil, invalid("invalid file name %q", name)
	}
	dir := filepath.Join(s.paths.Root(), mediaFolder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := s.paths.CheckMedia(dir); err != nil {
		return nil, err
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	var f *os.File
	for i := 1; ; i++ {
		candidate := name
		if i > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		var err error
		f, err = os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) || i == 1000 {
			return nil, err
		}
	}
	size, err := io.Copy(f, http.MaxBytesReader(nil, r.Body, maxUpload))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return nil, err
	}
	return map[string]any{"path": filepath.ToSlash(f.Name()), "sizeBytes": size}, nil
}

// Serve runs the API until ctx is cancelled.
func Serve(ctx context.Context, l net.Listener, h http.Handler) error {
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	stop := context.AfterFunc(ctx, func() {
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(grace)
	})
	defer stop()
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
