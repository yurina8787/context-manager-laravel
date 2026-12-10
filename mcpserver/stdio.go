package mcpserver

import (
	"context"
	"io"
	"os"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.laravel.com/auth"

	"app/authguard"
)

var (
	outputMu    sync.Mutex
	stdioOutput io.WriteCloser = os.Stdout
)

// SetStdioOutput sets where JSON-RPC responses go. main gives it a duplicate of the original
// stdout before pointing file descriptor 1 at stderr, so no log line can corrupt the protocol.
func SetStdioOutput(w io.WriteCloser) {
	outputMu.Lock()
	defer outputMu.Unlock()
	stdioOutput = w
}

func output() io.WriteCloser {
	outputMu.Lock()
	defer outputMu.Unlock()

	return stdioOutput
}

// ServeStdio serves MCP over stdin and the stdio output until the client hangs up.
func ServeStdio(ctx context.Context, rawToken string) error {
	server := New()
	server.AddReceivingMiddleware(reverify(rawToken))

	return server.Run(ctx, &mcp.IOTransport{Reader: os.Stdin, Writer: output()})
}

// reverify resolves the token again for every tool call, so revoking or expiring the token, or
// suspending or demoting its owner, takes effect on the very next call of a running session.
func reverify(rawToken string) mcp.Middleware {
	return func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method != "tools/call" {
				return next(ctx, method, req)
			}
			user, pat, err := authguard.ResolveToken(ctx, rawToken)
			if err != nil {
				return nil, err
			}
			if pat == nil {
				return nil, auth.ErrUnauthenticated
			}

			return next(authguard.WithToken(ctx, user, pat), method, req)
		}
	}
}
