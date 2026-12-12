// Package mcpserver exposes the editing engine as Model Context Protocol tools.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/hardware"
	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/store"
	"pkv-ai-studio/internal/workspace"
)

type projectInput struct {
	Project string `json:"project" jsonschema:"project file, relative to the workspace"`
}

type createInput struct {
	Project string            `json:"project" jsonschema:"new project file ending in .json, relative to the workspace"`
	Name    string            `json:"name" jsonschema:"project name"`
	Width   int               `json:"width,omitempty" jsonschema:"output width, default 1920"`
	Height  int               `json:"height,omitempty" jsonschema:"output height, default 1080"`
	FPS     *project.Rational `json:"fps,omitempty" jsonschema:"frame rate, default 30/1"`
}

type mediaInput struct {
	Path string `json:"path" jsonschema:"media file, absolute or relative to the workspace"`
}

type batchInput struct {
	Project      string      `json:"project" jsonschema:"project file, relative to the workspace"`
	BaseRevision *int64      `json:"baseRevision,omitempty" jsonschema:"fail unless the project is at this revision"`
	DryRun       bool        `json:"dryRun,omitempty" jsonschema:"check the edit without saving it"`
	Operations   []batchStep `json:"operations" jsonschema:"steps applied in order; all succeed or none are saved"`
}

type batchStep struct {
	Op     string         `json:"op" jsonschema:"operation name such as clip.split; each matches a tool named with an underscore"`
	Params map[string]any `json:"params,omitempty" jsonschema:"the matching tool's parameters without project, baseRevision and dryRun"`
}

// New builds a server restricted to one workspace plus extra read-only media directories.
func New(dir string, mediaDirs []string) (*mcp.Server, error) {
	paths, err := workspace.New(dir, mediaDirs)
	if err != nil {
		return nil, err
	}
	a := &access{paths}
	s := mcp.NewServer(&mcp.Implementation{Name: "pkv-ai-studio", Version: "0.1.0"}, &mcp.ServerOptions{
		Instructions: "Edit video projects. Times are integer microseconds. Create a project, import media, add tracks, then add clips. " +
			"Use edit_batch for several related changes: it is atomic. Rendering is not available yet.",
	})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}

	add(s, &mcp.Tool{Name: "project_create", Description: "Create a project file. Existing files are never replaced."},
		func(_ context.Context, in createInput) (any, error) {
			path, err := a.Project(in.Project)
			if err != nil {
				return nil, err
			}
			p := project.New(in.Name)
			if in.Width != 0 {
				p.Settings.Width = in.Width
			}
			if in.Height != 0 {
				p.Settings.Height = in.Height
			}
			if in.FPS != nil {
				p.Settings.FPS = *in.FPS
			}
			return p, store.Create(path, p)
		})
	add(s, &mcp.Tool{Name: "project_inspect", Description: "Read a project's revision, settings, assets and timeline.", Annotations: readOnly},
		func(_ context.Context, in projectInput) (any, error) {
			path, err := a.Project(in.Project)
			if err != nil {
				return nil, err
			}
			return value(store.Load(path))
		})
	add(s, &mcp.Tool{Name: "undo", Description: "Undo the last saved edit."}, a.step(store.Undo))
	add(s, &mcp.Tool{Name: "redo", Description: "Redo the last undone edit."}, a.step(store.Redo))
	add(s, &mcp.Tool{Name: "media_inspect", Description: "Read a media file's kind, duration, resolution and audio presence.", Annotations: readOnly},
		func(ctx context.Context, in mediaInput) (any, error) {
			path, err := a.Media(a.Root(), in.Path)
			if err != nil {
				return nil, err
			}
			return value(media.Probe(ctx, path))
		})
	add(s, &mcp.Tool{Name: "hardware_detect", Description: "Test which hardware encoders work, using short real encodes. Takes several seconds.", Annotations: readOnly},
		func(ctx context.Context, _ struct{}) (any, error) { return value(hardware.Detect(ctx)) })
	add(s, &mcp.Tool{Name: "edit_batch", Description: "Apply several editing operations as one atomic, undoable transaction."},
		func(ctx context.Context, in batchInput) (any, error) {
			ops := make([]edit.Operation, len(in.Operations))
			for i, step := range in.Operations {
				raw, err := json.Marshal(step.Params)
				if err != nil {
					return nil, err
				}
				ops[i] = edit.Operation{Op: step.Op, Params: raw}
			}
			return a.edit(ctx, in.Project, store.Request{BaseRevision: in.BaseRevision, DryRun: in.DryRun, Operations: ops})
		})

	for _, d := range edit.Definitions() {
		if err := a.addOperation(s, d); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// addOperation turns an editing operation into a tool by adding the transaction
// fields to the operation's own parameter schema.
func (a *access) addOperation(s *mcp.Server, d edit.Definition) error {
	schema, err := d.Schema()
	if err != nil {
		return err
	}
	if schema.Properties == nil {
		schema.Properties = map[string]*jsonschema.Schema{}
	}
	schema.Properties["project"] = &jsonschema.Schema{Type: "string", Description: "project file, relative to the workspace"}
	schema.Properties["baseRevision"] = &jsonschema.Schema{Type: "integer", Description: "fail unless the project is at this revision"}
	schema.Properties["dryRun"] = &jsonschema.Schema{Type: "boolean", Description: "check the edit without saving it"}
	schema.Required = append(schema.Required, "project")
	schema.PropertyOrder = nil
	s.AddTool(&mcp.Tool{Name: strings.ReplaceAll(d.Name, ".", "_"), Description: d.Description, InputSchema: schema},
		func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			fields := map[string]json.RawMessage{}
			var common struct {
				Project      string `json:"project"`
				BaseRevision *int64 `json:"baseRevision"`
				DryRun       bool   `json:"dryRun"`
			}
			err := json.Unmarshal(req.Params.Arguments, &fields)
			if err == nil {
				err = json.Unmarshal(req.Params.Arguments, &common)
			}
			if err != nil {
				return result(nil, &edit.Error{Code: edit.CodeInvalid, Message: err.Error()}), nil
			}
			for _, name := range []string{"project", "baseRevision", "dryRun"} {
				delete(fields, name)
			}
			params, err := json.Marshal(fields)
			if err != nil {
				return nil, err
			}
			return result(a.edit(ctx, common.Project, store.Request{BaseRevision: common.BaseRevision, DryRun: common.DryRun,
				Operations: []edit.Operation{{Op: d.Name, Params: params}}})), nil
		})
	return nil
}

func add[In any](s *mcp.Server, t *mcp.Tool, handle func(context.Context, In) (any, error)) {
	mcp.AddTool(s, t, func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		return result(handle(ctx, in)), nil, nil
	})
}

func value[T any](v T, err error) (any, error) { return v, err }

// result reports failures as structured errors the calling model can act on.
func result(v any, err error) *mcp.CallToolResult {
	if err != nil {
		var e *edit.Error
		if !errors.As(err, &e) {
			e = &edit.Error{Code: "failed", Message: err.Error()}
		}
		v = map[string]any{"error": e}
	}
	data, marshalErr := json.Marshal(v)
	if marshalErr != nil {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: marshalErr.Error()}}}
	}
	return &mcp.CallToolResult{IsError: err != nil, StructuredContent: json.RawMessage(data),
		Content: []mcp.Content{&mcp.TextContent{Text: string(data)}}}
}

type access struct{ *workspace.Access }

func (a *access) step(step func(string) (project.Project, error)) func(context.Context, projectInput) (any, error) {
	return func(_ context.Context, in projectInput) (any, error) {
		path, err := a.Project(in.Project)
		if err != nil {
			return nil, err
		}
		return value(step(path))
	}
}

func (a *access) edit(ctx context.Context, name string, req store.Request) (any, error) {
	path, err := a.Project(name)
	if err != nil {
		return nil, err
	}
	return value(store.Edit(ctx, path, edit.Env{CheckPath: a.CheckMedia}, req))
}
