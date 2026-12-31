package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
		// It would turn a failure into a success.
		if got := matches(`^ *(?:- )?(continue-on-error:.*)$`, jobs); len(got) > 0 {
			t.Errorf("%s has %q", name, got)
		}
	}
}

// wantFuzz are the steps of the job for fuzzing, as fileSteps describes them,
// with sorted flags. Without a package, the tool tests all of them.
var wantFuzz = []string{
	"run go test -tags=integration -count=1 ./tools/fuzz",
	`run go build -o "$RUNNER_TEMP/fuzz-tool" ./tools/fuzz` + "\n" +
		`exec "$RUNNER_TEMP/fuzz-tool" -limit 85m -out "$RUNNER_TEMP/fuzz" -parallel 4 -shard "$SHARD" -shards "$SHARDS" -time 60s` +
		"; SHARD=${{ matrix.shard }}; SHARDS=${{ strategy.job-total }}; timeout-minutes=95",
	"actions/upload-artifact; if-no-files-found=warn; if=always(); name=fuzz-results-${{ matrix.shard }}; path=${{ runner.temp }}/fuzz/",
}

// checkFuzz returns what is wrong with the jobs for fuzzing in extended.yml.
func checkFuzz(jobs string) (problems []string) {
	body := jobBody(jobs, "fuzz")
	shards := strings.Split(strings.Join(matches(`^        shard: *\[(.*)\]`, body), ""), ",")
	for i, shard := range shards {
		if strings.TrimSpace(shard) != strconv.Itoa(i) {
			problems = append(problems, fmt.Sprintf("the shards are %q", shards))
			break
		}
	}
	if got := matches(`^      fail-fast: *(\w+)`, body); !slices.Equal(got, []string{"false"}) {
		problems = append(problems, fmt.Sprintf("fail-fast is %q", got))
	}
	steps := fileSteps(jobs, "fuzz")
	for i, step := range steps {
		// Every flag is written with its value behind a space. Anything else, for
		// example a package, moves the pairs and does not fit.
		before, rest, _ := strings.Cut(step, `/fuzz-tool" -`)
		if flags, settings, found := strings.Cut("-"+rest, "; "); found {
			pairs := slices.Collect(slices.Chunk(strings.Split(flags, " "), 2))
			slices.SortFunc(pairs, slices.Compare)
			steps[i] = before + `/fuzz-tool" ` + strings.Join(slices.Concat(pairs...), " ") + "; " + settings
		}
	}
	if !slices.Equal(steps, wantFuzz) {
		problems = append(problems, fmt.Sprintf("the steps are\n  %s\ninstead of\n  %s", strings.Join(steps, "\n  "), strings.Join(wantFuzz, "\n  ")))
	}
	return problems
}

// TestShardsOfWorkflow makes sure that the jobs for fuzzing test all targets
// together. With a wrong command, every job could pass and targets be left out.
func TestShardsOfWorkflow(t *testing.T) {
	_, jobs := readWorkflow(t, "extended.yml")
	for _, problem := range checkFuzz(jobs) {
		t.Error(problem)
	}
	jobs = regexp.MustCompile(`(\S) +`).ReplaceAllString(jobs, "$1 ") // so that the changes below fit
	reordered := strings.NewReplacer("-time 60s", "-parallel 4", "-parallel 4", "-time 60s").Replace(jobs)
	if problems := checkFuzz(reordered); reordered == jobs || len(problems) > 0 {
		t.Errorf("flags in another order: got %q", problems)
	}
	for old, replacement := range map[string]string{
		`-shards "$SHARDS"`:          `-shards "$SHARDS" ./internal/resolver`,
		`-shard "$SHARD"`:            `-shard "$SHARD" -shard 0`,
		"          exec ":            "          # exec ",
		"- name: Fuzz all targets\n": "- name: Fuzz all targets\n        if: matrix.shard == 0\n",
	} {
		if changed := strings.Replace(jobs, old, replacement, 1); changed == jobs || len(checkFuzz(changed)) == 0 {
			t.Errorf("not found: %q instead of %q", replacement, old)
		}
	}
}

// wantFiles are the steps of release.yml that load, use or keep files, in their
// order, as fileSteps describes them.
var wantFiles = map[string][]string{
	"build-linux": { // Build Windows has the same steps
		`run if [[ "$RUNNER_OS" == "Linux" ]]; then` + "\ngo test -tags=integration -count=1 ./tools/release" +
			"\nelse\ngo test -tags=integration -count=1 -skip '^TestArtifacts$' ./tools/release\nfi",
		"run go run ./tools/release",
		"run go test -tags=integration -count=1 -v -run '^TestArtifacts$' ./tools/release; LEGACYSCOPE_DIST=${{ github.workspace }}/dist",
		"actions/upload-artifact; if-no-files-found=error; name=build-${{ runner.os }}; path=dist/",
	},
	"compare": {
		checkBuildsStep, loadLinuxStep, loadWindowsStep,
		`run go run ./tools/release compare "$RUNNER_TEMP/linux" "$RUNNER_TEMP/windows"`,
	},
	"native": {
		loadLinuxStep,
		`run go test -tags=integration -count=1 -v -run '^TestNativeArtifact$' ./tools/release` +
			`; LEGACYSCOPE_DIST=${{ runner.temp }}/linux; LEGACYSCOPE_NATIVE=${{ matrix.platform }}; LEGACYSCOPE_PROOF=${{ runner.temp }}/${{ matrix.file }}.json`,
		`actions/upload-artifact; if-no-files-found=error; name=proof-${{ matrix.file }}; path=${{ runner.temp }}/${{ matrix.file }}.json`,
	},
	"bundle": {
		checkBuildsStep, loadLinuxStep, loadWindowsStep,
		`actions/download-artifact; merge-multiple=true; path=${{ runner.temp }}/proofs; pattern=proof-*`,
		`run go run ./tools/release summary -mode "$MODE" -tag "$TAG" -commit "$GITHUB_SHA" -ci "$CI_RESULTS" -extended "$EXTENDED_RESULTS"` +
			` -proofs "$RUNNER_TEMP/proofs" "$RUNNER_TEMP/linux" "$RUNNER_TEMP/windows" | tee "$RUNNER_TEMP/summary.md"` +
			`; CI_RESULTS=${{ needs.ci.outputs.results }}; EXTENDED_RESULTS=${{ needs.extended.outputs.results }}`,
		`actions/upload-artifact; if-no-files-found=error; name=${{ needs.version.outputs.name }}; path=${{ runner.temp }}/linux/`,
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

func jobBody(jobs, job string) string {
	_, text, _ := strings.Cut("\n"+jobs, "\n  "+job+":\n")
	if end := regexp.MustCompile(`(?m)^  [\w-]+:`).FindStringIndex(text); end != nil {
		text = text[:end[0]]
	}
	return text
}

// fileSteps describes the steps of a job that have to do with artifacts or with
// the tools for releases and fuzzing. It knows only the YAML that the workflows
// use: a step that is written in another way is described differently, and the
// test fails.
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

	text := jobBody(jobs, job)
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

// describeStep returns the action or the commands of a step, one in each line and
// without comments, and its settings sorted by name. The result is empty if
// fileSteps leaves the step out.
func describeStep(step string, aliases map[string]string) string {
	var action string
	var settings, commands []string
	isCommand, continues := false, false
	for line := range strings.Lines(step) {
		line = strings.TrimRight(line, "\n")
		if isCommand && (line == "" || strings.HasPrefix(line, "          ")) {
			text, hasNext := strings.CutSuffix(line, "\\")
			text = strings.Join(strings.Fields(text), " ")
			if continues {
				commands[len(commands)-1] += " " + text
			} else if text == "" || text[0] == '#' {
				continue
			} else {
				commands = append(commands, text)
			}
			continues = hasNext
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
		case !isOfStep && (k[2] == "retention-days" || k[2] == "compression-level"):
			continue
		case !isOfStep:
			settings = append(settings, k[2]+"="+value)
		case k[2] == "uses":
			action, _, _ = strings.Cut(value, "@")
		case k[2] == "run":
			if isCommand = value == "|"; !isCommand {
				commands = []string{strings.Join(strings.Fields(value), " ")}
			}
		case k[2] != "name" && k[2] != "id" && k[2] != "env" && k[2] != "with":
			settings = append(settings, k[2]+"="+value) // for example a condition
		}
	}
	run := strings.Join(commands, "\n")
	switch {
	case strings.HasSuffix(action, "-artifact"):
	case strings.Contains(run, "tools/release"), strings.Contains(run, "tools/fuzz"):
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
	// The final artifact must wait for every check, including the native runs.
	needs := matches(`^    needs: *\[([^\]]*)\]`, jobBody(jobs, "bundle"))
	if len(needs) != 1 {
		problems = append(problems, "missing bundle dependencies")
	} else {
		jobsNeeded := strings.Fields(strings.ReplaceAll(needs[0], ",", " "))
		slices.Sort(jobsNeeded)
		if !slices.Equal(jobsNeeded, []string{"build-linux", "build-windows", "ci", "compare", "extended", "native", "version"}) {
			problems = append(problems, "wrong bundle dependencies")
		}
	}
	if body := jobBody(jobs, "build-windows"); !strings.Contains(body, "\n    steps: *build\n") || !strings.Contains(body, "\n    outputs: *build-outputs\n") {
		problems = append(problems, "the job build-windows differs from build-linux")
	}
	for _, job := range []string{"build-linux", "compare", "native", "bundle"} {
		got, want := fileSteps(jobs, job), wantFiles[job]
		// Both downloads have to follow the ID check, in either order.
		if len(got) >= 3 && got[1] == loadWindowsStep && got[2] == loadLinuxStep {
			got[1], got[2] = got[2], got[1]
		}
		if !slices.Equal(got, want) {
			problems = append(problems, fmt.Sprintf("the job %s has the steps\n  %s\ninstead of\n  %s", job, strings.Join(got, "\n  "), strings.Join(want, "\n  ")))
		}
	}
	// With one of these, a failure would not stop the jobs that follow.
	for _, line := range matches(`^ *(?:- )?((?:if|continue-on-error):.*)$`, jobs) {
		problems = append(problems, fmt.Sprintf("a job or a step has %q", line))
	}
	return problems
}

// TestFilesOfWorkflow makes sure that release.yml checks, compares, starts and
// keeps the right files, and exercises representative failures.
func TestFilesOfWorkflow(t *testing.T) {
	_, jobs := readWorkflow(t, "release.yml")
	for _, problem := range checkFilesOfWorkflow(jobs) {
		t.Error(problem)
	}

	reordered := strings.NewReplacer("- *load-linux\n", "- *load-windows\n", "- *load-windows\n", "- *load-linux\n").Replace(jobBody(jobs, "bundle"))
	reordered = strings.Replace(jobs, jobBody(jobs, "bundle"), reordered, 1)
	if reordered == jobs || len(checkFilesOfWorkflow(reordered)) != 0 {
		t.Error("expected independent downloads to work in either order")
	}
	for _, test := range []struct{ job, old, replacement, reason string }{
		{"build-linux", "LEGACYSCOPE_DIST:", "OTHER:", "the job build-linux"}, // TestArtifacts would build files of its own
		{"build-windows", "steps: *build\n", "steps:\n      - *checkout\n", "the job build-windows"},
		{"compare", "artifact-ids: ${{ needs.build-windows", "artifact-ids: ${{ needs.build-linux", "the job compare"},
		{"compare", "      - &check-builds\n", "      - name: Early\n        uses: actions/download-artifact@v8\n      - &check-builds\n", "the job compare"},
		{"compare", "      - name: Compare\n", "      - name: Compare\n        continue-on-error: true\n", "a job or a step has"},
		{"native", "      - *load-linux\n", "      - *load-windows\n", "the job native"},
		{"native", "      - *load-linux\n", "      - name: Early\n        uses: *upload\n      - *load-linux\n", "the job native"},
		{"bundle", "native", "unrelated", "wrong bundle dependencies"},
		{"bundle", "path: ${{ runner.temp }}/linux/", "path: ${{ runner.temp }}/windows/", "the job bundle"},
		{"bundle", "      - name: Check all results\n", "      - name: Early\n        uses: *upload\n      - name: Check all results\n", "the job bundle"},
	} {
		body := jobBody(jobs, test.job)
		changed := strings.Replace(body, test.old, test.replacement, 1)
		if changed == body {
			t.Fatalf("missing %q in %s", test.old, test.job)
		}
		problems := checkFilesOfWorkflow(strings.Replace(jobs, body, changed, 1))
		if !slices.ContainsFunc(problems, func(s string) bool { return strings.HasPrefix(s, test.reason) }) {
			t.Errorf("replacing %q in %s: got %q, want %q", test.old, test.job, problems, test.reason)
		}
	}
}
