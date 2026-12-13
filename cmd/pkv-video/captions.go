package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"pkv-ai-studio/internal/captions"
	"pkv-ai-studio/internal/edit"
	"pkv-ai-studio/internal/store"
)

func (a *app) captionsImport() *cobra.Command {
	c := &cobra.Command{Use: "import <project> <file.srt|file.vtt>", Short: "Add captions from a subtitle file", Args: cobra.ExactArgs(2)}
	track := c.Flags().String("track-id", "", "caption track to fill; a new one is added when omitted")
	offset := c.Flags().Int64("offset-us", 0, "time added to every caption in microseconds")
	replace := c.Flags().Bool("replace", false, "remove the captions already on the track first")
	dryRun := c.Flags().Bool("dry-run", false, "check the edit without saving it")
	c.RunE = func(c *cobra.Command, args []string) error {
		content, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		raw, err := json.Marshal(map[string]any{"content": string(content), "trackId": *track, "offsetUs": *offset, "replace": *replace})
		if err != nil {
			return err
		}
		return a.edit(c, args[0], store.Request{DryRun: *dryRun, Operations: []edit.Operation{{Op: "captions.import", Params: raw}}})
	}
	return c
}

func (a *app) captionsExport() *cobra.Command {
	return &cobra.Command{Use: "export <project> <file.srt|file.vtt>", Short: "Write the captions to a new subtitle file", Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			p, err := store.Load(args[0])
			if err != nil {
				return err
			}
			cues := captions.FromProject(p)
			text, err := captions.Write(cues, strings.ToLower(strings.TrimPrefix(filepath.Ext(args[1]), ".")))
			if err != nil {
				return err
			}
			f, err := os.OpenFile(args[1], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				return err
			}
			_, err = f.WriteString(text)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				return err
			}
			return a.print(c, map[string]any{"file": args[1], "captions": len(cues)}, func(w io.Writer) {
				fmt.Fprintf(w, "Wrote %d captions to %s\n", len(cues), args[1])
			})
		}}
}
