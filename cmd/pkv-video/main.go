// Command pkv-video edits PKV AI Studio projects without a user interface.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/hardware"
	"pkv-ai-studio/internal/media"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/store"
)

// Exit codes: 1 runtime failure, 2 incorrect usage, 3 rejected edit,
// 4 conflict with another change to the project.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

type usageError struct{ error }

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	a := &app{}
	root := a.command()
	root.SetArgs(args)
	root.SetIn(stdin)
	root.SetOut(stdout)
	root.SetErr(stderr)
	// Cobra reports unknown commands and wrong arguments before any RunE.
	for _, c := range allCommands(root) {
		if check := c.Args; check != nil {
			c.Args = func(c *cobra.Command, args []string) error {
				if err := check(c, args); err != nil {
					return usageError{err}
				}
				return nil
			}
		}
	}
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageError{err} })
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	code := 1
	var rejected *edit.Error
	switch {
	// Cobra has no typed error for missing flags.
	case errors.As(err, &usageError{}), strings.HasPrefix(err.Error(), "required flag"):
		code = 2
	case errors.As(err, &rejected) && (rejected.Code == edit.CodeConflict || rejected.Code == edit.CodeRevision):
		code = 4
	case rejected != nil:
		code = 3
	}
	if a.json {
		if rejected == nil {
			rejected = &edit.Error{Code: map[int]string{1: "failed", 2: "usage"}[code], Message: err.Error()}
		}
		_ = json.NewEncoder(stderr).Encode(map[string]any{"error": rejected})
	} else {
		fmt.Fprintln(stderr, "error:", err)
	}
	return code
}

func allCommands(c *cobra.Command) []*cobra.Command {
	all := []*cobra.Command{c}
	for _, sub := range c.Commands() {
		all = append(all, allCommands(sub)...)
	}
	return all
}

type app struct{ json bool }

// print writes v as JSON, or calls human for readable output.
func (a *app) print(c *cobra.Command, v any, human func(io.Writer)) error {
	if a.json || human == nil {
		enc := json.NewEncoder(c.OutOrStdout())
		enc.SetIndent("", "  ")
		return enc.Encode(v)
	}
	human(c.OutOrStdout())
	return nil
}

func group(name, short string, children ...*cobra.Command) *cobra.Command {
	c := &cobra.Command{Use: name, Short: short, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return usageError{fmt.Errorf("%s requires a subcommand; see --help", c.CommandPath())}
		}}
	c.AddCommand(children...)
	return c
}

func (a *app) command() *cobra.Command {
	root := group("pkv-video", "Edit PKV AI Studio video projects")
	root.SilenceUsage, root.SilenceErrors = true, true
	root.PersistentFlags().BoolVar(&a.json, "json", false, "write machine-readable output")

	groups := map[string]*cobra.Command{
		"project":    group("project", "Create and inspect projects", a.projectCreate(), a.projectInspect(), a.projectValidate(), a.projectRecover()),
		"media":      group("media", "Import and inspect source media", a.mediaInspect()),
		"timeline":   group("timeline", "Inspect the timeline", a.timelineInspect()),
		"settings":   group("settings", "Change output settings"),
		"track":      group("track", "Edit tracks"),
		"clip":       group("clip", "Edit clips"),
		"text":       group("text", "Add titles"),
		"effect":     group("effect", "List and change effects", a.choices("effects", project.Effects)),
		"transition": group("transition", "List and change transitions", a.choices("transitions", project.Transitions)),
		"look":       group("look", "List and apply ready-made looks", a.looks()),
		"marker":     group("marker", "Mark places and beats on the timeline"),
		"ramp":       group("ramp", "List speed ramps for clip speed", a.ramps()),
		"captions":   group("captions", "Import and export subtitles", a.captionsImport(), a.captionsExport()),
		"keyframe":   group("keyframe", "Animate clip properties", a.properties()),
		"script":     group("script", "Run editing scripts", a.script("validate", true), a.script("execute", false), a.scriptOperations()),
		"export":     group("export", "Check exported files", a.exportVerify()),
		"preview":    group("preview", "Render preview pictures", a.previewFrame()),
		"hardware":   group("hardware", "Check hardware acceleration", a.hardwareDetect()),
	}
	a.addOperations(groups)
	for _, g := range groups {
		root.AddCommand(g)
	}
	root.AddCommand(a.render(), a.history("undo", store.Undo), a.history("redo", store.Redo))
	return root
}

func (a *app) projectCreate() *cobra.Command {
	var name, fps string
	var width, height int
	c := &cobra.Command{Use: "create <project>", Short: "Create a project file", Args: cobra.ExactArgs(1)}
	d := project.DefaultSettings()
	c.Flags().StringVar(&name, "name", "", "project name (default: the file name)")
	c.Flags().IntVar(&width, "width", d.Width, "output width")
	c.Flags().IntVar(&height, "height", d.Height, "output height")
	c.Flags().StringVar(&fps, "fps", "30", "frame rate, for example 30 or 30000/1001")
	c.RunE = func(c *cobra.Command, args []string) error {
		if name == "" {
			base := filepath.Base(args[0])
			name = base[:len(base)-len(filepath.Ext(base))]
		}
		rate, err := project.ParseRational(fps)
		if err != nil {
			return usageError{err}
		}
		p := project.New(name)
		p.Settings.Width, p.Settings.Height, p.Settings.FPS = width, height, rate
		if err := store.Create(args[0], p); err != nil {
			return err
		}
		return a.print(c, p, func(w io.Writer) { fmt.Fprintf(w, "Created %s\n", args[0]) })
	}
	return c
}

func (a *app) projectInspect() *cobra.Command {
	return &cobra.Command{Use: "inspect <project>", Short: "Show settings, assets and the timeline", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			p, err := store.Load(args[0])
			if err != nil {
				return err
			}
			return a.print(c, p, func(w io.Writer) {
				fmt.Fprintf(w, "%s: revision %d, %dx%d at %s fps\n", p.Name, p.Revision, p.Settings.Width, p.Settings.Height, p.Settings.FPS)
				for _, m := range p.Assets {
					fmt.Fprintf(w, "asset %s  %s  %s  %s\n", m.ID, m.Kind, seconds(m.DurationUS), m.Path)
				}
				printTimeline(w, p)
			})
		}}
}

func (a *app) projectRecover() *cobra.Command {
	return &cobra.Command{Use: "recover <project>", Short: "Restore a damaged project from its last good copy, keeping the damaged file", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			r, err := store.Recover(args[0])
			if err != nil {
				return err
			}
			return a.print(c, r, func(w io.Writer) {
				fmt.Fprintf(w, "Restored revision %d.\n", r.Revision)
				if r.Kept != "" {
					fmt.Fprintf(w, "The damaged file is kept as %s\n", r.Kept)
				}
			})
		}}
}

func (a *app) projectValidate() *cobra.Command {
	return &cobra.Command{Use: "validate <project>", Short: "Check that a project file is valid", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if _, err := store.Load(args[0]); err != nil {
				return err
			}
			return a.print(c, map[string]bool{"valid": true}, func(w io.Writer) { fmt.Fprintln(w, "Project is valid.") })
		}}
}

func (a *app) timelineInspect() *cobra.Command {
	return &cobra.Command{Use: "inspect <project>", Short: "Show tracks and clips", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			p, err := store.Load(args[0])
			if err != nil {
				return err
			}
			return a.print(c, map[string]any{"revision": p.Revision, "tracks": p.Timeline.Tracks}, func(w io.Writer) { printTimeline(w, p) })
		}}
}

func printTimeline(w io.Writer, p project.Project) {
	for _, t := range p.Timeline.Tracks {
		fmt.Fprintf(w, "track %s  %s  %s\n", t.ID, t.Kind, t.Name)
		for _, c := range t.Clips {
			fmt.Fprintf(w, "  clip %s  %s to %s", c.ID, seconds(c.StartUS), seconds(c.EndUS()))
			if c.AssetID != "" {
				fmt.Fprintf(w, "  asset %s from %s  speed %s", c.AssetID, seconds(c.SourceStartUS), c.SpeedRatio())
			}
			if c.Text != nil {
				fmt.Fprintf(w, "  text \"%s\"", strings.ReplaceAll(c.Text.Content, "\n", " / "))
			}
			if c.Transition != nil {
				fmt.Fprintf(w, "  transition %s", c.Transition.Type)
			}
			if len(c.Effects) > 0 {
				fmt.Fprintf(w, "  effects %s", strings.Join(c.Effects, ","))
			}
			fmt.Fprintln(w)
		}
	}
}

func (a *app) looks() *cobra.Command {
	var list []project.Choice
	for _, l := range project.Presets {
		list = append(list, l.Choice)
	}
	return a.choices("looks", list)
}

func (a *app) ramps() *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List the available speed ramps", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return a.print(c, project.Ramps, func(w io.Writer) {
				for _, r := range project.Ramps {
					points, _ := json.Marshal(r.Points)
					fmt.Fprintf(w, "%-11s %-20s %s\n", r.ID, r.Name, points)
				}
			})
		}}
}

func (a *app) choices(what string, list []project.Choice) *cobra.Command {
	return &cobra.Command{Use: "list", Short: "List the available " + what, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return a.print(c, list, func(w io.Writer) {
				for _, e := range list {
					fmt.Fprintf(w, "%-14s %s\n", e.ID, e.Name)
				}
			})
		}}
}

func (a *app) properties() *cobra.Command {
	return &cobra.Command{Use: "properties", Short: "List the properties that can be set or animated", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return a.print(c, project.Properties, func(w io.Writer) {
				for _, name := range slices.Sorted(maps.Keys(project.Properties)) {
					p := project.Properties[name]
					fmt.Fprintf(w, "%-12s %g to %g, default %g %s\n", name, p.Min, p.Max, p.Default, p.Unit)
				}
			})
		}}
}

func seconds(us int64) string { return fmt.Sprintf("%d.%06ds", us/1_000_000, us%1_000_000) }

func (a *app) mediaInspect() *cobra.Command {
	return &cobra.Command{Use: "inspect <file>", Short: "Show a media file's metadata", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			m, err := media.Probe(c.Context(), path)
			if err != nil {
				return err
			}
			return a.print(c, m, func(w io.Writer) {
				fmt.Fprintf(w, "%s  %s  %dx%d  audio: %t\n", m.Kind, seconds(m.DurationUS), m.Width, m.Height, m.HasAudio)
			})
		}}
}

func (a *app) hardwareDetect() *cobra.Command {
	return &cobra.Command{Use: "detect", Short: "Test hardware encoders with real encodes", Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			r, err := hardware.Detect(c.Context())
			if err != nil {
				return err
			}
			return a.print(c, r, func(w io.Writer) {
				fmt.Fprintf(w, "%s/%s, %d logical CPUs; probed with the %s\n", r.OS, r.Arch, r.LogicalCPUs, r.ProbedWith)
				for _, e := range r.Encoders {
					status := "works"
					if !e.Verified {
						status = "unavailable: " + e.Error
					}
					fmt.Fprintf(w, "%-11s %s\n", e.Name, status)
				}
			})
		}}
}

func (a *app) history(name string, step func(string) (project.Project, error)) *cobra.Command {
	return &cobra.Command{Use: name + " <project>", Short: "Step through the edit history", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			p, err := step(args[0])
			if err != nil {
				return err
			}
			return a.print(c, p, func(w io.Writer) { fmt.Fprintf(w, "Now at revision %d\n", p.Revision) })
		}}
}
