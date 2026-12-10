package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"go.laravel.com/console"

	"app/authguard"
	"app/mcpserver"
)

// MCP serves the Context Atlas tools over stdio to a local AI agent, authenticated by a
// personal access token read from an environment variable.
type MCP struct {
	tokenEnv string
}

func (*MCP) Name() string        { return "mcp" }
func (*MCP) Description() string { return "Serve the Context Atlas MCP tools over stdio" }
func (*MCP) LongRunning() bool   { return true }

func (m *MCP) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.tokenEnv, "token-env", "CONTEXT_ATLAS_TOKEN", "environment variable that holds the personal access token")
}

// Run never writes to the console: stdout belongs to JSON-RPC, so errors go to stderr through the returned error.
func (m *MCP) Run(ctx context.Context, _ *console.Console) error {
	raw := os.Getenv(m.tokenEnv)
	if raw == "" {
		return fmt.Errorf("mcp: set %s to a personal access token", m.tokenEnv)
	}
	_, pat, err := authguard.ResolveToken(ctx, raw)
	if err != nil {
		return fmt.Errorf("mcp: %w", err)
	}
	if pat == nil {
		return errors.New("mcp: the token is invalid, expired or revoked, or its owner is not active")
	}

	return mcpserver.ServeStdio(ctx, raw)
}
