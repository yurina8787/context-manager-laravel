package mcp

import (
	"net/http"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"app/mcpserver"
)

// Handler serves MCP over Streamable HTTP. It is stateless, so every request runs with the
// token and owner that the route's middleware resolved for that very request.
func Handler() http.Handler {
	server := mcpserver.New()

	return sdkmcp.NewStreamableHTTPHandler(
		func(*http.Request) *sdkmcp.Server { return server },
		&sdkmcp.StreamableHTTPOptions{Stateless: true},
	)
}
