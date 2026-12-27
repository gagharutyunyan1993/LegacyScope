// Command legacyscope analyzes legacy source code.
package main

import (
	"os"

	"legacyscope/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
