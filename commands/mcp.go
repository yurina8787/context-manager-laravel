package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"
	"go.laravel.com/console"

	"app/authguard"
	"app/mcpserver"
)

// MCP runs the local stdio MCP server authenticated by a Personal Access Token.
type MCP struct {
	tokenEnv string
	token    string
}

func (*MCP) Name() string        { return "mcp" }
func (*MCP) Description() string { return "Run the Context Atlas MCP server over stdio" }
func (*MCP) LongRunning() bool   { return true }

func (m *MCP) Flags(flags *flag.FlagSet) {
	flags.StringVar(&m.tokenEnv, "token-env", "CONTEXT_ATLAS_TOKEN", "Environment variable holding the Personal Access Token")
	flags.StringVar(&m.token, "token", "", "Personal Access Token value (overrides --token-env when set)")
}

func (m *MCP) Run(ctx context.Context, _ *console.Console) error {
	rawToken := m.token
	if rawToken == "" && m.tokenEnv != "" {
		rawToken = os.Getenv(m.tokenEnv)
	}
	if rawToken == "" {
		return fmt.Errorf("missing PAT: set %s or pass --token", m.tokenEnv)
	}

	user, pat, err := authguard.ResolveToken(ctx, rawToken)
	if err != nil {
		return fmt.Errorf("resolve PAT: %w", err)
	}
	if user == nil || pat == nil {
		return errors.New("invalid, expired, or revoked PAT")
	}

	server := mcpserver.New()
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(reqCtx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/call" {
				freshUser, freshPAT, err := authguard.ResolveToken(reqCtx, rawToken)
				if err != nil {
					return nil, fmt.Errorf("resolve PAT: %w", err)
				}
				if freshUser == nil || freshPAT == nil {
					return nil, auth.ErrUnauthenticated
				}

				reqCtx = authguard.WithToken(reqCtx, freshUser, freshPAT)
			}

			return next(reqCtx, method, req)
		}
	})

	authedCtx := authguard.WithToken(ctx, user, pat)

	return server.Run(authedCtx, &mcp.StdioTransport{})
}
