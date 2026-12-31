package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// grace is the time that a target can need in addition, for example to compile
// its package and to make an input smaller. A target that needs more is stopped.
const grace = 5 * time.Minute

type runner struct {
	budget        time.Duration // for each target
	limit         time.Duration // for all targets
	parallel      int
	shard, shards int
	results       string // the directory
	out           io.Writer
	command       func(ctx context.Context, out io.Writer, args ...string) error // runs Go
}

type target struct {
	pkg  string // the path relative to the current directory, for example "./internal/lexer"
	name string
}

func (t target) String() string { return t.pkg + " " + t.name }

// places gives every target a path of its own for its results, for example
// "internal/lexer@FuzzLexer", and "@FuzzRoot" in the package ".". Go does not
// allow "@" in the path of a package, so no path is equal to another one or lies
// inside of it. Names that differ only in upper and lower case get a number,
// because Windows and macOS do not distinguish them.
func places(targets []target) []string {
	var result []string
	used := map[string]int{}
	for _, t := range targets {
		place := strings.TrimPrefix(strings.TrimPrefix(t.pkg, "."), "/") + "@" + t.name
		key := strings.ToLower(place)
		used[key]++
		if used[key] > 1 {
			place += "-" + strconv.Itoa(used[key])
		}
		result = append(result, place)
	}
	return result
}

func (t target) corpus() string {
	return filepath.Join(filepath.FromSlash(t.pkg), "testdata", "fuzz", t.name)
}

// minimize limits the work on one input. If Go finds an input that reaches new
// code, it makes the input smaller, by default for up to a minute. For a target
// whose steps are not always the same, for example because of the order of a map,
// this never succeeds and takes the whole time, so nothing else is tested.
const minimize = "100x"

func (r runner) arguments(t target) []string {
	return []string{"test", t.pkg, "-run", "^$", "-fuzz", "^" + t.name + "$", "-fuzztime", r.budget.String(), "-fuzzminimizetime", minimize, "-parallel", strconv.Itoa(r.parallel)}
}

// run tests the selected targets. The error is nil only if the list of targets is
// complete, the selection is not empty, and all selected targets passed. If the
// list is not complete, the targets on it are tested nevertheless.
func (r runner) run(ctx context.Context, patterns []string) error {
	if err := os.MkdirAll(r.results, 0o777); err != nil {
		return err
	}
	if entries, err := os.ReadDir(r.results); err != nil || len(entries) > 0 {
		return errors.Join(err, fmt.Errorf("%s is not an empty directory", r.results))
	}
	if runtime.GOOS == "windows" {
		fmt.Fprint(r.out, "On Windows, an input that never ends is not noticed. Use Linux to look for one.\n\n")
	}
	begin := time.Now()
	targets, problem := r.discover(ctx, patterns)
	discovered := len(targets)
	if len(targets) == 0 {
		problem = errors.Join(problem, errors.New("no fuzz targets were found"))
	}
	var group string
	if r.shards > 1 {
		// Every machine starts from the same order, independent of file order.
		slices.SortFunc(targets, func(a, b target) int {
			if a.pkg != b.pkg {
				return strings.Compare(a.pkg, b.pkg)
			}
			return strings.Compare(a.name, b.name)
		})
	}
	places := places(targets) // of all shards, so that their results can be put together
	if r.shards > 1 {
		selected, placesOfSelected := targets[:0], places[:0]
		for i, t := range targets {
			if i%r.shards == r.shard {
				selected, placesOfSelected = append(selected, t), append(placesOfSelected, places[i])
			}
		}
		targets, places = selected, placesOfSelected
		group = fmt.Sprintf("Shard:      %d of %d (zero-based)\nSelected:   %d\n", r.shard, r.shards, len(targets))
		if len(targets) == 0 {
			problem = errors.Join(problem, errors.New("no targets assigned to this shard"))
		}
	}
	if problem != nil {
		fmt.Fprintf(r.out, "%v\n\n", problem)
	}

	var lines strings.Builder
	passed, failed, skipped := 0, 0, 0
	for i, t := range targets {
		status, text := "", ""
		if ctx.Err() != nil || time.Since(begin) >= r.limit {
			skipped++
			status, text = "SKIPPED", "the time for all targets was over, or the run was interrupted"
		} else if inputs, reason, err := r.test(ctx, t, places[i]); err != nil {
			return err // the results cannot be written
		} else if reason != "" {
			failed++
			status, text = "FAILED", reason
		} else {
			passed++
			status, text = "passed", fmt.Sprintf("%d inputs", inputs)
		}
		line := fmt.Sprintf("%-7s %v: %s\n", status, t, text)
		lines.WriteString(line)
		fmt.Fprintf(r.out, "[%d/%d] %s", i+1, len(targets), line)
	}

	discovery, reasons := "complete", ""
	if problem != nil {
		discovery, reasons = "INCOMPLETE, the reasons are below", fmt.Sprintf("\n%v\n", problem)
		problem = errors.New("the list of targets is not complete")
	}
	summary := fmt.Sprintf("\nDiscovery:  %s\nDiscovered: %d\n%sExecuted:   %d\nPassed:     %d\nFailed:     %d\nSkipped:    %d\n%s",
		discovery, discovered, group, passed+failed, passed, failed, skipped, reasons)
	fmt.Fprint(r.out, summary)
	if err := os.WriteFile(filepath.Join(r.results, "summary.txt"), []byte(lines.String()+summary), 0o666); err != nil {
		return err
	}
	if passed < len(targets) {
		problem = errors.Join(problem, fmt.Errorf("%d of %d targets have not passed", len(targets)-passed, len(targets)))
	}
	return problem
}

// testFiles makes "go list" print the test files that Go uses, for example
// "legacyscope/internal/lexer/fuzz_test.go".
const testFiles = `{{range .TestGoFiles}}{{$.ImportPath}}/{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}{{$.ImportPath}}/{{.}}{{"\n"}}{{end}}`

// discover returns the fuzz targets in all files that Go uses, if their package
// can be compiled and started. The error says why the list is not complete. The
// targets that were found are returned nevertheless.
//
// The names come only from the source files. "go test -list" also prints them,
// but together with everything that the package itself prints, for example in a
// function init, so its lines prove nothing.
func (r runner) discover(ctx context.Context, patterns []string) ([]target, error) {
	var module, files, list bytes.Buffer
	if err := r.command(ctx, &module, "list", "-m"); err != nil {
		return nil, message("the module was not found", err, module.String())
	}
	var problems []error
	if err := r.command(ctx, &files, append([]string{"list", "-e", "-f", testFiles}, patterns...)...); err != nil {
		problems = append(problems, message("Go could not list the test files", err, files.String()))
	}
	failure := r.command(ctx, &list, append([]string{"test", "-json", "-list", "^Fuzz"}, patterns...)...)
	works, output := packagesThatWork(list.String())
	if failure != nil {
		problems = append(problems, message("Go could not search all packages", failure, output))
	}
	declared, err := written(patterns)
	problems = append(problems, err)

	isUsed := map[string]bool{}
	for line := range strings.Lines(files.String()) {
		isUsed[strings.TrimSpace(line)] = true
	}
	var used []declaration
	for _, d := range declared {
		importPath := strings.TrimSpace(module.String()) + strings.TrimPrefix(d.pkg, ".")
		if works[importPath] && isUsed[importPath+"/"+d.file] {
			used = append(used, d)
		}
	}
	targets := targetsOf(used)
	if missing := without(targetsOf(declared), targets); missing != "" {
		problems = append(problems, errors.New("these targets are in the source files, but Go does not use them, for example because of a build tag or an error in their package:"+missing))
	}
	return targets, errors.Join(problems...)
}

func message(text string, err error, output string) error {
	return errors.New(strings.TrimSpace(fmt.Sprintf("%s: %v\n%s", text, err, output)))
}

// packagesThatWork reads the events of "go test -json" and returns the packages
// without an error, and the output of all others.
func packagesThatWork(events string) (works map[string]bool, output string) {
	type event struct{ Action, Package, Output string }
	var all []event
	works = map[string]bool{}
	for line := range strings.Lines(events) {
		var e event
		if json.Unmarshal([]byte(line), &e) != nil {
			e = event{Output: line} // Go itself has an error
		}
		if e.Action == "pass" || e.Action == "skip" {
			works[e.Package] = true
		}
		all = append(all, e)
	}
	var text strings.Builder
	for _, e := range all {
		if !works[e.Package] {
			text.WriteString(e.Output)
		}
	}
	return works, text.String()
}

// test runs one target. The reason is empty if it has passed.
func (r runner) test(ctx context.Context, t target, place string) (inputs int, reason string, err error) {
	path := filepath.Join(r.results, "logs", filepath.FromSlash(place)+".log")
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		return 0, "", err
	}
	log, err := os.Create(path)
	if err != nil {
		return 0, "", err
	}
	before := inputsOf(t)
	limited, cancel := context.WithTimeout(ctx, r.budget+grace)
	failure := r.command(limited, log, r.arguments(t)...)
	if err := log.Close(); err != nil {
		cancel()
		return 0, "", err
	}
	text, err := os.ReadFile(path)
	if err != nil {
		cancel()
		return 0, "", err
	}
	found := slices.DeleteFunc(inputsOf(t), func(name string) bool { return slices.Contains(before, name) })
	switch {
	case ctx.Err() != nil:
		reason = "the run was interrupted"
	case limited.Err() != nil:
		reason = fmt.Sprintf("it was stopped, because it had not ended after %v", r.budget+grace)
	case failure != nil:
		reason = failure.Error()
	default:
		inputs, reason = judge(string(text), r.budget)
	}
	cancel()
	if len(found) > 0 {
		reason = "an input fails: " + strings.Join(found, ", ")
	}
	if reason == "" {
		return inputs, "", nil
	}
	fmt.Fprintf(r.out, "\n%s\n", text)
	return 0, reason, r.keep(t, place, reason, text, found)
}

var (
	seedsLine    = regexp.MustCompile(`(?m)^fuzz: elapsed: \S+, [a-z ]+: (\d+)/\d+ completed, now fuzzing`)
	progressLine = regexp.MustCompile(`(?m)^fuzz: elapsed: (\S+), (?:execs: (\d+) )?`)
)

// judge looks for the proof that a target was tested, because Go also reports a
// success if it was not: if no target has the name, if the target skips itself,
// if there was no time for the seeds, and if an input never ends. In the last
// case, Go waits a second for the process, then asks it to stop, and kills it
// after another second, so the time is too long by two seconds. An input that
// ends needs hardly more than one. On Windows, Go kills the process after the
// first second, so there is no difference.
//
// The times of Go begin before it reads the inputs that it has kept from earlier
// runs, but the time for the target begins with the first line. Both numbers are
// rounded to seconds, so the difference can be too small by one.
func judge(log string, budget time.Duration) (inputs int, reason string) {
	lines := progressLine.FindAllStringSubmatch(log, -1)
	if len(lines) == 0 {
		return 0, "no input was tried"
	}
	first, last := lines[0], lines[len(lines)-1]
	begin, err := time.ParseDuration(first[1])
	end, err2 := time.ParseDuration(last[1])
	if err != nil || err2 != nil {
		return 0, "the output of Go is not understood: " + last[0]
	}
	elapsed := end - begin
	if elapsed >= budget+2*time.Second {
		return 0, "an input did not end"
	}
	if last[2] == "" {
		return 0, "the time was over before all seeds were tried"
	}
	inputs, _ = strconv.Atoi(last[2])
	seeds := 0 // without any, there is no line about them
	if line := seedsLine.FindStringSubmatch(log); line != nil {
		seeds, _ = strconv.Atoi(line[1])
	}
	if inputs <= seeds {
		return 0, "no input was tried besides the seeds"
	}
	if elapsed < budget-time.Second {
		return 0, fmt.Sprintf("it ended after %v", elapsed)
	}
	return inputs, ""
}

// inputsOf returns the names of the inputs in testdata, where Go also writes an
// input that fails.
func inputsOf(t target) []string {
	entries, _ := os.ReadDir(t.corpus()) // usually, there is no such directory
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// keep stores everything that is needed to repeat a failure.
func (r runner) keep(t target, place, reason string, log []byte, inputs []string) error {
	directory := filepath.Join(r.results, "failures", filepath.FromSlash(place))
	command := strings.Join(r.arguments(t), " ")
	command = strings.NewReplacer("^$", "'^$'", "^"+t.name+"$", "'^"+t.name+"$'").Replace(command)
	text := fmt.Sprintf("Package: %s\nTarget:  %s\nReason:  %s\n\nCommand, in the directory backend:\n\n  go %s\n", t.pkg, t.name, reason, command)
	if len(inputs) == 0 {
		text += "\nGo has not saved an input.\n"
	} else {
		text += "\nTo repeat the failure, copy the directory \"input\" of this place over the directory backend, and run there:\n\n"
	}
	errs := []error{os.MkdirAll(directory, 0o777)}
	for _, name := range inputs {
		text += fmt.Sprintf("  go test %s -count=1 -run '^%s$/^%s$'\n", t.pkg, t.name, regexp.QuoteMeta(name))
		content, err := os.ReadFile(filepath.Join(t.corpus(), name))
		path := filepath.Join(directory, "input", t.corpus(), name)
		errs = append(errs, err, os.MkdirAll(filepath.Dir(path), 0o777), os.WriteFile(path, content, 0o666))
	}
	return errors.Join(append(errs,
		os.WriteFile(filepath.Join(directory, "output.log"), log, 0o666),
		os.WriteFile(filepath.Join(directory, "failure.txt"), []byte(text), 0o666))...)
}
