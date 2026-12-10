//go:build !unix

package main

import "os"

// isolateStdout cannot move file descriptors here, so keep LOG_CHANNEL off stdout when serving MCP.
func isolateStdout() (*os.File, error) {
	return os.Stdout, nil
}
