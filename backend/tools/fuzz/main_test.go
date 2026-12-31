package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/tempdir"
)

// good is the output of Go for a target that was tested for four seconds.
const good = `fuzz: elapsed: 0s, gathering baseline coverage: 0/3 completed
fuzz: elapsed: 0s, gathering baseline coverage: 3/3 completed, now fuzzing with 2 workers
fuzz: elapsed: 3s, execs: 120 (40/sec), new interesting: 1 (total: 4)
fuzz: elapsed: 4s, execs: 170 (50/sec), new interesting: 1 (total: 4)
PASS
ok  	trial/a	4.012s
`

// cached is the output of a target that needed five seconds to read the inputs
// that Go has kept from earlier runs.
func cached(end string) string {
	return "fuzz: elapsed: 5s, gathering baseline coverage: 0/9 completed\n" +
		"fuzz: elapsed: 5s, gathering baseline coverage: 9/9 completed, now fuzzing with 2 workers\n" +
		"fuzz: elapsed: " + end + ", execs: 170 (50/sec), new interesting: 1 (total: 10)\nPASS\n"
}

func TestJudge(t *testing.T) {
	const seeds = "fuzz: elapsed: 0s, gathering baseline coverage: 3/3 completed, now fuzzing with 2 workers\n"
	for _, test := range []struct{ name, log, want string }{
		{"tested", good, ""},
		{"an input that ends a little late", strings.Replace(good, "elapsed: 4s", "elapsed: 5s", 1), ""},
		{"without coverage", "fuzz: elapsed: 0s, testing seed corpus: 3/3 completed, now fuzzing with 2 workers\nfuzz: elapsed: 4s, execs: 170 (50/sec)\nPASS\n", ""},
		{"without seeds", "warning: starting with empty corpus\nfuzz: elapsed: 0s, execs: 0 (0/sec), new interesting: 0 (total: 0)\nfuzz: elapsed: 4s, execs: 170 (50/sec), new interesting: 1 (total: 1)\nPASS\n", ""},
		{"without seeds, and nothing was tried", "warning: starting with empty corpus\nfuzz: elapsed: 0s, execs: 0 (0/sec), new interesting: 0 (total: 0)\nfuzz: elapsed: 4s, execs: 0 (0/sec), new interesting: 0 (total: 0)\nPASS\n", "no input was tried besides the seeds"},
		{"after reading many kept inputs", cached("9s"), ""},
		{"after reading many kept inputs, rounded down", cached("8s"), ""},
		{"an input that does not end after reading many kept inputs", cached("11s"), "an input did not end"},
		{"no output", "", "no input was tried"},
		{"no target with this name", "testing: warning: no fuzz tests to fuzz\nPASS\nok  \ttrial/a\t0.004s\n", "no input was tried"},
		{"skipped", "PASS\nok  \ttrial/a\t0.004s\n", "no input was tried"},
		{"a seed that does not end", "fuzz: elapsed: 0s, gathering baseline coverage: 0/3 completed\nfuzz: elapsed: 6s, gathering baseline coverage: 2/3 completed\nPASS\n", "an input did not end"},
		{"too many seeds", "fuzz: elapsed: 0s, gathering baseline coverage: 0/3 completed\nfuzz: elapsed: 4s, gathering baseline coverage: 2/3 completed\nPASS\n", "the time was over before all seeds were tried"},
		{"nothing after the seeds", seeds + "PASS\n", "the time was over before all seeds were tried"},
		{"only seeds", seeds + "fuzz: elapsed: 4s, execs: 3 (0/sec), new interesting: 0 (total: 3)\nPASS\n", "no input was tried besides the seeds"},
		{"an input that does not end in one of the processes", strings.Replace(good, "elapsed: 4s", "elapsed: 6s", 1), "an input did not end"},
		{"too short", strings.Replace(good, "elapsed: 4s", "elapsed: 2s", 1), "it ended after 2s"},
		{"another format", strings.Replace(good, "elapsed: 4s", "elapsed: soon", 1), "the output of Go is not understood: fuzz: elapsed: soon, execs: 170 "},
	} {
		t.Run(test.name, func(t *testing.T) {
			inputs, reason := judge(test.log, 4*time.Second)
			if reason != test.want || (reason == "") != (inputs == 170) {
				t.Errorf("judge() = %d, %q, want %q", inputs, reason, test.want)
			}
		})
	}
}

// fake answers the commands of a module "trial" without Go.
type fake struct {
	list    string                                                    // the targets, like "a.FuzzOne", and packages with an error
	prints  []string                                                  // the output of every package that is searched
	listErr error                                                     // of the search in all packages
	fileErr error                                                     // of the list of files
	tests   map[string]func(ctx context.Context, out io.Writer) error // all others pass
	fail    func(pkg string, out io.Writer) error                     // if set, answers for all targets
	calls   []string
}

func (f *fake) command(ctx context.Context, out io.Writer, args ...string) error {
	line := strings.Join(args, " ")
	f.calls = append(f.calls, line)
	if line == "list -m" {
		fmt.Fprintln(out, "trial")
		return nil
	}
	if args[0] == "list" || args[1] == "-json" {
		return f.answer(out, args[0] == "list")
	}
	if f.fail != nil {
		return f.fail(args[1], out)
	}
	if test := f.tests[strings.Trim(args[5], "^$")]; test != nil {
		return test(ctx, out)
	}
	io.WriteString(out, good)
	return nil
}

// answer names the test files that Go uses, or the packages that it has compiled.
func (f *fake) answer(out io.Writer, isList bool) error {
	return errors.Join(filepath.WalkDir(".", func(file string, _ os.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(file, "_test.go") {
			return err
		}
		text, err := os.ReadFile(file)
		if strings.HasPrefix(string(text), "//go:build never") {
			return err
		}
		name := path.Join("trial", filepath.ToSlash(file))
		if isList {
			fmt.Fprintln(out, name)
			return err
		}
		pkg := path.Dir(name)
		if strings.Contains(string(text), "undefined()") {
			fmt.Fprintf(out, "{\"Action\":\"output\",\"Package\":%q,\"Output\":\"FAIL\\t%s [build failed]\\n\"}\n{\"Action\":\"fail\",\"Package\":%[1]q}\n", pkg, pkg)
			return err
		}
		for _, line := range f.prints {
			fmt.Fprintf(out, "{\"Action\":\"output\",\"Package\":%q,\"Output\":%q}\n", pkg, line)
		}
		fmt.Fprintf(out, "{\"Action\":\"pass\",\"Package\":%q}\n", pkg)
		return err
	}), map[bool]error{true: f.fileErr, false: f.listErr}[isList])
}

// trial runs the targets in a directory with nothing but their source files.
func trial(t *testing.T, ctx context.Context, f *fake, limit time.Duration, hidden ...string) (output, results string, err error) {
	t.Helper()
	dir := tempdir.New(t)
	t.Chdir(dir)
	t.Cleanup(func() { os.Chdir(os.TempDir()) }) // Windows cannot remove the current directory
	for _, item := range strings.Fields(f.list) {
		if pkg, name, isTarget := strings.Cut(item, "."); isTarget {
			add(t, filepath.Join(pkg, name+"_test.go"), "package a\n\nimport \"testing\"\n\nfunc "+name+"(f *testing.F) {}\n")
		} else {
			add(t, filepath.Join(pkg, "a_test.go"), "package a\n\nimport \"testing\"\n\nfunc FuzzBroken(f *testing.F) { undefined() }\n")
		}
	}
	for _, text := range hidden {
		add(t, "b/b_test.go", "//go:build never\n\npackage b\n\nimport \"testing\"\n\n"+text+"\n")
	}
	results = filepath.Join(dir, "каталог with space")
	var out bytes.Buffer
	err = runner{budget: 4 * time.Second, limit: limit, parallel: 2, results: results, out: &out, command: f.command}.run(ctx, []string{"./..."})
	return out.String(), results, err
}

func add(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o777), os.WriteFile(path, []byte(text), 0o666)); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, elements ...string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(elements...))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func totals(discovery string, discovered, executed, passed, failed, skipped int) string {
	return fmt.Sprintf("\nDiscovery:  %s\nDiscovered: %d\nExecuted:   %d\nPassed:     %d\nFailed:     %d\nSkipped:    %d\n", discovery, discovered, executed, passed, failed, skipped)
}

func TestAllTargetsPass(t *testing.T) {
	f := &fake{list: "b.FuzzThree a.FuzzOne a.FuzzTwo"}
	output, results, err := trial(t, t.Context(), f, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"list -m",
		"list -e -f " + testFiles + " ./...",
		"test -json -list ^Fuzz ./...",
		"test ./a -run ^$ -fuzz ^FuzzOne$ -fuzztime 4s -fuzzminimizetime 100x -parallel 2",
		"test ./a -run ^$ -fuzz ^FuzzTwo$ -fuzztime 4s -fuzzminimizetime 100x -parallel 2",
		"test ./b -run ^$ -fuzz ^FuzzThree$ -fuzztime 4s -fuzzminimizetime 100x -parallel 2",
	}
	if !slices.Equal(f.calls, want) {
		t.Errorf("commands:\n%s", strings.Join(f.calls, "\n"))
	}
	summary := "passed  ./a FuzzOne: 170 inputs\npassed  ./a FuzzTwo: 170 inputs\npassed  ./b FuzzThree: 170 inputs\n" + totals("complete", 3, 3, 3, 0, 0)
	if got := read(t, results, "summary.txt"); got != summary {
		t.Errorf("summary:\n%s", got)
	}
	if !strings.HasSuffix(output, totals("complete", 3, 3, 3, 0, 0)) {
		t.Errorf("output:\n%s", output)
	}
	if read(t, results, "logs", "a@FuzzOne.log") != good {
		t.Error("the log is not complete")
	}
	if _, err := os.Stat(filepath.Join(results, "failures")); !errors.Is(err, os.ErrNotExist) {
		t.Error("there are failures")
	}
}

func TestFailureDoesNotStopTheOthers(t *testing.T) {
	const saved = "testdata/fuzz/FuzzOne/"
	f := &fake{list: "a.FuzzOne a.FuzzTwo b.FuzzThree", tests: map[string]func(context.Context, io.Writer) error{
		"FuzzOne": func(_ context.Context, out io.Writer) error {
			io.WriteString(out, "--- FAIL: FuzzOne (0.01s)\n")
			return errors.Join(os.MkdirAll("a/"+saved, 0o777), os.WriteFile("a/"+saved+"0123abcd", []byte("go test fuzz v1\nstring(\"x\")\n"), 0o666), errors.New("exit status 1"))
		},
	}}
	output, results, err := trial(t, t.Context(), f, time.Hour)
	if err == nil || err.Error() != "1 of 3 targets have not passed" {
		t.Errorf("error: %v", err)
	}
	if !strings.HasSuffix(output, totals("complete", 3, 3, 2, 1, 0)) || !strings.Contains(output, "[1/3] FAILED  ./a FuzzOne: an input fails: 0123abcd\n") || !strings.Contains(output, "--- FAIL: FuzzOne") {
		t.Errorf("output:\n%s", output)
	}
	failure := filepath.Join(results, "failures", "a@FuzzOne")
	want := `Package: ./a
Target:  FuzzOne
Reason:  an input fails: 0123abcd

Command, in the directory backend:

  go test ./a -run '^$' -fuzz '^FuzzOne$' -fuzztime 4s -fuzzminimizetime 100x -parallel 2

To repeat the failure, copy the directory "input" of this place over the directory backend, and run there:

  go test ./a -count=1 -run '^FuzzOne$/^0123abcd$'
`
	if got := read(t, failure, "failure.txt"); got != want {
		t.Errorf("failure.txt:\n%s", got)
	}
	if read(t, failure, "output.log") != "--- FAIL: FuzzOne (0.01s)\n" || read(t, failure, "input/a", saved, "0123abcd") != "go test fuzz v1\nstring(\"x\")\n" {
		t.Error("the log or the input is not complete")
	}
}

// Inputs that are a part of the repository are no result of the run.
func TestOnlyNewInputsAreKept(t *testing.T) {
	f := &fake{list: "a.FuzzOne", tests: map[string]func(context.Context, io.Writer) error{
		"FuzzOne": func(context.Context, io.Writer) error { return errors.New("exit status 1") },
	}}
	dir := tempdir.New(t)
	t.Chdir(dir)
	t.Cleanup(func() { os.Chdir(os.TempDir()) })
	add(t, "a/a_test.go", "package a\n\nfunc FuzzOne(f *testing.F) {}\n")
	add(t, "a/testdata/fuzz/FuzzOne/old", "")
	err := runner{budget: time.Second, limit: time.Hour, parallel: 1, results: "results", out: io.Discard, command: f.command}.run(t.Context(), []string{"./..."})
	if text := read(t, "results/failures/a@FuzzOne/failure.txt"); err == nil || !strings.Contains(text, "Reason:  exit status 1\n") || !strings.Contains(text, "Go has not saved an input.") {
		t.Errorf("error %v, failure.txt:\n%s", err, text)
	}
}

func TestSuccessWithoutProof(t *testing.T) {
	f := &fake{list: "a.FuzzOne a.FuzzTwo", tests: map[string]func(context.Context, io.Writer) error{
		"FuzzOne": func(_ context.Context, out io.Writer) error { io.WriteString(out, "PASS\n"); return nil },
	}}
	_, results, err := trial(t, t.Context(), f, time.Hour)
	if err == nil || !strings.HasPrefix(read(t, results, "summary.txt"), "FAILED  ./a FuzzOne: no input was tried\npassed ") {
		t.Errorf("error %v, summary:\n%s", err, read(t, results, "summary.txt"))
	}
}

// Whatever is wrong with the list, the known targets are tested, the run is an
// error, and the summary says why.
func TestDiscoveryFails(t *testing.T) {
	broken := errors.New("exit status 1")
	const incomplete = "INCOMPLETE, the reasons are below"
	const message = "the list of targets is not complete"
	const passed = "passed  ./a FuzzOne: 170 inputs\n"
	for _, test := range []struct {
		name    string
		f       *fake
		hidden  []string // targets in a file that Go does not use
		summary string
	}{
		{"no targets", &fake{}, nil,
			totals(incomplete, 0, 0, 0, 0, 0) + "\nno fuzz targets were found\n"},
		{"the files are not listed", &fake{list: "a.FuzzOne", fileErr: broken}, nil,
			passed + totals(incomplete, 1, 1, 1, 0, 0) + "\nGo could not list the test files: exit status 1\ntrial/a/FuzzOne_test.go\n"},
		{"the command fails", &fake{listErr: broken}, nil,
			totals(incomplete, 0, 0, 0, 0, 0) + "\nGo could not search all packages: exit status 1\nno fuzz targets were found\n"},
		{"one package cannot be compiled", &fake{list: "a.FuzzOne broken", listErr: broken, prints: []string{"not important\n"}}, nil,
			passed + totals(incomplete, 1, 1, 1, 0, 0) + "\nGo could not search all packages: exit status 1\nFAIL\ttrial/broken [build failed]\nthese targets are in the source files, but Go does not use them, for example because of a build tag or an error in their package:\n  ./broken FuzzBroken\n"},
		{"Go does not use a file", &fake{list: "a.FuzzOne"}, []string{"func FuzzTagged(f *testing.F) {}"},
			passed + totals(incomplete, 1, 1, 1, 0, 0) + "\nthese targets are in the source files, but Go does not use them, for example because of a build tag or an error in their package:\n  ./b FuzzTagged\n"},
		{"Go uses no file", &fake{}, []string{"func FuzzTagged(f *testing.F) {}"},
			totals(incomplete, 0, 0, 0, 0, 0) + "\nthese targets are in the source files, but Go does not use them, for example because of a build tag or an error in their package:\n  ./b FuzzTagged\nno fuzz targets were found\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			output, results, err := trial(t, t.Context(), test.f, time.Hour, test.hidden...)
			if err == nil || err.Error() != message {
				t.Errorf("error %v\n%s", err, output)
			}
			if got := read(t, results, "summary.txt"); got != test.summary {
				t.Errorf("summary:\n%s\nwant:\n%s", got, test.summary)
			}
			if !strings.HasSuffix(output, test.summary[strings.Index(test.summary, "\nDiscovery"):]) {
				t.Errorf("output:\n%s", output)
			}
		})
	}
	t.Run("no module", func(t *testing.T) {
		results := tempdir.New(t)
		err := runner{results: results, out: io.Discard, command: func(context.Context, io.Writer, ...string) error { return broken }}.run(t.Context(), []string{"./..."})
		if err == nil || !strings.Contains(read(t, results, "summary.txt"), "the module was not found") {
			t.Error(err)
		}
	})
}

// What a package prints never adds, hides or confirms a target.
func TestOutputIsNoTarget(t *testing.T) {
	for _, prints := range [][]string{
		{"Fuzz:\n"}, {"Fuzzing...\n"}, {"FuzzStatus\n"}, {"Fuzz[1]\n"}, {"Fuzz\n"}, {"FuzzGood\n"}, {"FuzzGood\n", "FuzzGood\n", "FuzzGood\n"},
		{"Fuzz123\n"}, {"Fuzz: starting\n"}, {"FuzzОшибка\n"}, {"Fuzz:\n", "FuzzStatus\n", "Fuzz[1]\n"},
		{"loading FuzzGood\n"}, {"FAIL\n", "PASS\n", "ok  \ttrial/a\t0.1s\n"}, {"{\"Action\":\"fail\",\"Package\":\"trial/a\"}\n"},
	} {
		output, _, err := trial(t, t.Context(), &fake{list: "a.FuzzGood", prints: prints}, time.Hour)
		if err != nil || !strings.HasSuffix(output, totals("complete", 1, 1, 1, 0, 0)) {
			t.Errorf("%q: error %v\n%s", prints, err, output)
		}
		for _, printed := range []string{"FuzzStatus\n", "FuzzTagged\n"} {
			f := &fake{list: "a.FuzzGood b.FuzzGood", prints: append(prints, printed)}
			_, results, err := trial(t, t.Context(), f, time.Hour, "func FuzzTagged(f *testing.F) {}")
			if summary := read(t, results, "summary.txt"); err == nil || !strings.HasPrefix(summary, "passed  ./a FuzzGood: 170 inputs\npassed  ./b FuzzGood: 170 inputs\n"+totals("INCOMPLETE, the reasons are below", 2, 2, 2, 0, 0)) || !strings.HasSuffix(summary, ":\n  ./b FuzzTagged\n") {
				t.Errorf("%q: error %v\n%s", prints, err, summary)
			}
		}
	}
	output, results, err := trial(t, t.Context(), &fake{prints: []string{"FuzzStatus\n"}}, time.Hour)
	if err == nil || !strings.HasSuffix(read(t, results, "summary.txt"), "\nno fuzz targets were found\n") {
		t.Errorf("error %v\n%s", err, output)
	}
}

// The same target in files for different systems is not missing.
func TestTargetInSeveralFiles(t *testing.T) {
	output, _, err := trial(t, t.Context(), &fake{list: "b.FuzzOne"}, time.Hour, "func FuzzOne(f *testing.F) {}")
	if err != nil || !strings.HasSuffix(output, totals("complete", 1, 1, 1, 0, 0)) {
		t.Errorf("error %v\n%s", err, output)
	}
}

// samePlaces are packages whose results could be mixed up. All have a target
// FuzzSame. The last two would lie inside of the results of "a".
var samePlaces = [][]string{
	{"a/b", "a_b"},
	{"a/b/c", "a_b/c", "a/b_c", "a_b_c"},
	{"", "root"},
	{"a", "a/b"},
	{"internal/parser/sql", "internal/parser_sql"},
	{"a", "a/FuzzSame", "a/FuzzSame/input"},
}

func TestResultsOfPackagesAreNotMixed(t *testing.T) {
	for _, packages := range samePlaces {
		t.Run(strings.Join(packages, " "), func(t *testing.T) {
			f := &fake{list: strings.Join(packages, ".FuzzSame ") + ".FuzzSame"}
			f.fail = func(pkg string, out io.Writer) error {
				fmt.Fprintf(out, "this is %s\n", pkg)
				add(t, filepath.Join(pkg, "testdata/fuzz/FuzzSame/0123abcd"), "input of "+pkg)
				return errors.New("exit status 1")
			}
			_, results, err := trial(t, t.Context(), f, time.Hour)
			if err == nil {
				t.Error("no error")
			}
			checkPlaces(t, results, packages, func(pkg, log, input string) {
				if log != "this is "+pkg+"\n" || input != "input of "+pkg {
					t.Errorf("%s: log %q, input %q", pkg, log, input)
				}
			})
		})
	}
}

// checkPlaces makes sure that the results consist of exactly one log and one
// failure with one input for every package, and that no name is hidden, because
// the action that uploads them leaves hidden files out.
func checkPlaces(t *testing.T, results string, packages []string, check func(pkg, log, input string)) {
	t.Helper()
	want := []string{"summary.txt"}
	for _, name := range packages {
		pkg := "."
		if name != "" {
			pkg = "./" + name
		}
		place := name + "@FuzzSame"
		failure := "failures/" + place
		inputs, err := filepath.Glob(filepath.Join(results, failure, "input", name, "testdata/fuzz/FuzzSame/*"))
		if err != nil || len(inputs) != 1 {
			t.Fatalf("%s: inputs %q, %v", pkg, inputs, err)
		}
		if text := read(t, results, failure, "failure.txt"); !strings.HasPrefix(text, "Package: "+pkg+"\nTarget:  FuzzSame\n") {
			t.Errorf("%s: failure.txt:\n%s", pkg, text)
		}
		log := read(t, results, "logs", place+".log")
		if read(t, results, failure, "output.log") != log {
			t.Errorf("%s: the logs are different", pkg)
		}
		check(pkg, log, read(t, inputs[0]))
		input, _ := filepath.Rel(results, inputs[0])
		want = append(want, "logs/"+place+".log", failure+"/failure.txt", failure+"/output.log", filepath.ToSlash(input))
	}
	var got []string
	err := filepath.WalkDir(results, func(path string, entry os.DirEntry, err error) error {
		if path != results && strings.HasPrefix(entry.Name(), ".") {
			t.Errorf("%s is hidden", path)
		}
		if err == nil && !entry.IsDir() {
			name, _ := filepath.Rel(results, path)
			got = append(got, filepath.ToSlash(name))
		}
		return err
	})
	slices.Sort(got)
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("files %v:\n%s\nwant:\n%s", err, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Windows and macOS do not distinguish these names, also when the results of a
// run on Linux are unpacked there.
func TestNamesThatDifferOnlyInCase(t *testing.T) {
	f := &fake{list: "a.FuzzID a.FuzzId a.FuzzOther"}
	f.fail = func(string, io.Writer) error { return errors.New("exit status 1") }
	t.Chdir(tempdir.New(t))
	t.Cleanup(func() { os.Chdir(os.TempDir()) })
	add(t, "a/a_test.go", "package a\n\nfunc FuzzID(f *testing.F) {}\nfunc FuzzId(f *testing.F) {}\nfunc FuzzOther(f *testing.F) {}\n")
	err := runner{limit: time.Hour, results: "results", out: io.Discard, command: f.command}.run(t.Context(), []string{"./..."})
	if err == nil {
		t.Error("no error")
	}
	for place, name := range map[string]string{"a@FuzzID": "FuzzID", "a@FuzzId-2": "FuzzId", "a@FuzzOther": "FuzzOther"} {
		if text := read(t, "results/failures", place, "failure.txt"); !strings.Contains(text, "Target:  "+name+"\n") {
			t.Errorf("%s:\n%s", place, text)
		}
	}
	// The results of two shards can be unpacked into one directory, too.
	for shard, place := range []string{"a@FuzzID", "a@FuzzId-2"} {
		results := fmt.Sprintf("results-%d", shard)
		runner{shard: shard, shards: 2, limit: time.Hour, results: results, out: io.Discard, command: f.command}.run(t.Context(), []string{"./..."})
		read(t, results, "failures", place, "failure.txt")
	}
}

// syntax contains fuzz targets in every notation, and code that is none.
var syntax = map[string]string{
	"root_test.go":      "package trial\n\nimport \"testing\"\n\nfunc FuzzRoot(f *testing.F) { f.Fuzz(func(*testing.T, string) {}) }\n",
	"plain/a_test.go":   "package plain\n\nimport \"testing\"\n\nfunc FuzzSame(f *testing.F) {}\nfunc Fuzz(f *testing.F) {}\nfunc Fuzz_x(*testing.F) {}\n",
	"plain/b_test.go":   "package plain_test\n\nimport . \"testing\"\n\nfunc FuzzOutside(f *F) {}\n",
	"alias/a_test.go":   "package alias\n\nimport t \"testing\"\n\nfunc FuzzSame(f *t.F) {}\n",
	"lines/a_test.go":   "package lines\n\nimport \"testing\"\n\nfunc FuzzLines(\n\tf *testing.F,\n) {\n}\n",
	"comment/a_test.go": "package comment\n\nimport \"testing\"\n\nfunc /* a */ FuzzComment /* b */ (f /* c */ * /* d */ testing. /* e */\n\tF) {\n}\n",
	"none/a_test.go": "package none\n\nimport \"testing\"\n\n/*\nfunc FuzzInComment(f *testing.F) {}\n*/\n\n// func FuzzInLine(f *testing.F) {}\n\n" +
		"const _ = `\nfunc FuzzInText(f *testing.F) {}\n`\n\ntype T struct{}\n\nfunc (T) FuzzMethod(f *testing.F) {}\nfunc Fuzzy(n int) {}\nfunc fuzzHelper(f *testing.F) {}\nfunc NewFuzz(f *testing.F) {}\n",
	"plain/code.go":            "package plain\n\nimport \"testing\"\n\nfunc FuzzInCode(f *testing.F) {}\n",
	"plain/_off_test.go":       "package plain\n\nimport \"testing\"\n\nfunc FuzzOff(f *testing.F) {}\n",
	"plain/testdata/a_test.go": "package a\n\nimport \"testing\"\n\nfunc FuzzData(f *testing.F) {}\n",
	"_off/a_test.go":           "package a\n\nimport \"testing\"\n\nfunc FuzzOff(f *testing.F) {}\n",
	"other/go.mod":             "module other\n",
	"other/a_test.go":          "package a\n\nimport \"testing\"\n\nfunc FuzzOther(f *testing.F) {}\n",
}

// excluded are targets that Go does not use without the tag "never".
var excluded = map[string]string{
	"plain/c_test.go":  "//go:build never\n\npackage plain\n\nimport \"testing\"\n\nfunc FuzzTagged(f *testing.F) {}\n",
	"alias/c_test.go":  "//go:build never\n\npackage alias\n\nimport t \"testing\"\n\nfunc FuzzTagged(f *t.F) {}\n",
	"hidden/c_test.go": "//go:build never\n\npackage hidden\n\nimport \"testing\"\n\nfunc FuzzTagged(f *testing.F) {}\n",
}

const syntaxTargets = ". FuzzRoot|./alias FuzzSame|./comment FuzzComment|./lines FuzzLines|./plain Fuzz|./plain FuzzOutside|./plain FuzzSame|./plain Fuzz_x"

func names(targets []target) string {
	var all []string
	for _, item := range targets {
		all = append(all, item.String())
	}
	slices.Sort(all)
	return strings.Join(all, "|")
}

func TestWritten(t *testing.T) {
	t.Chdir(tempdir.New(t))
	t.Cleanup(func() { os.Chdir(os.TempDir()) })
	for path, text := range syntax {
		add(t, path, text)
	}
	add(t, "none/b_test.go", "package none\n\nfunc Fuzzier(f *testing.F) {}\n") // go vet would not accept it
	for _, test := range []struct{ patterns, want string }{
		{"./...", syntaxTargets},
		{".", ". FuzzRoot"},
		{"./plain", "./plain Fuzz|./plain FuzzOutside|./plain FuzzSame|./plain Fuzz_x"},
		{"./alias ./alias/... ./lines", "./alias FuzzSame|./lines FuzzLines"},
		{"./none", ""},
	} {
		if declared, err := written(strings.Fields(test.patterns)); err != nil || names(targetsOf(declared)) != test.want {
			t.Errorf("%s: %s, error %v", test.patterns, names(targetsOf(declared)), err)
		}
	}
	for path, text := range excluded {
		add(t, path, text)
	}
	all := strings.Split(syntaxTargets+"|./plain FuzzTagged|./alias FuzzTagged|./hidden FuzzTagged", "|")
	slices.Sort(all)
	if declared, err := written([]string{"./..."}); err != nil || names(targetsOf(declared)) != strings.Join(all, "|") {
		t.Errorf("%s, error %v", names(targetsOf(declared)), err)
	}

	// A file with an error is a problem, but what can be read still counts.
	add(t, "damaged/a_test.go", "package a\n\nfunc FuzzBefore(f *testing.F) {}\n\nfunc {\n")
	if declared, err := written([]string{"./damaged"}); err == nil || names(targetsOf(declared)) != "./damaged FuzzBefore" {
		t.Errorf("%s, error %v", names(targetsOf(declared)), err)
	}
	if _, err := written([]string{"./missing"}); err == nil {
		t.Error("a missing directory is no error")
	}
}

func TestTargetsAreLeftOut(t *testing.T) {
	const left = ": the time for all targets was over, or the run was interrupted\n"
	t.Run("the time is over", func(t *testing.T) {
		_, results, err := trial(t, t.Context(), &fake{list: "a.FuzzOne a.FuzzTwo"}, 0)
		if err == nil || read(t, results, "summary.txt") != "SKIPPED ./a FuzzOne"+left+"SKIPPED ./a FuzzTwo"+left+totals("complete", 2, 0, 0, 0, 2) {
			t.Errorf("error %v, summary:\n%s", err, read(t, results, "summary.txt"))
		}
	})
	t.Run("the run is interrupted", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		f := &fake{list: "a.FuzzOne a.FuzzTwo", tests: map[string]func(context.Context, io.Writer) error{
			"FuzzOne": func(_ context.Context, out io.Writer) error { cancel(); io.WriteString(out, good); return nil },
		}}
		_, results, err := trial(t, ctx, f, time.Hour)
		if err == nil || read(t, results, "summary.txt") != "FAILED  ./a FuzzOne: the run was interrupted\nSKIPPED ./a FuzzTwo"+left+totals("complete", 2, 1, 0, 1, 1) {
			t.Errorf("error %v, summary:\n%s", err, read(t, results, "summary.txt"))
		}
	})
}

func TestResultsAreNeverMixed(t *testing.T) {
	dir := tempdir.New(t)
	if err := os.WriteFile(filepath.Join(dir, "summary.txt"), []byte("old"), 0o666); err != nil {
		t.Fatal(err)
	}
	f := &fake{list: "a.FuzzOne"}
	err := runner{results: dir, out: io.Discard, command: f.command}.run(t.Context(), nil)
	if err == nil || !strings.Contains(err.Error(), "is not an empty directory") || len(f.calls) > 0 || read(t, dir, "summary.txt") != "old" {
		t.Errorf("error %v, commands %q", err, f.calls)
	}
}

func TestShards(t *testing.T) {
	t.Chdir(tempdir.New(t))
	t.Cleanup(func() { os.Chdir(os.TempDir()) })
	// Deliberately put names out of order and repeat a name across packages.
	add(t, "a/main_test.go", "package a\nfunc FuzzZ(f *testing.F) {}\nfunc FuzzB(f *testing.F) {}\nfunc FuzzA(f *testing.F) {}")
	add(t, "b/main_test.go", "package b\nfunc FuzzA(f *testing.F) {}\nfunc FuzzX(f *testing.F) {}")
	for i, want := range [][]string{{"./a FuzzA", "./b FuzzX"}, {"./a FuzzB"}, {"./a FuzzZ"}, {"./b FuzzA"}} {
		f := &fake{}
		dir := fmt.Sprintf("results-%d", i)
		r := runner{shard: i, shards: 4, budget: 4 * time.Second, limit: time.Hour, parallel: 2, results: dir, out: io.Discard, command: f.command}
		if err := r.run(t.Context(), []string{"./..."}); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, line := range strings.Split(read(t, dir, "summary.txt"), "\n") {
			if s, ok := strings.CutPrefix(line, "passed  "); ok {
				name, _, _ := strings.Cut(s, ":")
				got = append(got, name)
			}
		}
		if !slices.Equal(got, want) || len(f.calls) != 3+len(want) {
			t.Fatalf("shard %d: got %v, want %v, commands %q", i, got, want, f.calls)
		}
	}
	// A missing target fails discovery even if this shard ran its own target.
	add(t, "b/hidden_test.go", "//go:build never\n\npackage b\nfunc FuzzHidden(f *testing.F) {}")
	r := runner{shard: 1, shards: 4, budget: 4 * time.Second, limit: time.Hour, results: "partial", out: io.Discard, command: new(fake).command}
	err := r.run(t.Context(), []string{"./..."})
	summary := read(t, "partial", "summary.txt")
	if err == nil || !strings.Contains(summary, "passed  ./a FuzzB") || !strings.Contains(summary, "FuzzHidden") {
		t.Fatalf("incomplete discovery: %v", err)
	}
}

func TestArguments(t *testing.T) {
	t.Chdir(tempdir.New(t))
	t.Cleanup(func() { os.Chdir(os.TempDir()) })
	for _, flags := range [][]string{{"-shard", "-1"}, {"-shards", "0"}, {"-shards", "4", "-shard", "4"}} {
		if err := start(t.Context(), append([]string{"-out", "x"}, flags...), io.Discard, io.Discard); err == nil {
			t.Errorf("%q is accepted", flags)
		}
	}
	for _, args := range [][]string{{}, {"-out", "x", "-time", "0s"}, {"-out", "x", "-time", "1500ms"}, {"-out", "x", "-parallel", "0"}, {"-unknown"}, {"-out", "x", "internal/lexer"}, {"-out", "x", "all"}, {"-out", "x", "../x"}, {"-out", "x", "./a/../b"}, {"-out", "x", "./a..."}, {"-out", "x", "./.a"}, {"-out", "x", "..."}} {
		if err := start(t.Context(), args, io.Discard, io.Discard); err == nil {
			t.Errorf("%q is accepted", args)
		}
	}
	if _, err := os.Stat("x"); err == nil {
		t.Error("the directory for the results was created")
	}
	for _, pattern := range []string{".", "./...", "./a", "./a/b_c.d/..."} {
		if err := checkPattern(pattern); err != nil {
			t.Error(err)
		}
	}
}
