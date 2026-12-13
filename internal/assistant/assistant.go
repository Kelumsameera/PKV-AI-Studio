// Package assistant turns plain-language requests into editing plans with a
// language model. A model only ever proposes editing operations: each plan is
// checked against a copy of the project and changes nothing until the user
// approves it. Models have no shell, file or network access.
package assistant

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/store"
)

const maxPlans = 50

// Provider describes one way to reach a model. Keys are never included.
type Provider struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Endpoint string `json:"endpoint,omitempty"`
	Model    string `json:"model,omitempty"`
	NeedsKey bool   `json:"needsKey"`
	HasKey   bool   `json:"hasKey"`
	// Local means the project never leaves this computer.
	Local bool `json:"local"`
	Limits
}

// Limits bound one request. Zero means the default.
type Limits struct {
	// ContextTokens is the context window a local model gets; by default it fits the prompt.
	ContextTokens int `json:"contextTokens,omitempty"`
	// MaxTokens caps the length of one answer (default 2048 locally, 32000 for Claude).
	MaxTokens int `json:"maxTokens,omitempty"`
	// TimeoutSeconds ends a plan that takes longer (default 900).
	TimeoutSeconds int `json:"timeoutSeconds,omitempty"`
}

func (l Limits) check() error {
	switch {
	case l.ContextTokens != 0 && (l.ContextTokens < 2048 || l.ContextTokens > 131072):
		return invalid("the context must be between 2048 and 131072 tokens")
	case l.MaxTokens != 0 && (l.MaxTokens < 256 || l.MaxTokens > 64000):
		return invalid("the answer limit must be between 256 and 64000 tokens")
	case l.TimeoutSeconds != 0 && (l.TimeoutSeconds < 30 || l.TimeoutSeconds > 3600):
		return invalid("the time limit must be between 30 and 3600 seconds")
	}
	return nil
}

type settings struct {
	Endpoint string `json:"endpoint,omitempty"`
	Model    string `json:"model,omitempty"`
	// Key is encrypted for the current Windows user.
	Key []byte `json:"key,omitempty"`
	Limits
}

type kind struct {
	name, endpoint, model, env string
	needsKey                   bool
	chat                       func(context.Context, connection, string, []message, func(string)) (string, Usage, error)
	models                     func(context.Context, connection) ([]string, error)
	warm                       func(context.Context, connection) (Warmth, error)
}

var order = []string{"ollama", "claude", "openai"}

var kinds = map[string]kind{
	"ollama": {name: "Ollama", endpoint: "http://127.0.0.1:11434", chat: ollamaChat, models: ollamaModels, warm: ollamaWarm},
	"claude": {name: "Claude", model: "claude-opus-5-5", env: "ANTHROPIC_API_KEY", needsKey: true, chat: claudeChat, models: claudeModels},
	"openai": {name: "OpenAI or compatible", endpoint: "https://api.openai.com/v1", env: "OPENAI_API_KEY", chat: openaiChat, models: openaiModels},
}

// connection is everything a provider needs for one call.
type connection struct {
	endpoint, model, key string
	Limits
	timeout time.Duration
}

// Change updates a provider. Nil fields stay as they are; an empty key removes the stored one.
type Change struct {
	Endpoint *string `json:"endpoint"`
	Model    *string `json:"model"`
	Key      *string `json:"key"`
	Limits   *Limits `json:"limits"`
}

type Service struct {
	dir   string
	mu    sync.Mutex
	plans []*Plan
}

// New keeps provider settings and the history in dir.
func New(dir string) *Service { return &Service{dir: dir} }

func invalid(format string, args ...any) error {
	return &edit.Error{Code: edit.CodeInvalid, Message: fmt.Sprintf(format, args...)}
}

func (s *Service) configPath() string { return filepath.Join(s.dir, "assistant.json") }

func (s *Service) load() (map[string]settings, error) {
	all := map[string]settings{}
	data, err := os.ReadFile(s.configPath())
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &all)
	}
	return all, err
}

func isLocal(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

func describe(id string, c settings) Provider {
	k := kinds[id]
	p := Provider{ID: id, Name: k.name, Endpoint: c.Endpoint, Model: c.Model, NeedsKey: k.needsKey, Limits: c.Limits}
	if p.Endpoint == "" {
		p.Endpoint = k.endpoint
	}
	if p.Model == "" {
		p.Model = k.model
	}
	p.Local = isLocal(p.Endpoint)
	p.HasKey = len(c.Key) > 0 || envKey(k, p.Endpoint) != ""
	if id == "openai" && !p.Local {
		p.NeedsKey = true
	}
	return p
}

// envKey reads a key from the environment, only for the provider's own service.
func envKey(k kind, endpoint string) string {
	if k.env == "" || endpoint != k.endpoint {
		return ""
	}
	return os.Getenv(k.env)
}

func (s *Service) Providers() ([]Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.load()
	if err != nil {
		return nil, err
	}
	var list []Provider
	for _, id := range order {
		list = append(list, describe(id, all[id]))
	}
	return list, nil
}

func (s *Service) Configure(id string, change Change) (Provider, error) {
	k, ok := kinds[id]
	if !ok {
		return Provider{}, invalid("unknown provider %q", id)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.load()
	if err != nil {
		return Provider{}, err
	}
	c := all[id]
	if change.Endpoint != nil {
		endpoint := strings.TrimRight(strings.TrimSpace(*change.Endpoint), "/")
		if endpoint != "" {
			if k.endpoint == "" {
				return Provider{}, invalid("%s has a fixed address", k.name)
			}
			u, err := url.Parse(endpoint)
			if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "https" && !(u.Scheme == "http" && isLocal(endpoint)) {
				return Provider{}, invalid("use an https address, or http for this computer")
			}
		}
		// A key saved for one service must never be sent to another.
		if endpoint != c.Endpoint {
			c.Key = nil
		}
		c.Endpoint = endpoint
	}
	if change.Limits != nil {
		if err := change.Limits.check(); err != nil {
			return Provider{}, err
		}
		c.Limits = *change.Limits
	}
	if change.Model != nil {
		c.Model = strings.TrimSpace(*change.Model)
	}
	if change.Key != nil {
		if c.Key, err = protect([]byte(strings.TrimSpace(*change.Key))); err != nil {
			return Provider{}, err
		}
	}
	all[id] = c
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return Provider{}, err
	}
	tmp := s.configPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return Provider{}, err
	}
	return describe(id, c), os.Rename(tmp, s.configPath())
}

func (s *Service) connect(id string) (kind, connection, error) {
	k, ok := kinds[id]
	if !ok {
		return k, connection{}, invalid("unknown provider %q", id)
	}
	s.mu.Lock()
	all, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return k, connection{}, err
	}
	p := describe(id, all[id])
	key, err := unprotect(all[id].Key)
	if err != nil {
		return k, connection{}, fmt.Errorf("read the saved key: %w", err)
	}
	c := connection{endpoint: p.Endpoint, model: p.Model, key: string(key), Limits: p.Limits, timeout: 15 * time.Minute}
	if p.TimeoutSeconds > 0 {
		c.timeout = time.Duration(p.TimeoutSeconds) * time.Second
	}
	if c.key == "" {
		c.key = envKey(k, p.Endpoint)
	}
	if p.NeedsKey && c.key == "" {
		return k, c, invalid("%s needs an API key. Add it in AI provider settings", k.name)
	}
	return k, c, nil
}

// Warm loads a local model ahead of the first request and reports where it runs.
func (s *Service) Warm(ctx context.Context, id string) (Warmth, error) {
	k, c, err := s.connect(id)
	if err != nil {
		return Warmth{}, err
	}
	if c.model == "" || k.warm == nil {
		return Warmth{Ready: c.model != ""}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	return k.warm(ctx, c)
}

// Models lists the models the provider offers. It also tests the connection.
func (s *Service) Models(ctx context.Context, id string) ([]string, error) {
	k, c, err := s.connect(id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	list, err := k.models(ctx, c)
	slices.Sort(list)
	return list, err
}

func (s *Service) remember(p *Plan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p.ID = rand.Text()
	s.plans = append(s.plans, p)
	if len(s.plans) > maxPlans {
		s.plans = s.plans[1:]
	}
}

// Apply saves an approved plan as one undoable edit. The plan must have been
// made for the project's current revision.
func (s *Service) Apply(ctx context.Context, project, path, id string, env edit.Env) (store.Outcome, error) {
	s.mu.Lock()
	i := slices.IndexFunc(s.plans, func(p *Plan) bool { return p.ID == id && p.Project == project })
	var plan *Plan
	if i >= 0 {
		plan = s.plans[i]
	}
	s.mu.Unlock()
	if plan == nil {
		return store.Outcome{}, &edit.Error{Code: edit.CodeNotFound, Message: "this plan is no longer available; create it again"}
	}
	out, err := store.Edit(ctx, path, env, store.Request{BaseRevision: &plan.Revision, Operations: plan.operations()})
	entry := Entry{Project: project, Provider: plan.Provider, Model: plan.Model, Prompt: plan.Prompt, Summary: plan.Summary, Operations: plan.operations()}
	if err != nil {
		entry.Error = err.Error()
	} else {
		entry.Revision = out.Revision
	}
	return out, errors.Join(err, s.record(entry))
}

// Entry is one line of the audit history: a plan the user approved.
type Entry struct {
	Time       time.Time        `json:"time"`
	Project    string           `json:"project"`
	Provider   string           `json:"provider"`
	Model      string           `json:"model"`
	Prompt     string           `json:"prompt"`
	Summary    string           `json:"summary"`
	Operations []edit.Operation `json:"operations"`
	Revision   int64            `json:"revision,omitempty"`
	Error      string           `json:"error,omitempty"`
}

func (s *Service) historyPath() string { return filepath.Join(s.dir, "assistant-history.jsonl") }

func (s *Service) record(e Entry) error {
	e.Time = time.Now().UTC()
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(s.historyPath(), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return errors.Join(err, f.Close())
}

// History lists a project's approved plans, newest first.
func (s *Service) History(project string) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := []Entry{}
	f, err := os.Open(s.historyPath())
	if errors.Is(err, fs.ErrNotExist) {
		return list, nil
	} else if err != nil {
		return nil, err
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 16<<20)
	for lines.Scan() {
		var e Entry
		if json.Unmarshal(lines.Bytes(), &e) == nil && e.Project == project {
			list = append(list, e)
		}
	}
	slices.Reverse(list)
	return list[:min(len(list), 50)], lines.Err()
}
