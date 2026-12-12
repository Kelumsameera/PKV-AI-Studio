// Command pkv-mcp serves the PKV AI Studio editing engine over MCP stdio.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"

	"pkv-ai-studio/internal/mcpserver"
)

func main() {
	var workspace string
	var mediaDirs []string
	c := &cobra.Command{Use: "pkv-mcp", Short: "Serve PKV AI Studio editing tools over MCP stdio",
		Args: cobra.NoArgs, SilenceUsage: true, SilenceErrors: true,
		RunE: func(c *cobra.Command, _ []string) error {
			s, stop, err := mcpserver.New(workspace, mediaDirs)
			if err != nil {
				return err
			}
			defer stop()
			return s.Run(c.Context(), &mcp.StdioTransport{})
		}}
	c.Flags().StringVar(&workspace, "workspace", ".", "directory containing project files")
	c.Flags().StringArrayVar(&mediaDirs, "media-dir", nil, "additional directory clients may read media from (repeatable)")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := c.ExecuteContext(ctx); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
