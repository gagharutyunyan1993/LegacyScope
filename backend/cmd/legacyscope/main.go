// Command legacyscope analyzes legacy source code.
package main

import (
	"os"
	"os/signal"
	"syscall"

	"legacyscope/internal/cli"
)

func main() {
	// If the reader of standard output has gone, Unix would end the process
	// without a message. Ignoring the signal turns this into an ordinary error
	// of the write call, as on Windows.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
