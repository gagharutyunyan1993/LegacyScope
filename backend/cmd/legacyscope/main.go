// Command legacyscope analyzes legacy source code.
package main

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"legacyscope/internal/cli"
	"legacyscope/internal/failure"
	"legacyscope/internal/version"
)

func main() {
	// If the reader of standard output has gone, Unix would end the process
	// without a message. Ignoring the signal turns this into an ordinary error
	// of the write call, as on Windows.
	signal.Ignore(syscall.SIGPIPE)
	os.Exit(protect(os.Stderr, func() int { return cli.Run(os.Args[1:], os.Stdout, os.Stderr) }))
}

// protect returns the exit code of the program, which is 1 if it panics. Go
// would end the process with 2, the code of invalid arguments, and print the
// value of the panic, which can contain source text, and local paths.
func protect(stderr io.Writer, program func() int) (code int) {
	finished := false
	defer func() {
		if finished {
			return
		}
		recover() // the value is not used, not even to see whether there is one
		code = 1
		fmt.Fprintf(stderr, "legacyscope: internal error: unexpected failure\nLegacyScope version: %s\n", version.Application)
		if place := failure.Place("legacyscope/cmd/legacyscope.protect"); place != "" {
			fmt.Fprintf(stderr, "Location: %s\n", place)
		}
	}()
	code = program()
	finished = true
	return code
}
