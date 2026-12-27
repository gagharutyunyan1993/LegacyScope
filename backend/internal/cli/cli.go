// Package cli implements the legacyscope command line.
package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"legacyscope/internal/version"
)

// Exit codes, as defined in docs/mvp-scope.md.
const (
	exitOK    = 0
	exitFatal = 1
	exitUsage = 2
)

// Run executes the command line in args, without the program name, and returns
// the exit code of the process. Results go to stdout and errors to stderr.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stdout, helpText)
		return exitOK
	}
	switch args[0] {
	case "-h", "--help", "-v", "--version":
		if len(args) > 1 {
			return usageError(stderr, "legacyscope", fmt.Errorf("option '%s' cannot be combined with other arguments", args[0]))
		}
		if args[0] == "-h" || args[0] == "--help" {
			fmt.Fprint(stdout, helpText)
		} else {
			fmt.Fprintf(stdout, "LegacyScope %s\n", version.Application)
		}
		return exitOK
	case "analyze":
		return runCommand("analyze", analyzeHelpText, false, args[1:], stdout, stderr)
	case "impact":
		return runCommand("impact", impactHelpText, true, args[1:], stdout, stderr)
	}
	kind := "command"
	if strings.HasPrefix(args[0], "-") {
		kind = "option"
	}
	return usageError(stderr, "legacyscope", fmt.Errorf("unknown %s '%s'", kind, args[0]))
}

func runCommand(name, help string, acceptsTarget bool, args []string, stdout, stderr io.Writer) int {
	_, err := parseRequest(args, acceptsTarget)
	if errors.Is(err, errHelp) {
		fmt.Fprint(stdout, help)
		return exitOK
	}
	if err != nil {
		return usageError(stderr, "legacyscope "+name, err)
	}
	fmt.Fprintf(stderr, "legacyscope: %s is not implemented yet; no report was created\n", name)
	return exitFatal
}

func usageError(stderr io.Writer, command string, err error) int {
	fmt.Fprintf(stderr, "%s: %s\nRun '%s --help' for usage.\n", command, printable(err.Error()), command)
	return exitUsage
}
