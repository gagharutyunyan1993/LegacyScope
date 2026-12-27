package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// binary is the compiled program. The variable LEGACYSCOPE_BINARY can name an
// existing one, for computers without Go.
var binary string

func TestMain(m *testing.M) { os.Exit(testMain(m)) }

func testMain(m *testing.M) int {
	if fail := failures[os.Getenv(failureVariable)]; fail != nil {
		return protect(os.Stderr, func() int {
			fmt.Print(`{"files": [`)
			return fail()
		})
	}
	binary = os.Getenv("LEGACYSCOPE_BINARY")
	if binary == "" {
		dir, err := os.MkdirTemp("", "legacyscope-binary-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer os.RemoveAll(dir)
		binary = filepath.Join(dir, "legacyscope.exe")
		if output, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "cannot build the program: %v\n%s", err, output)
			return 1
		}
	}
	return m.Run()
}

func noError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// execute runs the program in the directory as a process of its own.
func execute(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, messages bytes.Buffer
	command := exec.Command(binary, args...)
	command.Dir, command.Stdout, command.Stderr = dir, &out, &messages
	code = exitCode(t, command.Run())
	return code, out.String(), messages.String()
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode() // -1 if a signal ended the process
	}
	noError(t, err)
	return 0
}

func TestProgram(t *testing.T) {
	samples, err := filepath.Abs("../../../samples/rpgle")
	noError(t, err)
	expected := func(name string) string {
		text, err := os.ReadFile("../../tests/fixtures/expected/11-order-demo/" + name)
		noError(t, err)
		return strings.Replace(string(text), `"analyzerVersion": "0.1.0"`, `"analyzerVersion": "`+version.Application+`"`, 1)
	}
	demo := filepath.Join(samples, "11-order-demo")
	analyze := []string{"analyze", demo, "--name", "order-demo"}
	impact := []string{"impact", demo, "--name", "order-demo", "--target", "column:CUSTOMERS.CUSTOMER_ID"}
	dir := filepath.Join(tempdir.New(t), "Рабочий каталог")
	noError(t, os.Mkdir(dir, 0o777))
	source := filepath.Join(dir, "APP.rpgle")
	noError(t, os.WriteFile(source, []byte("**FREE\n"), 0o666))
	noError(t, os.WriteFile(filepath.Join(dir, "BAD.rpgle"), []byte("\xff"), 0o666))

	for _, tt := range []struct {
		args       []string
		code       int
		stdout     string // the complete output, or its beginning if it ends with "..."
		stderr     string
		reportFile string // expected content of report.json afterwards
	}{
		{[]string{"--version"}, 0, "LegacyScope " + version.Application + "\n", "", ""},
		{[]string{"--help"}, 0, "LegacyScope\n...", "", ""},
		{nil, 0, "LegacyScope\n...", "", ""},
		{[]string{"analyze"}, 2, "", "legacyscope analyze: missing argument <project>\n...", ""},
		{analyze, 0, expected("analyze.json"), "", ""},
		{impact, 0, expected("impact.json"), "", ""},
		{append(analyze, "--output", "report.json"), 0, "", "", expected("analyze.json")},
		{append(impact, "--output", "report.json"), 1, "", "legacyscope: report file \"report.json\" already exists.\nUse --overwrite to replace it.\n", expected("analyze.json")},
		{append(impact, "--output", "report.json", "--overwrite"), 0, "", "", expected("impact.json")},
		{[]string{"analyze", ".", "--output", "APP.rpgle", "--overwrite"}, 1, "", "warning: BAD.rpgle: INVALID_ENCODING: not valid UTF-8 text\nlegacyscope: report file \"APP.rpgle\": it is an analyzed source file...", expected("impact.json")},
		{[]string{"analyze", "."}, 0, "{\n...", "warning: BAD.rpgle: INVALID_ENCODING: not valid UTF-8 text\n", expected("impact.json")},
		{[]string{"analyze", "missing"}, 1, "", "legacyscope: cannot read the project: ...", expected("impact.json")},
		{[]string{"impact", ".", "--target", "program:NOPE"}, 1, "", "warning: BAD.rpgle: INVALID_ENCODING: not valid UTF-8 text\nlegacyscope: cannot analyze the impact: ...", expected("impact.json")},
	} {
		code, stdout, stderr := execute(t, dir, tt.args...)
		if code != tt.code || !matches(stdout, tt.stdout) || !matches(stderr, tt.stderr) {
			t.Errorf("%q: got %d,\n%s\nand\n%s", tt.args, code, stdout, stderr)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "report.json")); string(got) != tt.reportFile {
			t.Errorf("%q: got the report\n%s", tt.args, got)
		}
	}
	if text, err := os.ReadFile(source); err != nil || string(text) != "**FREE\n" {
		t.Errorf("the source is now %q, %v", text, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Errorf("got the files %v, %v", entries, err)
	}
}

func matches(got, want string) bool {
	if start, isPart := strings.CutSuffix(want, "..."); isPart {
		return strings.HasPrefix(got, start)
	}
	return got == want
}

// The reader of the report has gone, as in "legacyscope analyze . | head".
func TestClosedStandardOutput(t *testing.T) {
	reader, writer, err := os.Pipe()
	noError(t, err)
	noError(t, reader.Close())
	defer writer.Close()
	var stderr bytes.Buffer
	command := exec.Command(binary, "analyze", ".")
	command.Stdout, command.Stderr = writer, &stderr
	code := exitCode(t, command.Run())
	if code != 1 || !strings.HasPrefix(stderr.String(), "legacyscope: write report: ") {
		t.Errorf("got %d and %q", code, stderr.String())
	}
}
