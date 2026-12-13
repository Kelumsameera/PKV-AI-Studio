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
	"strconv"
	"strings"
	"sync"
	"time"

	"pkv-ai-studio/internal/assistant"
	"pkv-ai-studio/internal/captions"
	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/hardware"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/proxy"
	"pkv-ai-studio/internal/render"
	"pkv-ai-studio/internal/store"
	"pkv-ai-studio/internal/workspace"
)

const (
	maxJSONBody = 8 << 20
	maxUpload   = 8 << 30
	mediaFolder = "media"
)

// Options are the parts of the application the API exposes.
type Options struct {
	Paths     *workspace.Access
	Renders   *render.Queue
	Assistant *assistant.Service
	// Proxies, when set, holds preview copies of large videos.
	Proxies *proxy.Cache
	// Token authorizes every API request.
	Token string
	// Origins lists the browser origins allowed to call the API.
	Origins []string
	// UI, when set, is the built interface. LaunchKey opens it once and gives the
	// browser a session cookie, so the token never reaches frontend code.
	UI        fs.FS
	LaunchKey string
}

// The cookie is out of reach of scripts and other sites.
const sessionCookie = "pkv_session"

type Server struct {
	Options
	launch sync.Once

	hardwareMu sync.Mutex
	hardware   *hardware.Report
}

// New builds the API. Every request needs the bearer token, and browser requests
// must come from one of the listed origins.
func New(o Options) http.Handler {
	s := &Server{Options: o}
	renders := o.Renders
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handle(func(r *http.Request) (any, error) {
		return map[string]any{"status": "ok", "schemaVersion": project.CurrentVersion, "renderEngine": render.Available(r.Context())}, nil
	}))
	mux.HandleFunc("GET /api/hardware", s.handle(s.detect))
	mux.HandleFunc("GET /api/operations", s.handle(operations))
	mux.HandleFunc("GET /api/projects", s.handle(func(*http.Request) (any, error) { return value(store.List(s.Paths.Root())) }))
	mux.HandleFunc("POST /api/projects", s.handle(s.create))
	mux.HandleFunc("GET /api/projects/{name}", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Load(path))
	})))
	mux.HandleFunc("POST /api/projects/{name}/edit", s.handle(s.withProject(s.edit)))
	mux.HandleFunc("POST /api/projects/{name}/undo", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Undo(path))
	})))
	mux.HandleFunc("POST /api/projects/{name}/recover", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Recover(path))
	})))
	mux.HandleFunc("POST /api/projects/{name}/redo", s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		return value(store.Redo(path))
	})))
	mux.HandleFunc("GET /api/projects/{name}/media/{asset}", s.serveMedia)
	mux.HandleFunc("GET /api/projects/{name}/proxies", s.proxies(false))
	mux.HandleFunc("POST /api/projects/{name}/proxies", s.proxies(true))
	mux.HandleFunc("PUT /api/uploads/{name}", s.handle(s.upload))
	mux.HandleFunc("GET /api/projects/{name}/frame", s.serveFrame)
	mux.HandleFunc("POST /api/projects/{name}/renders", s.handle(func(r *http.Request) (any, error) {
		var in render.Request
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return value(renders.Start(r.PathValue("name"), in))
	}))
	mux.HandleFunc("GET /api/renders", s.handle(func(*http.Request) (any, error) { return renders.Jobs(), nil }))
	mux.HandleFunc("POST /api/renders/{id}/cancel", s.handle(func(r *http.Request) (any, error) {
		return value(renders.Cancel(r.PathValue("id")))
	}))
	mux.HandleFunc("GET /api/renders/{id}/file", func(w http.ResponseWriter, r *http.Request) {
		path, err := renders.File(r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		http.ServeFile(w, r, path)
	})
	mux.HandleFunc("GET /api/projects/{name}/captions", s.serveCaptions)
	mux.HandleFunc("GET /api/assistant/providers", s.handle(func(*http.Request) (any, error) { return value(s.Assistant.Providers()) }))
	mux.HandleFunc("PUT /api/assistant/providers/{id}", s.handle(func(r *http.Request) (any, error) {
		var change assistant.Change
		if err := decode(r, &change); err != nil {
			return nil, err
		}
		return value(s.Assistant.Configure(r.PathValue("id"), change))
	}))
	mux.HandleFunc("POST /api/assistant/providers/{id}/warm", s.handle(func(r *http.Request) (any, error) {
		return value(s.Assistant.Warm(r.Context(), r.PathValue("id")))
	}))
	mux.HandleFunc("GET /api/assistant/providers/{id}/models", s.handle(func(r *http.Request) (any, error) {
		return value(s.Assistant.Models(r.Context(), r.PathValue("id")))
	}))
	mux.HandleFunc("GET /api/projects/{name}/assistant/history", s.handle(func(r *http.Request) (any, error) {
		return value(s.Assistant.History(r.PathValue("name")))
	}))
	mux.HandleFunc("POST /api/projects/{name}/assistant/plans", s.streamPlan)
	mux.HandleFunc("POST /api/projects/{name}/assistant/plans/{id}/apply", s.handle(s.withProject(func(r *http.Request, path string) (any, error) {
		return value(s.Assistant.Apply(r.Context(), r.PathValue("name"), path, r.PathValue("id"), edit.Env{CheckPath: s.Paths.CheckMedia}))
	})))
	if o.UI == nil {
		return s.guard(mux)
	}
	root := http.NewServeMux()
	root.Handle("/api/", mux)
	root.HandleFunc("GET /launch", s.serveLaunch)
	files := http.FileServerFS(o.UI)
	root.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; media-src 'self' blob: data:; font-src 'self' data:; connect-src 'self' blob: data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'")
		files.ServeHTTP(w, r)
	})
	return s.guard(root)
}

// serveLaunch exchanges the one-time key for a session cookie.
func (s *Server) serveLaunch(w http.ResponseWriter, r *http.Request) {
	ok := false
	if same(r.URL.Query().Get("key"), s.LaunchKey) {
		s.launch.Do(func() { ok = true })
	}
	if !ok {
		writeError(w, http.StatusForbidden, "forbidden", "start PKV AI Studio again to open this page")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: s.Token, Path: "/api", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func same(given, wanted string) bool {
	return wanted != "" && subtle.ConstantTimeCompare([]byte(given), []byte(wanted)) == 1
}

func (s *Server) authorized(r *http.Request) bool {
	if same(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), s.Token) {
		return true
	}
	c, err := r.Cookie(sessionCookie)
	return s.UI != nil && err == nil && same(c.Value, s.Token)
}

// streamPlan answers with one JSON event per line, ending in a plan or an error.
// Closing the connection cancels the model.
func (s *Server) streamPlan(w http.ResponseWriter, r *http.Request) {
	var ask assistant.Ask
	var p project.Project
	path, err := s.Paths.Project(r.PathValue("name"))
	if err != nil {
		err = invalid("%v", err)
	} else if err = decode(r, &ask); err == nil {
		p, err = store.Load(path)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	out, flush := json.NewEncoder(w), http.NewResponseController(w)
	emit := func(e assistant.Event) {
		_ = out.Encode(e)
		_ = flush.Flush()
	}
	plan, err := s.Assistant.Plan(r.Context(), r.PathValue("name"), p, edit.Env{ProjectDir: filepath.Dir(path), CheckPath: s.Paths.CheckMedia}, ask, emit)
	if err != nil {
		emit(assistant.Event{Type: "error", Text: err.Error()})
		return
	}
	emit(assistant.Event{Type: "plan", Plan: plan})
}

// serveCaptions downloads the captions as a subtitle file.
func (s *Server) serveCaptions(w http.ResponseWriter, r *http.Request) {
	path, err := s.Paths.Project(r.PathValue("name"))
	if err != nil {
		fail(w, invalid("%v", err))
		return
	}
	p, err := store.Load(path)
	if err != nil {
		fail(w, err)
		return
	}
	format := r.URL.Query().Get("format")
	text, err := captions.Write(captions.FromProject(p), format)
	if err != nil {
		fail(w, invalid("%v", err))
		return
	}
	name := strings.TrimSuffix(r.PathValue("name"), filepath.Ext(r.PathValue("name"))) + "." + format
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	_, _ = io.WriteString(w, text)
}

// guard blocks DNS rebinding, cross-site requests and unauthenticated clients.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		origin := r.Header.Get("Origin")
		switch {
		case host != "127.0.0.1" && host != "localhost":
			writeError(w, http.StatusForbidden, "forbidden", "unexpected host")
		case origin != "" && !slices.Contains(s.Origins, origin), r.Header.Get("Sec-Fetch-Site") == "cross-site":
			writeError(w, http.StatusForbidden, "forbidden", "unexpected origin")
		case strings.HasPrefix(r.URL.Path, "/api/") && !s.authorized(r):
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
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	}
}

// fail answers with the HTTP status that matches an error.
func fail(w http.ResponseWriter, err error) {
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

func (s *Server) create(r *http.Request) (any, error) {
	var in struct {
		File     string            `json:"file"`
		Name     string            `json:"name"`
		Settings *project.Settings `json:"settings"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	path, err := s.Paths.Project(in.File)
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
		path, err := s.Paths.Project(r.PathValue("name"))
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
	return value(store.Edit(r.Context(), path, edit.Env{CheckPath: s.Paths.CheckMedia}, req))
}

// serveMedia streams an imported asset with range support for seeking.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	path, err := s.Paths.Project(r.PathValue("name"))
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
	file, err := s.Paths.Media(filepath.Dir(path), a.Path)
	if err != nil {
		writeError(w, http.StatusForbidden, edit.CodeMedia, err.Error())
		return
	}
	if r.URL.Query().Has("proxy") && s.Proxies != nil {
		if small := s.Proxies.File(*a); small != "" {
			file = small
		}
	}
	http.ServeFile(w, r, file)
}

// proxies reports the preview copies of large videos and, when asked to, makes them.
func (s *Server) proxies(create bool) http.HandlerFunc {
	return s.handle(s.withProject(func(_ *http.Request, path string) (any, error) {
		p, err := store.Load(path)
		if err != nil || s.Proxies == nil {
			return []proxy.State{}, err
		}
		return s.Proxies.States(p.Assets, create, func(a project.Asset) (string, error) {
			return s.Paths.Media(filepath.Dir(path), a.Path)
		}), nil
	}))
}

// serveFrame draws one timeline position exactly as an export would.
func (s *Server) serveFrame(w http.ResponseWriter, r *http.Request) {
	at, err := strconv.ParseInt(r.URL.Query().Get("atUs"), 10, 64)
	if err != nil {
		fail(w, invalid("atUs must be a time in microseconds"))
		return
	}
	size := 0
	if v := r.URL.Query().Get("shortSide"); v != "" {
		if size, err = strconv.Atoi(v); err != nil {
			fail(w, invalid("shortSide must be a number of pixels"))
			return
		}
	}
	png, err := s.Renders.Frame(r.Context(), r.PathValue("name"), render.Options{ShortSide: size}, at)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

// upload stores a browser-selected file in the workspace's media folder and
// returns its path for media.import. Existing files are never replaced.
func (s *Server) upload(r *http.Request) (any, error) {
	name := r.PathValue("name")
	if err := workspace.FileName(name); err != nil {
		return nil, invalid("%v", err)
	}
	dir, err := s.Paths.Folder(mediaFolder)
	if err != nil {
		return nil, err
	}
	var f *os.File
	workspace.Numbered(name, func(candidate string) bool {
		f, err = os.OpenFile(filepath.Join(dir, candidate), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		return errors.Is(err, fs.ErrExist)
	})
	if err != nil {
		return nil, err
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
