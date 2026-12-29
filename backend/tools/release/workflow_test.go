package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// readWorkflow returns the text of a workflow before its jobs, and the jobs.
func readWorkflow(t *testing.T, name string) (head, jobs string) {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "workflows", name))
	if err != nil {
		t.Fatal(err)
	}
	head, jobs, found := strings.Cut(strings.ReplaceAll(string(text), "\r\n", "\n"), "\njobs:\n")
	if !found {
		t.Fatalf("%s has no jobs", name)
	}
	return head, jobs
}

// matches returns the first group of every match.
func matches(pattern, text string) (found []string) {
	for _, match := range regexp.MustCompile(`(?m)`+pattern).FindAllStringSubmatch(text, -1) {
		found = append(found, match[1])
	}
	return found
}

// TestJobsOfWorkflows makes sure that a release needs every job of the two
// workflows that release.yml calls. Whoever adds a job there must add it to the
// output "results" and to the lists in verify.go.
func TestJobsOfWorkflows(t *testing.T) {
	for name, want := range map[string][]string{"ci.yml": ciJobs, "extended.yml": extendedJobs} {
		head, jobs := readWorkflow(t, name)
		if got := matches(`^  ([^\s#][^:]*):`, jobs); !slices.Equal(got, want) {
			t.Errorf("%s has the jobs %q, and the tool expects %q", name, got, want)
		}
		var results []string
		for _, job := range want {
			results = append(results, job+"=${{ jobs."+job+".result }}")
		}
		if got := matches(`^ +([^\s=]*=\$\{\{ *jobs\..*)$`, head); !slices.Equal(got, results) {
			t.Errorf("%s returns the results %q instead of %q", name, got, results)
		}
	}
}

// wantFiles are the steps of release.yml that load, use or keep files, in their
// order, as fileSteps describes them.
var wantFiles = map[string][]string{
	"compare": {
		checkBuildsStep, loadLinuxStep, loadWindowsStep,
		`run go run ./tools/release compare "$RUNNER_TEMP/linux" "$RUNNER_TEMP/windows"`,
	},
	"native": {
		loadLinuxStep,
		`run go test -tags=integration -count=1 -v -run '^TestNativeArtifact$' ./tools/release` +
			`; LEGACYSCOPE_DIST=${{ runner.temp }}/linux; LEGACYSCOPE_NATIVE=${{ matrix.platform }}; LEGACYSCOPE_PROOF=${{ runner.temp }}/${{ matrix.file }}.json`,
		`actions/upload-artifact; if-no-files-found=error; name=proof-${{ matrix.file }}; path=${{ runner.temp }}/${{ matrix.file }}.json; retention-days=7`,
	},
	"bundle": {
		checkBuildsStep, loadLinuxStep, loadWindowsStep,
		`actions/download-artifact; merge-multiple=true; path=${{ runner.temp }}/proofs; pattern=proof-*`,
		`run go run ./tools/release summary -mode "$MODE" -tag "$TAG" -commit "$GITHUB_SHA" -ci "$CI_RESULTS" -extended "$EXTENDED_RESULTS"` +
			` -proofs "$RUNNER_TEMP/proofs" "$RUNNER_TEMP/linux" "$RUNNER_TEMP/windows" | tee "$RUNNER_TEMP/summary.md"` +
			`; CI_RESULTS=${{ needs.ci.outputs.results }}; EXTENDED_RESULTS=${{ needs.extended.outputs.results }}`,
		`actions/upload-artifact; compression-level=0; if-no-files-found=error; name=${{ needs.version.outputs.name }}; path=${{ runner.temp }}/linux/; retention-days=30`,
	},
}

const (
	checkBuildsStep = `run go run ./tools/release builds "$LINUX" "$WINDOWS"` +
		`; LINUX=${{ needs.build-linux.outputs.files }}; WINDOWS=${{ needs.build-windows.outputs.files }}`
	loadLinuxStep   = `actions/download-artifact; artifact-ids=${{ needs.build-linux.outputs.files }}; path=${{ runner.temp }}/linux`
	loadWindowsStep = `actions/download-artifact; artifact-ids=${{ needs.build-windows.outputs.files }}; path=${{ runner.temp }}/windows`
)

var (
	key   = regexp.MustCompile(`^( *)(?:- )?([\w-]+):(?: (.*))?$`)
	alias = regexp.MustCompile(`^\*([\w-]+)$`)
	named = regexp.MustCompile(`^&([\w-]+) ?(.*)$`)
)

// fileSteps describes the steps of a job that have to do with the files of a
// release. It knows only the YAML that release.yml uses: a step that is written
// in another way is described differently, and the test fails.
func fileSteps(jobs, job string) (steps []string) {
	aliases := map[string]string{} // the values and steps with a name
	parts := regexp.MustCompile(`(?m)^      - `).Split(jobs, -1)
	for i, part := range parts {
		// A step ends where the text is indented less.
		lines := strings.Split(part, "\n")
		if end := slices.IndexFunc(lines[1:], func(line string) bool { return line != "" && !strings.HasPrefix(line, "       ") }); end >= 0 {
			lines = lines[:end+1]
		}
		parts[i] = strings.Join(lines, "\n")
		if name := named.FindStringSubmatch(lines[0]); name != nil {
			aliases[name[1]] = strings.Join(lines[1:], "\n")
		}
		for _, line := range lines {
			if k := key.FindStringSubmatch(line); k != nil {
				if name := named.FindStringSubmatch(k[3]); name != nil {
					aliases[name[1]] = name[2]
				}
			}
		}
	}

	_, text, _ := strings.Cut("\n"+jobs, "\n  "+job+":\n")
	if end := regexp.MustCompile(`(?m)^  [\w-]+:`).FindStringIndex(text); end != nil {
		text = text[:end[0]]
	}
	for _, step := range regexp.MustCompile(`(?m)^      - `).Split(text, -1)[1:] {
		if name := alias.FindStringSubmatch(strings.TrimSpace(strings.Split(step, "\n")[0])); name != nil {
			step = aliases[name[1]]
		}
		if description := describeStep(step, aliases); description != "" {
			steps = append(steps, description)
		}
	}
	return steps
}

// describeStep returns the action or the command of a step, and its settings
// sorted by name. The result is empty if the step has nothing to do with files.
func describeStep(step string, aliases map[string]string) string {
	var action string
	var settings, command []string
	isCommand := false
	for line := range strings.Lines(step) {
		line = strings.TrimRight(line, "\n")
		if isCommand && strings.HasPrefix(line, "          ") {
			command = append(command, strings.Fields(strings.TrimSuffix(line, "\\"))...)
			continue
		}
		isCommand = false
		k := key.FindStringSubmatch(line)
		if k == nil {
			continue
		}
		value, _, _ := strings.Cut(k[3], " #")
		if name := alias.FindStringSubmatch(value); name != nil {
			value = aliases[name[1]]
		} else if name := named.FindStringSubmatch(value); name != nil {
			value = name[2]
		}
		switch isOfStep := len(k[1]) <= 8; {
		case !isOfStep:
			settings = append(settings, k[2]+"="+value)
		case k[2] == "uses":
			action, _, _ = strings.Cut(value, "@")
		case k[2] == "run":
			if isCommand = value == "|"; !isCommand {
				command = strings.Fields(value)
			}
		case k[2] != "name" && k[2] != "id" && k[2] != "env" && k[2] != "with":
			settings = append(settings, k[2]+"="+value) // for example a condition
		}
	}
	run := strings.Join(command, " ")
	switch {
	case strings.HasSuffix(action, "-artifact"):
	case strings.Contains(run, "tools/release"):
		action = "run " + run
	default:
		return ""
	}
	slices.Sort(settings)
	return strings.Join(append([]string{action}, settings...), "; ")
}

// checkFilesOfWorkflow returns what is wrong with the way of the files through
// release.yml.
func checkFilesOfWorkflow(jobs string) (problems []string) {
	for _, job := range []string{"compare", "native", "bundle"} {
		if got, want := fileSteps(jobs, job), wantFiles[job]; !slices.Equal(got, want) {
			problems = append(problems, fmt.Sprintf("the job %s has the steps\n  %s\ninstead of\n  %s", job, strings.Join(got, "\n  "), strings.Join(want, "\n  ")))
		}
	}
	// With one of these, a failure would not stop the jobs that follow.
	for _, line := range matches(`^ *(?:- )?((?:if|continue-on-error):.*)$`, jobs) {
		problems = append(problems, fmt.Sprintf("a job or a step has %q", line))
	}
	return problems
}

// TestFilesOfWorkflow makes sure that release.yml compares, starts and keeps the
// right files, and that every mistake there is found.
func TestFilesOfWorkflow(t *testing.T) {
	_, jobs := readWorkflow(t, "release.yml")
	for _, problem := range checkFilesOfWorkflow(jobs) {
		t.Error(problem)
	}

	for name, change := range map[string]struct{ job, old, new string }{
		"one number for both builds":      {"compare", "artifact-ids: ${{ needs.build-windows", "artifact-ids: ${{ needs.build-linux"},
		"check of the other numbers":      {"compare", "WINDOWS: ${{ needs.build-windows", "WINDOWS: ${{ needs.build-linux"},
		"check of one number":             {"compare", `builds "$LINUX" "$WINDOWS"`, `builds "$LINUX" "$LINUX"`},
		"check after the first files":     {"compare", "      - &load-linux\n", "      - &load-linux\n        name: Early\n        uses: *download\n      - &other\n"},
		"one directory for both builds":   {"compare", "path: ${{ runner.temp }}/windows", "path: ${{ runner.temp }}/linux"},
		"comparison of one directory":     {"compare", `"$RUNNER_TEMP/linux" "$RUNNER_TEMP/windows"`, `"$RUNNER_TEMP/linux" "$RUNNER_TEMP/linux"`},
		"no comparison":                   {"compare", `go run ./tools/release compare`, `echo`},
		"comparison may fail":             {"compare", "      - name: Compare\n", "      - name: Compare\n        continue-on-error: true\n"},
		"comparison has a condition":      {"compare", "      - name: Compare\n", "      - name: Compare\n        if: always()\n"},
		"job may fail":                    {"compare", "    timeout-minutes: 10\n", "    timeout-minutes: 10\n    continue-on-error: true\n"},
		"other files are started":         {"native", "      - *load-linux\n", "      - *load-windows\n"},
		"no files to start":               {"native", "      - *load-linux\n", ""},
		"another directory is started":    {"native", "LEGACYSCOPE_DIST: ${{ runner.temp }}/linux", "LEGACYSCOPE_DIST: ${{ github.workspace }}/dist"},
		"no expected platform":            {"native", "          LEGACYSCOPE_NATIVE: ${{ matrix.platform }}\n", ""},
		"another test":                    {"native", "TestNativeArtifact", "TestArtifacts"},
		"no proof":                        {"native", "        uses: *upload\n", "        run: echo\n"},
		"proof before the start":          {"native", "      - *load-linux\n", "      - name: Early\n        uses: *upload\n      - *load-linux\n"},
		"numbers are not checked again":   {"bundle", "      - *check-builds\n", ""},
		"files of Linux twice":            {"bundle", "      - *load-windows\n", "      - *load-linux\n"},
		"files in another order":          {"bundle", "      - *load-linux\n      - *load-windows\n", "      - *load-windows\n      - *load-linux\n"},
		"check after the files":           {"bundle", "      - *check-builds\n      - *load-linux\n", "      - *load-linux\n      - *check-builds\n"},
		"other proofs":                    {"bundle", "pattern: proof-*", "pattern: build-*"},
		"summary of one directory":        {"bundle", `"$RUNNER_TEMP/linux" "$RUNNER_TEMP/windows"`, `"$RUNNER_TEMP/linux" "$RUNNER_TEMP/linux"`},
		"summary without the results":     {"bundle", `-extended "$EXTENDED_RESULTS" `, ""},
		"results of one workflow":         {"bundle", "needs.extended.outputs.results", "needs.ci.outputs.results"},
		"files that were not started":     {"bundle", "path: ${{ runner.temp }}/linux/", "path: ${{ runner.temp }}/windows/"},
		"files are kept before the check": {"bundle", "      - name: Check all results\n", "      - name: Early\n        uses: *upload\n      - name: Check all results\n"},
		"files are kept without a check":  {"bundle", "go run ./tools/release summary", "echo"},
	} {
		// The change concerns the first place behind the beginning of the job.
		at := strings.Index(jobs, "\n  "+change.job+":\n")
		if at < 0 || !strings.Contains(jobs[at:], change.old) {
			t.Errorf("%s: %q was not found", name, change.old)
			continue
		}
		if changed := jobs[:at] + strings.Replace(jobs[at:], change.old, change.new, 1); len(checkFilesOfWorkflow(changed)) == 0 {
			t.Errorf("not found: %s", name)
		}
	}
}
