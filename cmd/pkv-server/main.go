// Command pkv-server serves the editing API on loopback for the desktop UI.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/spf13/cobra"

	"pkv-ai-studio/internal/api"
	"pkv-ai-studio/internal/assistant"
	"pkv-ai-studio/internal/proxy"
	"pkv-ai-studio/internal/render"
	"pkv-ai-studio/internal/workspace"
)

func main() {
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "PKV-AI-Studio")
	var dir, tokenFile string
	var port int
	var mediaDirs, origins []string
	c := &cobra.Command{Use: "pkv-server", Short: "Serve the PKV AI Studio API on 127.0.0.1",
		Args: cobra.NoArgs, SilenceUsage: true, SilenceErrors: true,
		RunE: func(c *cobra.Command, _ []string) error {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				return err
			}
			paths, err := workspace.New(dir, mediaDirs)
			if err != nil {
				return err
			}
			l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
			if err != nil {
				return err
			}
			// A fresh token each run; only this user's processes can read the file.
			token := rand.Text()
			if err := os.WriteFile(tokenFile, []byte(token), 0o600); err != nil {
				return err
			}
			defer os.Remove(tokenFile)
			fmt.Printf("PKV API on http://%s, workspace %s\n", l.Addr(), paths.Root())
			renders := render.NewQueue(paths)
			defer renders.Close()
			proxies := proxy.New(filepath.Join(data, "Proxies"))
			defer proxies.Close()
			return api.Serve(c.Context(), l, api.New(api.Options{Paths: paths, Renders: renders, Assistant: assistant.New(data), Proxies: proxies, Token: token, Origins: origins}))
		}}
	c.Flags().StringVar(&dir, "workspace", filepath.Join(data, "Projects"), "directory containing project files")
	c.Flags().StringVar(&tokenFile, "token-file", filepath.Join(data, "api-token"), "where to write the access token")
	c.Flags().IntVar(&port, "port", 7823, "loopback port")
	c.Flags().StringArrayVar(&mediaDirs, "media-dir", nil, "additional directory media may be read from (repeatable)")
	c.Flags().StringArrayVar(&origins, "origin", []string{"http://127.0.0.1:5173", "http://localhost:5173"}, "browser origin allowed to call the API")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := c.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
