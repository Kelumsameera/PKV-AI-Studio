package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/project"
	"pkv-ai-studio/internal/render"
	"pkv-ai-studio/internal/store"
)

func outputFlags(c *cobra.Command, o *render.Options) func() error {
	var resolution, fps string
	c.Flags().StringVar(&resolution, "resolution", "", "size of the shorter side, for example 720p or 1080p (default: the project size)")
	c.Flags().StringVar(&fps, "fps", "", "frame rate (default: the project frame rate)")
	return func() error {
		if resolution != "" {
			n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(resolution), "p"))
			if err != nil || n <= 0 {
				return usageError{fmt.Errorf("invalid resolution %q; use a form like 1080p", resolution)}
			}
			o.ShortSide = n
		}
		if fps != "" {
			rate, err := project.ParseRational(fps)
			if err != nil {
				return usageError{err}
			}
			o.FPS = &rate
		}
		return nil
	}
}

func (a *app) render() *cobra.Command {
	var o render.Options
	var output string
	var overwrite bool
	c := &cobra.Command{Use: "render <project>", Short: "Export the project to a video file", Args: cobra.ExactArgs(1),
		Long: "Export the project to an H.264 or HEVC video with AAC audio. Ctrl+C cancels and leaves no partial file."}
	f := c.Flags()
	f.StringVarP(&output, "output", "o", "", "output .mp4 or .mov file (default: next to the project)")
	f.BoolVar(&overwrite, "overwrite", false, "replace an existing output file")
	f.StringVar(&o.Codec, "codec", "h264", "h264 or hevc")
	f.StringVar(&o.Encoder, "encoder", "auto", "auto, software, or one encoder such as h264_qsv")
	f.StringVar(&o.Renderer, "renderer", "auto", "what draws the pictures: auto, cpu or d3d11")
	f.StringVar(&o.Quality, "quality", "standard", "draft, standard or high")
	f.Int64Var(&o.VideoBitrate, "video-bitrate", 0, "bits per second, overrides --quality")
	f.Int64Var(&o.StartUS, "start-us", 0, "start of the exported range in microseconds")
	f.Int64Var(&o.EndUS, "end-us", 0, "end of the exported range (default: the end of the timeline)")
	parse := outputFlags(c, &o)
	c.RunE = func(c *cobra.Command, args []string) error {
		if err := parse(); err != nil {
			return err
		}
		p, err := store.Load(args[0])
		if err != nil {
			return err
		}
		if output == "" {
			output = strings.TrimSuffix(args[0], filepath.Ext(args[0])) + ".mp4"
		}
		// Progress goes to stderr, so stdout holds only the result.
		shown := int64(-1)
		r, err := render.Export(c.Context(), p, o, render.FilesBeside(args[0]), output, overwrite, func(s render.Progress) {
			if percent := s.FramesDone * 100 / max(1, s.FramesTotal); !a.json && percent != shown && s.Encoder != "" {
				shown = percent
				fmt.Fprintf(c.ErrOrStderr(), "\r%3d%%  frame %d of %d  %s ", percent, s.FramesDone, s.FramesTotal, s.Encoder)
			}
		})
		if shown >= 0 {
			fmt.Fprintln(c.ErrOrStderr())
		}
		if render.IsCancelled(err) {
			return errors.New("the export was cancelled")
		}
		if err != nil {
			return err
		}
		return a.print(c, r, func(w io.Writer) {
			fmt.Fprintf(w, "Saved %s\n", r.Output)
			printReport(w, r.File)
			fmt.Fprintf(w, "drawn with %s, encoded with %s in %.1f s\n", r.Renderer, r.Encoder, float64(r.ElapsedMS)/1000)
			if r.Note != "" {
				fmt.Fprintln(w, "note:", r.Note)
			}
		})
	}
	return c
}

func printReport(w io.Writer, r render.Report) {
	fmt.Fprintf(w, "%s %dx%d at %s fps, %d frames, %s, %d bytes\n", r.VideoCodec, r.Width, r.Height, r.FPS, r.Frames, seconds(r.DurationUS), r.SizeBytes)
	if r.AudioCodec != "" {
		fmt.Fprintf(w, "audio %s at %d Hz, %s", r.AudioCodec, r.SampleRate, seconds(r.AudioUS))
		if r.PeakDB != nil {
			fmt.Fprintf(w, ", peak %.1f dB", *r.PeakDB)
		}
		fmt.Fprintln(w)
	}
	if r.BlackSeconds > 0 {
		fmt.Fprintf(w, "black picture for %.2f s\n", r.BlackSeconds)
	}
	for _, problem := range r.Problems {
		fmt.Fprintln(w, "problem:", problem)
	}
}

func (a *app) exportVerify() *cobra.Command {
	return &cobra.Command{Use: "verify <file>", Short: "Decode an exported file completely and report its contents", Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := filepath.Abs(args[0])
			if err != nil {
				return err
			}
			r, err := render.Verify(c.Context(), path)
			if err != nil {
				return err
			}
			if err := a.print(c, r, func(w io.Writer) { printReport(w, r) }); err != nil {
				return err
			}
			if len(r.Problems) > 0 {
				return errors.New("the file has problems")
			}
			return nil
		}}
}

func (a *app) previewFrame() *cobra.Command {
	var o render.Options
	var at int64
	var output string
	c := &cobra.Command{Use: "frame <project>", Short: "Render one timeline position to a PNG picture", Args: cobra.ExactArgs(1)}
	c.Flags().Int64Var(&at, "at-us", 0, "timeline position in microseconds")
	c.Flags().StringVarP(&output, "output", "o", "", "PNG file to create")
	_ = c.MarkFlagRequired("output")
	parse := outputFlags(c, &o)
	c.RunE = func(c *cobra.Command, args []string) error {
		if err := parse(); err != nil {
			return err
		}
		p, err := store.Load(args[0])
		if err != nil {
			return err
		}
		png, err := render.Frame(c.Context(), p, o, render.FilesBeside(args[0]), at)
		if err != nil {
			return err
		}
		f, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			return &edit.Error{Code: edit.CodeConflict, Message: output + " already exists"}
		}
		if err != nil {
			return err
		}
		_, err = f.Write(png)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		return a.print(c, map[string]any{"output": output, "sizeBytes": len(png)}, func(w io.Writer) { fmt.Fprintf(w, "Saved %s\n", output) })
	}
	return c
}
