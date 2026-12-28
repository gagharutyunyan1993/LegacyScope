//go:build integration

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/tempdir"
)

// module creates a module with real fuzz targets and makes it the current directory.
func module(t *testing.T, files map[string]string) {
	t.Helper()
	dir := tempdir.New(t)
	files["go.mod"] = "module trial\n\ngo 1.27.0\n"
	for name, text := range files {
		add(t, filepath.Join(dir, name), text)
	}
	t.Chdir(dir)
	t.Cleanup(func() { os.Chdir(os.TempDir()) })
}

func fuzzTarget(name, body string) string {
	return "func " + name + "(f *testing.F) {\n\tf.Add(\"seed\")\n\tf.Fuzz(func(t *testing.T, s string) {" + body + "})\n}\n"
}

const header = "package a\n\nimport \"testing\"\n\n"

func TestRealTargets(t *testing.T) {
	never := "for len(s) > 5 {}"
	reason := "an input did not end"
	if runtime.GOOS == "windows" { // it would not be noticed
		never = "if len(s) > 5 { panic(0) }"
		reason = "an input fails: [0-9a-f]+"
	}
	module(t, map[string]string{
		"a/a_test.go": header +
			fuzzTarget("FuzzAlwaysFails", `if len(s) > 5 { t.Fatal("too long") }`) +
			fuzzTarget("FuzzNeverEnds", never) +
			"func FuzzSkips(f *testing.F) { f.Skip() }\n" +
			fuzzTarget("FuzzWorks", ""),
		"broken/a_test.go": header + "func FuzzBroken(f *testing.F) { undefined() }\n",
		"none/a_test.go":   header + "func TestNothing(t *testing.T) {}\n",
	})
	var out bytes.Buffer
	err := start(t.Context(), []string{"-out", "results", "-time", "2s", "-parallel", "2"}, &out, io.Discard)
	if err == nil {
		t.Error("the run is a success")
	}
	summary := read(t, "results/summary.txt")
	want := regexp.MustCompile(`^FAILED  \./a FuzzAlwaysFails: an input fails: [0-9a-f]+
FAILED  \./a FuzzNeverEnds: ` + reason + `
FAILED  \./a FuzzSkips: no input was tried
passed  \./a FuzzWorks: \d+ inputs

Discovery:  INCOMPLETE, some packages could not be searched
Discovered: 4
Executed:   4
Passed:     1
Failed:     3
Skipped:    0
$`)
	if !want.MatchString(summary) || !strings.Contains(out.String(), "undefined: undefined") {
		t.Errorf("summary:\n%s\noutput:\n%s", summary, &out)
	}

	// The stored failure can be repeated with the command in failure.txt, in a
	// directory that does not contain the input.
	if err := os.RemoveAll("a/testdata"); err != nil {
		t.Fatal(err)
	}
	failure := "results/failures/a@FuzzAlwaysFails"
	if err := os.CopyFS(".", os.DirFS(failure+"/input")); err != nil {
		t.Fatal(err)
	}
	if output, err := repeat(t, ".", failure); err == nil || !strings.Contains(output, "too long") {
		t.Errorf("the failure is not repeated:\n%s", output)
	}
}

// repeat runs the last command in failure.txt.
func repeat(t *testing.T, directory, failure string) (string, error) {
	t.Helper()
	text := read(t, failure, "failure.txt")
	line := strings.Fields(text[strings.LastIndex(text, "go test"):])
	for i := range line {
		line[i] = strings.Trim(line[i], "'")
	}
	cmd := exec.Command(line[0], line[1:]...)
	cmd.Dir = directory
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func TestRealSuccess(t *testing.T) {
	module(t, map[string]string{"a/a_test.go": header + fuzzTarget("FuzzOne", "")})
	if err := os.WriteFile("a/new_test.go", []byte(header+"func FuzzNew(f *testing.F) { f.Fuzz(func(t *testing.T, s string) {}) }\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := start(t.Context(), []string{"-out", "results", "-time", "2s", "-parallel", "2"}, io.Discard, io.Discard); err != nil {
		t.Error(err)
	}
	if summary := read(t, "results/summary.txt"); !strings.HasSuffix(summary, totals("complete", 2, 2, 2, 0, 0)) {
		t.Errorf("summary:\n%s", summary)
	}
}

// No process may be left over that disturbs the next target.
func TestCommandStopsAllProcesses(t *testing.T) {
	module(t, map[string]string{"a/a_test.go": "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n\t\"time\"\n)\n\n" + `func TestWrites(t *testing.T) {
	for i := 0; i < 600; i++ {
		os.WriteFile("alive", []byte(time.Now().String()), 0o666)
		time.Sleep(50 * time.Millisecond)
	}
}
`})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- command(ctx, io.Discard, "test", "./a") }()
	for begin := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat("a/alive"); err == nil {
			break
		}
		if time.Since(begin) > time.Minute {
			t.Fatal("the test has not started")
		}
	}
	cancel()
	if err := <-done; err == nil {
		t.Error("the command ended without an error")
	}
	before := read(t, "a/alive")
	time.Sleep(500 * time.Millisecond)
	if read(t, "a/alive") != before {
		t.Error("the test still runs")
	}
}

// All packages of samePlaces at once. Every failure is repeated in a copy that
// contains nothing but the sources and the input of this failure.
func TestRealResultsAreNotMixed(t *testing.T) {
	files := map[string]string{}
	var packages []string
	for _, pkg := range slices.Concat(samePlaces...) {
		if !slices.Contains(packages, pkg) {
			packages = append(packages, pkg)
			files[path.Join(pkg, "a_test.go")] = header + fuzzTarget("FuzzSame", `if len(s) > 5 { t.Fatal("this is \"`+pkg+`\"") }`)
		}
	}
	module(t, files)
	err := start(t.Context(), []string{"-out", "results", "-time", "5s", "-parallel", "2"}, io.Discard, io.Discard)
	if summary := read(t, "results/summary.txt"); err == nil || !strings.HasSuffix(summary, totals("complete", len(packages), len(packages), 0, len(packages), 0)) {
		t.Errorf("error %v, summary:\n%s", err, summary)
	}
	checkPlaces(t, "results", packages, func(pkg, log, _ string) {
		name := strings.TrimPrefix(strings.TrimPrefix(pkg, "."), "/")
		if strings.Count(log, "this is ") != 1 || !strings.Contains(log, `this is "`+name+`"`) {
			t.Errorf("%s: another log:\n%s", pkg, log)
		}
		failure := "results/failures/" + name + "@FuzzSame"
		clean := tempdir.New(t)
		for file, text := range files {
			add(t, filepath.Join(clean, file), text)
		}
		if err := os.CopyFS(clean, os.DirFS(failure+"/input")); err != nil {
			t.Fatal(err)
		}
		if output, err := repeat(t, clean, failure); err == nil || !strings.Contains(output, `this is "`+name+`"`) {
			t.Errorf("%s: the failure is not repeated:\n%s", pkg, output)
		}
	})
}

// A target that Go does not list, for example because of a build tag, would
// never be tested.
func TestAllTargetsOfTheRepositoryAreFound(t *testing.T) {
	t.Chdir("../..")
	targets, err := runner{command: command}.discover(t.Context(), []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	var found, written []string
	for _, item := range targets {
		found = append(found, item.pkg+" "+item.name)
	}
	declaration := regexp.MustCompile(`(?m)^func (Fuzz\w*)\(\w+ \*testing\.F\)`)
	err = filepath.WalkDir(".", func(path string, _ os.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		text, err := os.ReadFile(path)
		for _, match := range declaration.FindAllStringSubmatch(string(text), -1) {
			written = append(written, "./"+filepath.ToSlash(filepath.Dir(path))+" "+match[1])
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(found)
	slices.Sort(written)
	if len(found) == 0 || !slices.Equal(found, written) {
		t.Errorf("found:\n%s\nwritten:\n%s", strings.Join(found, "\n"), strings.Join(written, "\n"))
	}
	t.Logf("%d targets", len(found))
}
