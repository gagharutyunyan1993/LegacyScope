package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/pipeline"
	"legacyscope/internal/report"
	"legacyscope/internal/tempdir"
)

// TestChanges analyzes one directory again and again while its files change.
// The complete comparison of each report finds everything that is left from an
// earlier state.
func TestChanges(t *testing.T) {
	const n, target = 32, "column:ORDERS.AMOUNT"
	one, two := settlement(n, "LIBA"), settlement(n, "LIBA", "LIBB")
	silent := one.with("SETTLE.rpgle", strings.Replace(one["SETTLE.rpgle"], callPosting+"\n", "", 1))
	first, both := []string{"LIBA"}, []string{"LIBA", "LIBB"}

	root, reports := tempdir.New(t), tempdir.New(t)
	var texts []string                  // of the reports, as they were written
	var results []*model.AnalysisResult // of the same analyses in this process
	current := sources{}
	for i, step := range []struct {
		name                                   string
		files                                  sources
		libraries                              []string
		isSilent                               bool
		wantFiles, wantDependencies, wantItems int
	}{
		{"initial", one, first, false, 35, 69, 35},
		{"second library", two, both, false, 36, 74, 37},
		{"damaged file", two.damaged(), both, false, 37, 74, 37},
		{"damaged file removed", two, both, false, 36, 74, 37},
		{"second library removed", one, first, false, 35, 69, 35},
		{"call removed", silent, first, true, 35, 68, 2},
		{"empty project", sources{}, nil, false, 0, 0, 0},
		{"everything restored", one, first, false, 35, 69, 35},
	} {
		update(t, root, current, step.files)
		current = step.files
		if len(current) == 0 {
			result := parse(t, succeed(t, "", "analyze", root))
			if got := countsOf(result); got != (counts{}) {
				t.Errorf("%s: got %+v", step.name, got)
			}
			expect(current).reject(t, root, target)
			continue
		}
		e := expectSettlement(n, current, !step.isSilent, step.libraries...)
		file := filepath.Join(reports, fmt.Sprintf("%d.json", i))
		if text := succeed(t, e.messages(), "impact", root, "--target", target, "--output", file); text != "" {
			t.Errorf("%s: got the standard output %q", step.name, text)
		}
		text := readFile(t, file)
		got := parse(t, text)
		compare(t, step.name, got, e.withImpact(target))
		if len(got.Files) != step.wantFiles || len(got.Dependencies) != step.wantDependencies || len(got.Impact.Items) != step.wantItems || got.Impact.Complete != (current[badFile] == "") {
			t.Errorf("%s: got %+v and %d items, complete: %t", step.name, countsOf(got), len(got.Impact.Items), got.Impact.Complete)
		}
		texts = append(texts, text)

		result, err := pipeline.Analyze(root, pipeline.Options{Target: new(target)})
		noError(t, err)
		results = append(results, result)
	}

	// The same files give the same report, whatever was there in between.
	for _, same := range [][2]int{{0, 4}, {0, 6}, {1, 3}} {
		if texts[same[0]] != texts[same[1]] {
			t.Errorf("the reports %d and %d are different", same[0], same[1])
		}
	}
	// Later analyses change neither the files nor the results of earlier ones.
	entries, err := os.ReadDir(reports)
	noError(t, err)
	if len(entries) != len(texts) {
		t.Fatalf("got %d reports, want %d", len(entries), len(texts))
	}
	for i, entry := range entries {
		var text strings.Builder
		noError(t, report.Write(&text, results[i]))
		if file := readFile(t, filepath.Join(reports, entry.Name())); file != texts[i] || text.String() != texts[i] {
			t.Errorf("the report %s has changed", entry.Name())
		}
	}
}

// update changes the files of a directory from one state to another. Files
// that are the same in both are not touched.
func update(t testing.TB, root string, from, to sources) {
	t.Helper()
	for path := range from {
		if _, ok := to[path]; !ok {
			noError(t, os.Remove(filepath.Join(root, filepath.FromSlash(path))))
		}
	}
	to.write(t, root, slices.DeleteFunc(to.paths(), func(path string) bool {
		old, ok := from[path]
		return ok && old == to[path]
	}))
}
