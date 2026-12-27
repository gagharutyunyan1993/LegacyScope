package pipeline

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/report"
)

const expectedDir = "../../tests/fixtures/expected"

func TestReportsOfOrderDemo(t *testing.T) {
	for name, target := range map[string]*string{"analyze.json": nil, "impact.json": new("column:CUSTOMERS.CUSTOMER_ID")} {
		result, err := Analyze(filepath.Join(samplesDir, "11-order-demo"), Options{ProjectName: new("order-demo"), Target: target, AnalyzerVersion: "0.1.0"})
		noError(t, err)
		want, err := os.ReadFile(filepath.Join(expectedDir, "11-order-demo", name))
		noError(t, err)
		if got := write(t, result); got != string(want) {
			t.Errorf("%s: got\n%s", name, got)
		}
	}
}

// targetsOf returns the identifiers of all entities that can be targets, in
// the order of the report, and a column that does not exist for each table.
func targetsOf(result *model.AnalysisResult) (existing, missing []string) {
	for _, e := range result.Files {
		existing = append(existing, e.ID)
	}
	for _, e := range result.Programs {
		existing = append(existing, e.ID)
	}
	for _, e := range result.Procedures {
		existing = append(existing, e.ID)
	}
	for _, e := range result.Tables {
		existing = append(existing, e.ID)
		missing = append(missing, model.ColumnID(e.Schema, e.Name, "NOT_IN_THE_CODE"))
	}
	for _, e := range result.Columns {
		existing = append(existing, e.ID)
	}
	return existing, missing
}

// The numbers and the hash were calculated without this package.
func TestAllReports(t *testing.T) {
	want := map[string][8]int{
		"01-basic": {1, 1, 0, 19, 0, 0, 0, 0}, "02-procedures": {2, 2, 5, 10, 0, 0, 6, 1}, "03-program-calls": {4, 5, 1, 9, 0, 0, 6, 3}, "04-copybooks": {13, 6, 0, 11, 0, 0, 11, 8},
		"05-embedded-sql": {2, 2, 1, 9, 6, 16, 34, 0}, "06-native-files": {3, 3, 1, 4, 10, 0, 12, 10}, "07-dynamic-references": {3, 4, 0, 6, 1, 0, 3, 8}, "08-circular-dependencies": {5, 3, 1, 11, 0, 0, 8, 3},
		"09-unsupported-syntax": {6, 3, 2, 2, 1, 2, 6, 11}, "10-ambiguous-references": {8, 6, 3, 11, 4, 6, 18, 5}, "11-order-demo": {2, 2, 1, 3, 1, 2, 6, 1},
	}
	entries, err := os.ReadDir(samplesDir)
	noError(t, err)
	all := sha256.New()
	projects, reports, size := 0, 0, 0
	var sum [8]int
	targets := map[string]int{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		projects++
		run := func(target *string) *model.AnalysisResult {
			result, err := Analyze(filepath.Join(samplesDir, entry.Name()), Options{AnalyzerVersion: "0.1.0", Target: target})
			if err != nil {
				if target == nil {
					t.Fatal(err)
				}
				return nil
			}
			text := write(t, result)
			all.Write([]byte(text))
			reports++
			size += len(text)
			return result
		}
		result := run(nil)
		got := [8]int{len(result.Files), len(result.Programs), len(result.Procedures), len(result.Variables), len(result.Tables), len(result.Columns), len(result.Dependencies), len(result.Diagnostics)}
		if got != want[entry.Name()] {
			t.Errorf("%s: got %v, want %v", entry.Name(), got, want[entry.Name()])
		}
		for i := range sum {
			sum[i] += got[i]
		}
		existing, missing := targetsOf(result)
		for _, target := range existing {
			if result := run(&target); result != nil {
				targets["existing"]++
				targets["items"] += len(result.Impact.Items)
				for _, item := range result.Impact.Items {
					targets["steps"] += len(item.Path)
				}
				targets[fmt.Sprintf("complete %t", result.Impact.Complete)]++
			}
		}
		for _, target := range missing {
			if run(&target) != nil {
				targets["missing"]++
			}
		}
	}
	if projects != 11 || sum != [8]int{49, 37, 15, 95, 23, 26, 110, 50} {
		t.Errorf("got %d projects with %v", projects, sum)
	}
	for name, want := range map[string]int{"existing": 114, "missing": 13, "items": 125, "steps": 127, "complete true": 53, "complete false": 61} {
		if targets[name] != want {
			t.Errorf("%s: got %d, want %d", name, targets[name], want)
		}
	}
	const hash = "bc81f4dd69fdd961a3ec113664eef9a628b27071323d2e1ba368975d881a1072"
	if got := fmt.Sprintf("%x", all.Sum(nil)); reports != 138 || size != 1_704_428 || got != hash {
		t.Errorf("got %d reports with %d bytes and the hash %s", reports, size, got)
	}
}

// Analyses of the same and of different projects at the same time do not
// influence each other.
func TestConcurrentAnalyses(t *testing.T) {
	type job struct {
		root    string
		options Options
		want    string
	}
	var jobs []job
	entries, err := os.ReadDir(samplesDir)
	noError(t, err)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		root := filepath.Join(samplesDir, entry.Name())
		result, err := Analyze(root, Options{})
		noError(t, err)
		for _, target := range []*string{nil, new(result.Programs[0].ID)} {
			options := Options{ProjectName: new(entry.Name()), Target: target}
			result, err := Analyze(root, options)
			noError(t, err)
			jobs = append(jobs, job{root, options, write(t, result)})
		}
	}
	if len(jobs) != 22 {
		t.Fatalf("got %d jobs", len(jobs))
	}
	var group sync.WaitGroup
	for range 8 {
		for _, j := range jobs {
			group.Go(func() {
				var notices int
				j.options.OnNotice = func(Notice) { notices++ }
				result, err := Analyze(j.root, j.options)
				if err != nil {
					t.Error(err)
					return
				}
				var text bytes.Buffer
				if err := report.Write(&text, result); err != nil || text.String() != j.want {
					t.Errorf("%s: got another result, %v", j.root, err)
				}
				failed := 0
				for _, f := range result.Files {
					if f.Status == model.SourceStatusFailed {
						failed++
					}
				}
				if notices != failed {
					t.Errorf("%s: got %d notices for %d files", j.root, notices, failed)
				}
			})
		}
	}
	group.Wait()
}
