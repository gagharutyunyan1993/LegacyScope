package main

import (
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

// TestBuildsOfWorkflow makes sure that release.yml loads each build once.
func TestBuildsOfWorkflow(t *testing.T) {
	_, jobs := readWorkflow(t, "release.yml")
	want := []string{"${{ needs.build-linux.outputs.files }}", "${{ needs.build-windows.outputs.files }}"}
	for _, key := range []string{"artifact-ids", "LINUX|WINDOWS"} {
		if got := matches(`^ +(?:`+key+`): (.*)$`, jobs); !slices.Equal(got, want) {
			t.Errorf("%s: got %q instead of %q", key, got, want)
		}
	}
	first := strings.Index(jobs, "artifact-ids:")
	if check := strings.Index(jobs, "tools/release builds"); check < 0 || check > first {
		t.Error("the numbers are not checked before the files are loaded")
	}
}
