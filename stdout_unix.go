//go:build unix

package main

import (
	"os"

	"golang.org/x/sys/unix"
)

// isolateStdout keeps a private copy of stdout for JSON-RPC and points file descriptor 1 at
// stderr, so anything else that writes to stdout, such as a log handler, lands on stderr.
func isolateStdout() (*os.File, error) {
	fd, err := unix.Dup(1)
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(fd)
	if err := unix.Dup2(2, 1); err != nil {
		_ = unix.Close(fd)

		return nil, err
	}

	return os.NewFile(uintptr(fd), "mcp-stdout"), nil
}
