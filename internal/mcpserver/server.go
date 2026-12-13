// Package mcpserver exposes the editing engine as Model Context Protocol tools.
package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"pkv-ai-studio/internal/captions"
	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/hardware"
	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/render"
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

type renderInput struct {
	projectInput
	render.Request
}

type captionsInput struct {
	Project string `json:"project" jsonschema:"project file, relative to the workspace"`
	Format  string `json:"format" jsonschema:"srt or vtt"`
}

type jobInput struct {
	ID string `json:"id" jsonschema:"job ID returned by render_start"`
}

type frameInput struct {
	Project   string `json:"project" jsonschema:"project file, relative to the workspace"`
	AtUS      int64  `json:"atUs" jsonschema:"timeline position in microseconds"`
	ShortSide int    `json:"shortSide,omitempty" jsonschema:"size of the shorter side in pixels, default 540"`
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
// The returned function cancels unfinished exports; call it before exiting.
func New(dir string, mediaDirs []string) (*mcp.Server, func(), error) {
	paths, err := workspace.New(dir, mediaDirs)
	if err != nil {
		return nil, nil, err
	}
	renders := render.NewQueue(paths)
	a := &access{paths}
	s := mcp.NewServer(&mcp.Implementation{Name: "pkv-ai-studio", Version: "0.1.0"}, &mcp.ServerOptions{
		Instructions: "Edit video projects. Times are integer microseconds. Create a project, import media, add tracks, then add clips. " +
			"Use edit_batch for several related changes: it is atomic. Check the picture with frame_render, then export with render_start and poll render_status until the state is done.",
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
	add(s, &mcp.Tool{Name: "project_recover", Description: "Restore a project file that no longer reads from its last good copy. The damaged file is kept beside it under a new name."},
		func(_ context.Context, in projectInput) (any, error) {
			path, err := a.Project(in.Project)
			if err != nil {
				return nil, err
			}
			return value(store.Recover(path))
		})
	add(s, &mcp.Tool{Name: "project_list", Description: "List the project files in the workspace.", Annotations: readOnly},
		func(context.Context, struct{}) (any, error) {
			list, err := store.List(a.Root())
			return map[string]any{"projects": list}, err
		})
	add(s, &mcp.Tool{Name: "catalog_list", Description: "List every effect, ready-made look, transition, speed ramp and numeric clip property with its limits.", Annotations: readOnly},
		func(context.Context, struct{}) (any, error) {
			return map[string]any{"effects": project.Effects, "looks": project.Presets, "transitions": project.Transitions, "ramps": project.Ramps, "properties": project.Properties}, nil
		})
	add(s, &mcp.Tool{Name: "captions_export", Description: "Return a project's captions as SRT or WebVTT text.", Annotations: readOnly},
		func(_ context.Context, in captionsInput) (any, error) {
			path, err := a.Project(in.Project)
			if err != nil {
				return nil, err
			}
			p, err := store.Load(path)
			if err != nil {
				return nil, err
			}
			text, err := captions.Write(captions.FromProject(p), in.Format)
			return map[string]any{"format": in.Format, "content": text}, err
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

	add(s, &mcp.Tool{Name: "render_start", Description: "Export a project to a video file in the workspace's exports folder. Returns at once with a job to poll."},
		func(_ context.Context, in renderInput) (any, error) {
			return value(renders.Start(in.Project, in.Request))
		})
	add(s, &mcp.Tool{Name: "render_status", Description: "Read the progress and result of an export.", Annotations: readOnly},
		func(_ context.Context, in jobInput) (any, error) { return value(renders.Job(in.ID)) })
	add(s, &mcp.Tool{Name: "render_cancel", Description: "Cancel an export. No partial file is kept."},
		func(_ context.Context, in jobInput) (any, error) { return value(renders.Cancel(in.ID)) })
	add(s, &mcp.Tool{Name: "export_verify", Description: "Decode a video file completely and report its format, frame count, audio peak, black picture and problems.", Annotations: readOnly},
		func(ctx context.Context, in mediaInput) (any, error) {
			path, err := a.Media(a.Root(), in.Path)
			if err != nil {
				return nil, err
			}
			return value(render.Verify(ctx, path))
		})
	mcp.AddTool(s, &mcp.Tool{Name: "frame_render", Description: "Draw one timeline position exactly as an export would and return it as a picture.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in frameInput) (*mcp.CallToolResult, any, error) {
			if in.ShortSide == 0 {
				in.ShortSide = 540
			}
			png, err := renders.Frame(ctx, in.Project, render.Options{ShortSide: in.ShortSide}, in.AtUS)
			if err != nil {
				return result(nil, err), nil, nil
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: png, MIMEType: "image/png"}}}, nil, nil
		})

	for _, d := range edit.Definitions() {
		if err := a.addOperation(s, d); err != nil {
			return nil, nil, err
		}
	}
	return s, renders.Close, nil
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
