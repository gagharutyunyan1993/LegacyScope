package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

const wantHelp = `LegacyScope
Static analysis for legacy enterprise applications.

Usage:
  legacyscope <command> [options]

Commands:
  analyze     Analyze a source project
  impact      Analyze the impact of a change

Options:
  -h, --help       Show help
  -v, --version    Show version
`

const (
	wantVersion = "LegacyScope 0.1.0-dev\n"
	seeHelp     = "Run 'legacyscope --help' for usage.\n"
	seeAnalyze  = "Run 'legacyscope analyze --help' for usage.\n"
	seeImpact   = "Run 'legacyscope impact --help' for usage.\n"
	target      = "column:CUSTOMERS.CUSTOMER_ID"
)

const wantAnalyzeHelp = `Analyze a source project and write a JSON report.

Usage:
  legacyscope analyze <project> [options]

Arguments:
  <project>    Root directory of the project

Options:
  --name <name>      Project name to show in the report
  --output <file>    Write the report to a new file instead of standard output
  --overwrite        Replace the file given with --output if it exists
  -h, --help         Show help
`

const wantImpactHelp = `Analyze the impact of a change to one entity and write a JSON report.

Usage:
  legacyscope impact <project> --target <entity id> [options]

Arguments:
  <project>    Root directory of the project

Options:
  --target <entity id>    Entity to change, such as column:CUSTOMERS.CUSTOMER_ID (required)
  --name <name>           Project name to show in the report
  --output <file>         Write the report to a new file instead of standard output
  --overwrite             Replace the file given with --output if it exists
  -h, --help              Show help
`

const (
	analyzeNotReady = "legacyscope: analyze is not implemented yet; no report was created\n"
	impactNotReady  = "legacyscope: impact is not implemented yet; no report was created\n"
)

const emptyProject = "legacyscope analyze: argument <project> is empty\n" + seeAnalyze

type runCase struct {
	name       string
	args       []string
	wantCode   int
	wantStdout string
	wantStderr string
}

func checkRun(t *testing.T, tests []runCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir()) // some cases use relative output paths
			var stdout, stderr bytes.Buffer
			code := Run(tt.args, &stdout, &stderr)
			if code != tt.wantCode {
				t.Errorf("exit code = %d, want %d", code, tt.wantCode)
			}
			if got := stdout.String(); got != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", got, tt.wantStdout)
			}
			if got := stderr.String(); got != tt.wantStderr {
				t.Errorf("stderr = %q, want %q", got, tt.wantStderr)
			}
		})
	}
}

func TestRunTopLevel(t *testing.T) {
	checkRun(t, []runCase{
		{"nil arguments", nil, 0, wantHelp, ""},
		{"empty arguments", []string{}, 0, wantHelp, ""},
		{"long help", []string{"--help"}, 0, wantHelp, ""},
		{"short help", []string{"-h"}, 0, wantHelp, ""},
		{"long version", []string{"--version"}, 0, wantVersion, ""},
		{"short version", []string{"-v"}, 0, wantVersion, ""},
		{"unknown command", []string{"scan"}, 2, "", "legacyscope: unknown command 'scan'\n" + seeHelp},
		{"command is case-sensitive", []string{"Analyze"}, 2, "", "legacyscope: unknown command 'Analyze'\n" + seeHelp},
		{"empty command", []string{""}, 2, "", "legacyscope: unknown command ''\n" + seeHelp},
		{"unknown long option", []string{"--verbose"}, 2, "", "legacyscope: unknown option '--verbose'\n" + seeHelp},
		{"unknown short option", []string{"-x"}, 2, "", "legacyscope: unknown option '-x'\n" + seeHelp},
		{"command option before command", []string{"--name", "demo", "analyze"}, 2, "", "legacyscope: unknown option '--name'\n" + seeHelp},
	})
}

func TestRunCommandHelp(t *testing.T) {
	checkRun(t, []runCase{
		{"analyze long help", []string{"analyze", "--help"}, 0, wantAnalyzeHelp, ""},
		{"analyze short help", []string{"analyze", "-h"}, 0, wantAnalyzeHelp, ""},
		{"impact long help", []string{"impact", "--help"}, 0, wantImpactHelp, ""},
		{"impact short help", []string{"impact", "-h"}, 0, wantImpactHelp, ""},
		{"help after valid arguments", []string{"analyze", "./project", "--name", "demo", "--help"}, 0, wantAnalyzeHelp, ""},
	})
}

func TestRunCommandUsageErrors(t *testing.T) {
	checkRun(t, []runCase{
		{"analyze without project", []string{"analyze"}, 2, "", "legacyscope analyze: missing argument <project>\n" + seeAnalyze},
		{"analyze with options only", []string{"analyze", "--name", "demo"}, 2, "", "legacyscope analyze: missing argument <project>\n" + seeAnalyze},
		{"analyze with empty project", []string{"analyze", ""}, 2, "", emptyProject},
		{"analyze with two projects", []string{"analyze", "a", "b"}, 2, "", "legacyscope analyze: unexpected argument 'b'\n" + seeAnalyze},
		{"analyze with unknown option", []string{"analyze", "./project", "--format", "xml"}, 2, "", "legacyscope analyze: unknown option '--format'\n" + seeAnalyze},
		{"analyze with unknown short option", []string{"analyze", "-n", "demo", "./project"}, 2, "", "legacyscope analyze: unknown option '-n'\n" + seeAnalyze},
		{"analyze with target", []string{"analyze", "./project", "--target", target}, 2, "", "legacyscope analyze: unknown option '--target'\n" + seeAnalyze},
		{"option without value at the end", []string{"analyze", "./project", "--output"}, 2, "", "legacyscope analyze: option '--output' needs a value\n" + seeAnalyze},
		{"option followed by another option", []string{"analyze", "./project", "--output", "--name", "demo"}, 2, "", "legacyscope analyze: option '--output' needs a value\n" + seeAnalyze},
		{"option with empty value", []string{"analyze", "./project", "--name="}, 2, "", "legacyscope analyze: option '--name' needs a value\n" + seeAnalyze},
		{"repeated option", []string{"analyze", "./project", "--name", "a", "--name", "b"}, 2, "", "legacyscope analyze: option '--name' is given more than once\n" + seeAnalyze},
		{"impact without project", []string{"impact", "--target", target}, 2, "", "legacyscope impact: missing argument <project>\n" + seeImpact},
		{"impact without target", []string{"impact", "./project"}, 2, "", "legacyscope impact: missing option --target\n" + seeImpact},
		{"impact with target without value", []string{"impact", "./project", "--target"}, 2, "", "legacyscope impact: option '--target' needs a value\n" + seeImpact},
		{"impact with unknown option", []string{"impact", "./project", "--depth", "2"}, 2, "", "legacyscope impact: unknown option '--depth'\n" + seeImpact},
	})
}

func TestRunCommandNotImplemented(t *testing.T) {
	checkRun(t, []runCase{
		{"analyze", []string{"analyze", "./project"}, 1, "", analyzeNotReady},
		{"analyze with options after project", []string{"analyze", "./project", "--name", "demo", "--output", "report.json"}, 1, "", analyzeNotReady},
		{"analyze with options before project", []string{"analyze", "--name", "demo", "./project"}, 1, "", analyzeNotReady},
		{"analyze with equals signs", []string{"analyze", "--name=demo=1", "./project"}, 1, "", analyzeNotReady},
		{"analyze with dash project after separator", []string{"analyze", "--name", "demo", "--", "-project"}, 1, "", analyzeNotReady},
		{"analyze with value that starts with a dash", []string{"analyze", "./project", "--name=--demo"}, 1, "", analyzeNotReady},
		{"impact", []string{"impact", "./project", "--target", target}, 1, "", impactNotReady},
		{"impact with output", []string{"impact", "./project", "--target", target, "--output", "impact.json"}, 1, "", impactNotReady},
	})
}

// No report may be created before the analysis exists, whatever the outcome.
func TestRunCreatesNoFiles(t *testing.T) {
	tests := []struct {
		name string
		args func(output string) []string
	}{
		{"analyze not implemented", func(o string) []string { return []string{"analyze", ".", "--output", o} }},
		{"impact not implemented", func(o string) []string { return []string{"impact", ".", "--target", target, "--output", o} }},
		{"analyze usage error", func(o string) []string { return []string{"analyze", "--output", o} }},
		{"impact usage error", func(o string) []string { return []string{"impact", ".", "--output", o} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			var stdout, stderr bytes.Buffer
			if code := Run(tt.args(filepath.Join(dir, "report.json")), &stdout, &stderr); code == 0 {
				t.Error("exit code = 0, want an error")
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("created %v, want no files", entries)
			}
		})
	}
}

// An existing report must survive a failed run.
func TestRunKeepsExistingOutput(t *testing.T) {
	output := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(output, []byte("previous report"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"analyze", ".", "--output", output}, &stdout, &stderr); code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "previous report" {
		t.Errorf("output file = %q, want it unchanged", got)
	}
}

// ISSUE-007: an empty argument must not be replaced by the next one.
func TestRunEmptyProject(t *testing.T) {
	const emptyImpactProject = "legacyscope impact: argument <project> is empty\n" + seeImpact
	checkRun(t, []runCase{
		{"analyze empty then project", []string{"analyze", "", "."}, 2, "", emptyProject},
		{"analyze project then empty", []string{"analyze", ".", ""}, 2, "", "legacyscope analyze: unexpected argument ''\n" + seeAnalyze},
		{"analyze empty after separator", []string{"analyze", "--", "", "."}, 2, "", emptyProject},
		{"analyze empty with help", []string{"analyze", "", "--help"}, 2, "", emptyProject},
		{"impact empty then project", []string{"impact", "", ".", "--target=table:TEST"}, 2, "", emptyImpactProject},
		// Spaces are valid in paths and are not trimmed.
		{"analyze project of spaces", []string{"analyze", " "}, 1, "", analyzeNotReady},
	})
}

// ISSUE-008: at the top level, help and version stand alone.
func TestRunHelpAndVersionStandAlone(t *testing.T) {
	alone := func(option string) string {
		return "legacyscope: option '" + option + "' cannot be combined with other arguments\n" + seeHelp
	}
	checkRun(t, []runCase{
		{"version then unknown option", []string{"--version", "--bad"}, 2, "", alone("--version")},
		{"version twice", []string{"--version", "--version"}, 2, "", alone("--version")},
		{"version twice in both forms", []string{"-v", "--version"}, 2, "", alone("-v")},
		{"version then help", []string{"--version", "--help"}, 2, "", alone("--version")},
		{"short version then short help", []string{"-v", "-h"}, 2, "", alone("-v")},
		{"version then command", []string{"--version", "analyze"}, 2, "", alone("--version")},
		{"version then empty argument", []string{"--version", ""}, 2, "", alone("--version")},
		{"help then unknown option", []string{"--help", "--bad"}, 2, "", alone("--help")},
		{"help twice in both forms", []string{"--help", "-h"}, 2, "", alone("--help")},
		{"short help then long version", []string{"-h", "--version"}, 2, "", alone("-h")},
		{"help then command", []string{"--help", "analyze"}, 2, "", alone("--help")},
	})
}

// ISSUE-008: in a command, help replaces required arguments but not validation.
func TestRunCommandHelpValidatesArguments(t *testing.T) {
	checkRun(t, []runCase{
		{"project then help", []string{"analyze", "./project", "--help"}, 0, wantAnalyzeHelp, ""},
		{"help then project", []string{"analyze", "--help", "./project"}, 0, wantAnalyzeHelp, ""},
		{"option then help", []string{"analyze", "--name", "demo", "--help"}, 0, wantAnalyzeHelp, ""},
		{"help then option", []string{"analyze", "-h", "--name=demo"}, 0, wantAnalyzeHelp, ""},
		{"impact project then help", []string{"impact", "./project", "-h"}, 0, wantImpactHelp, ""},
		{"impact target then help", []string{"impact", "--target", target, "--help"}, 0, wantImpactHelp, ""},

		{"help then unknown option", []string{"analyze", "--help", "--bad"}, 2, "", "legacyscope analyze: unknown option '--bad'\n" + seeAnalyze},
		{"unknown option then help", []string{"analyze", "--unknown", "--help"}, 2, "", "legacyscope analyze: unknown option '--unknown'\n" + seeAnalyze},
		{"help then empty value", []string{"analyze", "--help", "--name="}, 2, "", "legacyscope analyze: option '--name' needs a value\n" + seeAnalyze},
		{"help as missing value", []string{"analyze", "--name", "--help"}, 2, "", "legacyscope analyze: option '--name' needs a value\n" + seeAnalyze},
		{"help then repeated option", []string{"analyze", "--help", "--name=a", "--name=b"}, 2, "", "legacyscope analyze: option '--name' is given more than once\n" + seeAnalyze},
		{"help then two projects", []string{"analyze", "--help", "a", "b"}, 2, "", "legacyscope analyze: unexpected argument 'b'\n" + seeAnalyze},
		{"help then target", []string{"analyze", "--help", "--target", target}, 2, "", "legacyscope analyze: unknown option '--target'\n" + seeAnalyze},
		{"help then version", []string{"analyze", "--help", "--version"}, 2, "", "legacyscope analyze: unknown option '--version'\n" + seeAnalyze},
		{"short help twice", []string{"impact", "-h", "-h"}, 2, "", "legacyscope impact: option '--help' is given more than once\n" + seeImpact},
		{"long then short help", []string{"impact", "--help", "-h"}, 2, "", "legacyscope impact: option '--help' is given more than once\n" + seeImpact},
		{"short then long help", []string{"analyze", "-h", "--help"}, 2, "", "legacyscope analyze: option '--help' is given more than once\n" + seeAnalyze},

		{"help after separator is a project", []string{"analyze", "--", "--help"}, 1, "", analyzeNotReady},
		{"help before separator and project", []string{"analyze", "--help", "--", "--help"}, 0, wantAnalyzeHelp, ""},
	})
}

func TestRunOverwrite(t *testing.T) {
	const (
		noOutput = "legacyscope analyze: option '--overwrite' needs option '--output'\n" + seeAnalyze
		hasValue = "legacyscope analyze: option '--overwrite' does not accept a value\n" + seeAnalyze
	)
	checkRun(t, []runCase{
		{"without output", []string{"analyze", ".", "--overwrite"}, 2, "", noOutput},
		{"without output and project", []string{"analyze", "--overwrite"}, 2, "", noOutput},
		{"true", []string{"analyze", ".", "--output=x", "--overwrite=true"}, 2, "", hasValue},
		{"false", []string{"analyze", ".", "--output=x", "--overwrite=false"}, 2, "", hasValue},
		{"empty value", []string{"analyze", ".", "--output=x", "--overwrite="}, 2, "", hasValue},
		{"twice", []string{"analyze", ".", "--output=x", "--overwrite", "--overwrite"}, 2, "", "legacyscope analyze: option '--overwrite' is given more than once\n" + seeAnalyze},
		{"next argument is no value", []string{"analyze", "--output=x", "--overwrite", "true", "."}, 2, "", "legacyscope analyze: unexpected argument '.'\n" + seeAnalyze},
		{"instead of a value", []string{"analyze", ".", "--output", "--overwrite"}, 2, "", "legacyscope analyze: option '--output' needs a value\n" + seeAnalyze},
		{"short form", []string{"analyze", ".", "--output=x", "-f"}, 2, "", "legacyscope analyze: unknown option '-f'\n" + seeAnalyze},
		{"help without output", []string{"analyze", "--help", "--overwrite"}, 2, "", noOutput},
		{"help with output", []string{"analyze", "--help", "--output", "x", "--overwrite"}, 0, wantAnalyzeHelp, ""},
		{"impact without output", []string{"impact", ".", "--target", target, "--overwrite"}, 2, "", "legacyscope impact: option '--overwrite' needs option '--output'\n" + seeImpact},
		{"impact help with output", []string{"impact", "--overwrite", "--output", "x", "-h"}, 0, wantImpactHelp, ""},
		{"at the top level", []string{"--overwrite"}, 2, "", "legacyscope: unknown option '--overwrite'\n" + seeHelp},
	})
}

// Invalid bytes cannot be written to the report, and Windows would use another
// file. Messages show them and control characters in a readable form.
func TestRunInvalidArguments(t *testing.T) {
	notUTF8 := func(option string) string {
		return "legacyscope impact: the value of option '" + option + "' is not valid UTF-8\n" + seeImpact
	}
	valid := []string{"impact", ".", "--name", "\uFFFD", "--target", "table:Ж", "--output", "é .json", "--help"}
	checkRun(t, []runCase{
		{"valid", valid, 0, wantImpactHelp, ""},
		{"project", []string{"analyze", "a\xff"}, 2, "", "legacyscope analyze: argument <project> is not valid UTF-8\n" + seeAnalyze},
		{"name", []string{"impact", ".", "--name", "\xff"}, 2, "", notUTF8("--name")},
		{"target", []string{"impact", ".", "--target=table:\xc3"}, 2, "", notUTF8("--target")},
		{"output", []string{"impact", ".", "--output", "x\xed\xa0\x80.json"}, 2, "", notUTF8("--output")},
		{"help", []string{"impact", "--help", "--output", "\xff"}, 2, "", notUTF8("--output")},
		{"unknown option", []string{"analyze", "--\xff\n\x1b[31m"}, 2, "", `legacyscope analyze: unknown option '--\xff\n\x1b[31m'` + "\n" + seeAnalyze},
		{"unexpected argument", []string{"analyze", ".", "é\r\u2028\u202e"}, 2, "", `legacyscope analyze: unexpected argument 'é\r\u2028\u202e'` + "\n" + seeAnalyze},
		{"command", []string{"\x00"}, 2, "", `legacyscope: unknown command '\x00'` + "\n" + seeHelp},
	})
}
