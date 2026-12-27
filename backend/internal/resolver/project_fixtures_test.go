package resolver

import (
	"encoding/json"
	"maps"
	"os"
	"path"
	"reflect"
	"testing"

	"legacyscope/internal/model"
)

// TestProjectsOfSamples compares the complete result with everything that the
// expected results contain.
func TestProjectsOfSamples(t *testing.T) {
	// Programs, procedures, variables, tables, columns, dependencies, diagnostics.
	numbers := map[string][7]int{
		"01-basic": {1, 0, 19, 0, 0, 0, 0}, "02-procedures": {2, 5, 10, 0, 0, 6, 1}, "03-program-calls": {5, 1, 9, 0, 0, 6, 3}, "04-copybooks": {6, 0, 11, 0, 0, 11, 8},
		"05-embedded-sql": {2, 1, 9, 6, 16, 34, 0}, "06-native-files": {3, 1, 4, 10, 0, 12, 10}, "07-dynamic-references": {4, 0, 6, 1, 0, 3, 8}, "08-circular-dependencies": {3, 1, 11, 0, 0, 8, 3},
		"09-unsupported-syntax": {3, 2, 2, 1, 2, 6, 11}, "10-ambiguous-references": {6, 3, 11, 4, 6, 18, 5}, "11-order-demo": {2, 1, 3, 1, 2, 6, 1},
	}
	entries, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	total, sum, compared := map[string]int{}, [7]int{}, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		scenario := entry.Name()
		compared++
		p := project(t, readProject(t, path.Join(samplesDir, scenario))...)
		got := [7]int{len(p.Programs), len(p.Procedures), len(p.Variables), len(p.Tables), len(p.Columns), len(p.Dependencies), len(p.Diagnostics)}
		if got != numbers[scenario] {
			t.Errorf("%s: got %v, want %v", scenario, got, numbers[scenario])
		}
		for i := range got {
			sum[i] += got[i]
		}

		want := readExpected(t, scenario)
		files := map[string]string{}
		for _, f := range p.Files {
			files[f.Path] = describeFile(f)
			total["files"]++
			total[string(f.Status)]++
		}
		if !maps.Equal(files, want.files) {
			t.Errorf("%s: got files\n%v\nwant\n%v", scenario, files, want.files)
		}

		wantDependencies := readExpectedDatabase(t, scenario).dependencies
		maps.Copy(wantDependencies, want.includes)
		calls, _, _ := readExpectedCalls(t, scenario)
		maps.Copy(wantDependencies, calls)
		dependencies := map[expectedDependency]bool{}
		for _, d := range p.Dependencies {
			dependencies[expectedDependency{d.Source, d.Target, string(d.Type), string(d.Resolution), d.AllColumns, d.Evidence}] = true
			total[string(d.Type)]++
			total[string(d.Resolution)]++
			if d.AllColumns {
				total["all columns"]++
			}
		}
		if !maps.Equal(dependencies, wantDependencies) {
			t.Errorf("%s: got dependencies\n%v\nwant\n%v", scenario, dependencies, wantDependencies)
		}

		codes := map[model.DiagnosticCode]int{}
		for _, d := range p.Diagnostics {
			codes[d.Code]++
			total[string(d.Severity)]++
			if d.MayHideDependencies {
				total["may hide dependencies"]++
			}
		}
		if !maps.Equal(codes, want.codes) {
			t.Errorf("%s: got diagnostics %v, want %v", scenario, codes, want.codes)
		}
	}
	if want := [7]int{37, 15, 95, 23, 26, 110, 50}; sum != want || compared != len(numbers) {
		t.Errorf("got %v in %d projects, want %v", sum, compared, want)
	}
	want := map[string]int{
		"files": 49, "PARSED": 34, "PARTIAL": 7, "SKIPPED": 7, "FAILED": 1,
		"CALLS": 35, "INCLUDES": 13, "READS": 21, "WRITES": 4, "UPDATES": 5, "DELETES": 4, "REFERENCES": 28, "EXACT": 100, "AMBIGUOUS": 10, "all columns": 16,
		"ERROR": 4, "WARNING": 40, "INFO": 6, "may hide dependencies": 42,
	}
	if !maps.Equal(total, want) {
		t.Errorf("got %v, want %v", total, want)
	}
}

// The complete example is compared with the report in all fields, with the
// identifiers and the order.
func TestProjectOfOrderDemo(t *testing.T) {
	var report model.AnalysisResult
	text, err := os.ReadFile(path.Join(expectedDir, "11-order-demo", "analyze.json"))
	if err == nil {
		err = json.Unmarshal(text, &report)
	}
	if err != nil {
		t.Fatal(err)
	}
	want := &ResolvedProject{
		Files: report.Files, Programs: report.Programs, Procedures: report.Procedures, Variables: report.Variables,
		Tables: report.Tables, Columns: report.Columns, Dependencies: report.Dependencies, Diagnostics: report.Diagnostics,
	}
	if got := project(t, readProject(t, path.Join(samplesDir, "11-order-demo"))...); !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%s\nwant\n%s", toJSON(t, got), toJSON(t, want))
	}
}
