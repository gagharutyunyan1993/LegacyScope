//go:build integration

package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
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

Discovery:  INCOMPLETE, the reasons are below
Discovered: 4
Executed:   4
Passed:     1
Failed:     3
Skipped:    0

Go could not search all packages: exit status 1
# trial/broken [\s\S]*undefined: undefined[\s\S]*
these targets are in the source files, but Go does not use them, for example because of a build tag or an error in their package:
  \./broken FuzzBroken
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

// Go itself must agree with the reading of the source files.
func TestRealDiscovery(t *testing.T) {
	module(t, maps.Clone(syntax))
	r := runner{command: command}
	if targets, err := r.discover(t.Context(), []string{"./..."}); err != nil || names(targets) != syntaxTargets {
		t.Errorf("%s, error %v", names(targets), err)
	}
	for path, text := range excluded {
		add(t, path, text)
	}
	targets, err := r.discover(t.Context(), []string{"./..."})
	if names(targets) != syntaxTargets || err == nil || !strings.HasSuffix(err.Error(), ":\n  ./alias FuzzTagged\n  ./hidden FuzzTagged\n  ./plain FuzzTagged") {
		t.Errorf("%s, error %v", names(targets), err)
	}
}

// Every package prints something that looks like a fuzz target when it starts.
// Go lists the targets in the same output.
func TestRealOutputIsNoTarget(t *testing.T) {
	prints := []string{
		`"Fuzz:\n"`, `"Fuzzing...\n"`, `"FuzzStatus\n"`, `"Fuzz[1]\n"`, `"Fuzz\n"`, `"FuzzGood\n"`, `"FuzzGood\nFuzzGood\nFuzzGood\n"`,
		`"Fuzz123\n"`, `"Fuzz: starting\n"`, `"FuzzОшибка\n"`, `"Fuzz:\nFuzzing...\nFuzzStatus\nFuzz[1]\n"`, `"loading "`, `"FAIL\nPASS\n"`,
	}
	const good = "func FuzzGood(f *testing.F) {\n\tf.Add(\"seed\")\n\tf.Fuzz(func(t *testing.T, s string) {})\n}\n"
	files, packages := map[string]string{}, []string{}
	for i, text := range prints {
		pkg := fmt.Sprintf("p%02d", i)
		stream := []string{"os.Stdout", "os.Stderr"}[i%2]
		files[pkg+"/a_test.go"] = "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc init() { " + stream + ".WriteString(" + text + ") }\n\n" + good
		packages = append(packages, "./"+pkg+" FuzzGood")
	}
	for i, stream := range []string{"os.Stdout", "os.Stderr"} {
		pkg := fmt.Sprintf("main%d", i)
		files[pkg+"/a_test.go"] = "package a\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\t" + stream + ".WriteString(\"FuzzStatus\\n\")\n\tm.Run()\n\t" + stream + ".WriteString(\"Fuzz:\\n\")\n}\n\n" + good
		packages = append(packages, "./"+pkg+" FuzzGood")
	}
	files["unicode/a_test.go"] = header + strings.Replace(good, "FuzzGood", "FuzzОшибка", 1) + strings.Replace(good, "FuzzGood", "Fuzz世界", 1)
	packages = append(packages, "./unicode FuzzОшибка", "./unicode Fuzz世界")
	slices.Sort(packages)
	module(t, files)

	fuzz := func(results string, wantErr bool) string {
		t.Helper()
		err := start(t.Context(), []string{"-out", results, "-time", "1s", "-parallel", "2"}, io.Discard, io.Discard)
		summary := read(t, results+"/summary.txt")
		if (err != nil) != wantErr {
			t.Errorf("error %v, summary:\n%s", err, summary)
		}
		return summary
	}
	summary := fuzz("results", false)
	var passed []string
	for line := range strings.Lines(summary) {
		if text, ok := strings.CutPrefix(line, "passed  "); ok {
			name, _, _ := strings.Cut(text, ":")
			passed = append(passed, name)
		}
	}
	if n := len(packages); !slices.Equal(passed, packages) || !strings.HasSuffix(summary, totals("complete", n, n, n, 0, 0)) {
		t.Errorf("summary:\n%s", summary)
	}
	logs, err := filepath.Glob("results/logs/*")
	if err != nil || len(logs) != len(packages) {
		t.Errorf("logs %q, %v", logs, err)
	}

	// Now with real problems. A printed name does not confirm a target behind a
	// build tag, and the package without targets still has none.
	for name := range files {
		if name != "p02/a_test.go" {
			os.RemoveAll(filepath.Dir(name))
		}
	}
	const print = "package a\n\nimport \"fmt\"\n\nfunc init() { fmt.Println(\"FuzzTagged\") }\n"
	add(t, "tagged/a.go", print)
	add(t, "tagged/a_test.go", header+good)
	add(t, "tagged/b_test.go", "//go:build never\n\n"+header+strings.Replace(good, "FuzzGood", "FuzzTagged", 1))
	add(t, "broken/a_test.go", header+good+"func init() { undefined() }\n")
	add(t, "damaged/a_test.go", header+good+"func {\n")
	summary = fuzz("results2", true)
	if !strings.HasPrefix(summary, "passed  ./p02 FuzzGood: ") || !strings.Contains(summary, "\npassed  ./tagged FuzzGood: ") ||
		!strings.Contains(summary, totals("INCOMPLETE, the reasons are below", 2, 2, 2, 0, 0)) ||
		!strings.HasSuffix(summary, ":\n  ./broken FuzzGood\n  ./damaged FuzzGood\n  ./tagged FuzzTagged\n") {
		t.Errorf("summary:\n%s", summary)
	}

	add(t, "alone/a.go", strings.Replace(print, "FuzzTagged", "FuzzStatus", 1))
	add(t, "alone/a_test.go", "package a\n")
	for _, name := range []string{"p02", "tagged", "broken", "damaged"} {
		os.RemoveAll(name)
	}
	if summary = fuzz("results3", true); summary != totals("INCOMPLETE, the reasons are below", 0, 0, 0, 0, 0)+"\nno fuzz targets were found\n" {
		t.Errorf("summary:\n%s", summary)
	}
}
