package main

import (
	"fmt"
	"os"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/mcpserver"
)

func main() {
	if servesMCP(os.Args[1:]) {
		out, err := isolateStdout()
		if err != nil {
			fmt.Fprintln(os.Stderr, "mcp:", err)
			os.Exit(1)
		}
		mcpserver.SetStdioOutput(out)
	}

	laravel.Run(bootstrap.Options())
}

// servesMCP reports whether the command line runs the stdio MCP server, whose stdout must
// carry nothing but JSON-RPC.
func servesMCP(args []string) bool {
	for _, arg := range args {
		if arg == "" || arg[0] != '-' {
			return arg == "mcp"
		}
	}

	return false
}
