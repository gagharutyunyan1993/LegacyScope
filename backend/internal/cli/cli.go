// Package cli implements the legacyscope command line. The contract is
// docs/cli.md.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"legacyscope/internal/model"
	"legacyscope/internal/pipeline"
	"legacyscope/internal/report"
	"legacyscope/internal/version"
)

// Exit codes, as defined in docs/cli.md.
const (
	exitOK    = 0
	exitFatal = 1
	exitUsage = 2
)

// operations are the parts of LegacyScope that carry out a command. Tests
// replace them to produce errors.
type operations struct {
	analyze   func(root string, options pipeline.Options) (*model.AnalysisResult, error)
	writeFile func(outputPath, projectRoot string, result *model.AnalysisResult, mode report.WriteMode) error
}

// Run executes the command line in args, without the program name, and returns
// the exit code of the process. Results go to stdout; errors and warnings go to
// stderr.
func Run(args []string, stdout, stderr io.Writer) int {
	return run(args, stdout, stderr, operations{analyze: pipeline.Analyze, writeFile: report.WriteFile})
}

func run(args []string, stdout, stderr io.Writer, o operations) int {
	if len(args) == 0 {
		return show(helpText, stdout, stderr)
	}
	switch args[0] {
	case "-h", "--help", "-v", "--version":
		if len(args) > 1 {
			return usageError(stderr, "legacyscope", fmt.Errorf("option '%s' cannot be combined with other arguments", args[0]))
		}
		if args[0] == "-h" || args[0] == "--help" {
			return show(helpText, stdout, stderr)
		}
		return show(fmt.Sprintf("LegacyScope %s\n", version.Application), stdout, stderr)
	case "analyze":
		return runCommand("analyze", analyzeHelpText, false, args[1:], stdout, stderr, o)
	case "impact":
		return runCommand("impact", impactHelpText, true, args[1:], stdout, stderr, o)
	}
	kind := "command"
	if strings.HasPrefix(args[0], "-") {
		kind = "option"
	}
	return usageError(stderr, "legacyscope", fmt.Errorf("unknown %s '%s'", kind, args[0]))
}

func runCommand(name, help string, acceptsTarget bool, args []string, stdout, stderr io.Writer, o operations) int {
	req, err := parseRequest(args, acceptsTarget)
	if errors.Is(err, errHelp) {
		return show(help, stdout, stderr)
	}
	if err != nil {
		return usageError(stderr, "legacyscope "+name, err)
	}
	return createReport(req, stdout, stderr, o)
}

// createReport analyzes the project and writes the report to the output file or
// to stdout.
func createReport(req request, stdout, stderr io.Writer, o operations) int {
	options := pipeline.Options{OnNotice: func(n pipeline.Notice) { showNotice(stderr, n) }}
	if req.name != "" {
		options.ProjectName = &req.name
	}
	if req.target != "" {
		options.Target = &req.target
	}
	result, err := o.analyze(req.project, options)
	if err != nil {
		return fatalError(stderr, err)
	}
	if req.output == "" {
		if err := report.Write(stdout, result); err != nil {
			return fatalError(stderr, err)
		}
		return exitOK
	}
	return writeFile(req, result, stderr, o)
}

func writeFile(req request, result *model.AnalysisResult, stderr io.Writer, o operations) int {
	mode := report.CreateOnly
	if req.overwrite {
		mode = report.Overwrite
	}
	err := o.writeFile(req.output, req.project, result, mode)
	switch {
	case err == nil:
		return exitOK
	case errors.Is(err, report.ErrTemporaryFileLeft):
		fmt.Fprintf(stderr, "warning: %s\n", oneLine(err))
		return exitOK // the report is complete
	case errors.Is(err, report.ErrWouldOverwrite):
		return existsError(stderr, req.output, err, "Use --overwrite to replace it.")
	case mode == report.CreateOnly && errors.Is(err, fs.ErrExist):
		// It can be something that --overwrite does not replace either.
		return existsError(stderr, req.output, err, "Check the destination and try again.")
	}
	return fatalError(stderr, err)
}

func existsError(stderr io.Writer, output string, err error, advice string) int {
	reason := oneLine(err)
	if cause := errors.Unwrap(err); cause == report.ErrWouldOverwrite || cause == fs.ErrExist { // there is nothing else to say
		reason = fmt.Sprintf("report file %q already exists.", output)
	}
	fmt.Fprintf(stderr, "legacyscope: %s\n%s\n", reason, advice)
	return exitFatal
}

// show writes a text that the user asked for.
func show(text string, stdout, stderr io.Writer) int {
	if _, err := io.WriteString(stdout, text); err != nil {
		return fatalError(stderr, fmt.Errorf("write standard output: %w", err))
	}
	return exitOK
}

func usageError(stderr io.Writer, command string, err error) int {
	fmt.Fprintf(stderr, "%s: %s\nRun '%s --help' for usage.\n", command, printable(err.Error()), command)
	return exitUsage
}

func fatalError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "legacyscope: %s\n", oneLine(err))
	return exitFatal
}
