package resolver

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// readExpectedCalls returns the dependencies of the type CALLS and the numbers
// of programs and procedures, those outside of the project included.
func readExpectedCalls(t *testing.T, scenario string) (calls map[expectedDependency]bool, programs, procedures int) {
	t.Helper()
	var content struct {
		Expected struct {
			Programs, Procedures int
			Dependencies         []expectedDependency
		}
		Programs, Procedures []any
		Dependencies         []expectedDependency
	}
	name := "expectations.json"
	if scenario == "11-order-demo" {
		name = "analyze.json"
	}
	text, err := os.ReadFile(path.Join(expectedDir, scenario, name))
	if err == nil {
		err = json.Unmarshal(text, &content)
	}
	if err != nil {
		t.Fatal(err)
	}
	calls = map[expectedDependency]bool{}
	for _, d := range append(content.Expected.Dependencies, content.Dependencies...) {
		if d.Type == string(model.DependencyCalls) {
			calls[d] = true
		}
	}
	return calls, content.Expected.Programs + len(content.Programs), content.Expected.Procedures + len(content.Procedures)
}

func TestCallsOfSamples(t *testing.T) {
	// Possible calls and dependencies.
	numbers := map[string][2]int{
		"01-basic": {4, 0}, "02-procedures": {6, 6}, "03-program-calls": {6, 6}, "04-copybooks": {4, 4}, "05-embedded-sql": {1, 1}, "06-native-files": {1, 1},
		"07-dynamic-references": {4, 2}, "08-circular-dependencies": {5, 5}, "09-unsupported-syntax": {3, 3}, "10-ambiguous-references": {3, 5}, "11-order-demo": {2, 2},
	}
	total := map[string]int{}
	for scenario, want := range numbers {
		sources := readProject(t, path.Join(samplesDir, scenario))
		files := resolvedFiles(t, sources)
		entities, err := BuildEntities(files)
		if err != nil {
			t.Fatal(err)
		}
		calls := call(t, sources...)

		possible := 0
		for _, file := range files.Files {
			if file.Unit != nil {
				for _, r := range file.Unit.References {
					if r.Type == model.DependencyCalls {
						possible++
					}
				}
			}
		}
		if got := [2]int{possible, len(calls.Dependencies)}; got != want {
			t.Errorf("%s: got %v, want %v", scenario, got, want)
		}
		total["possible"] += possible

		wantCalls, programs, procedures := readExpectedCalls(t, scenario)
		got := map[expectedDependency]bool{}
		for _, d := range calls.Dependencies {
			got[expectedDependency{d.Source, d.Target, string(d.Type), string(d.Resolution), d.AllColumns, d.Evidence}] = true
			total[string(d.Resolution)]++
			kind, _, _ := strings.Cut(d.Target, ":")
			total["calls of "+kind]++
		}
		if !maps.Equal(got, wantCalls) {
			t.Errorf("%s: got calls\n%v\nwant\n%v", scenario, got, wantCalls)
		}
		if gotPrograms, gotProcedures := len(entities.Programs)+len(calls.Programs), len(entities.Procedures)+len(calls.Procedures); gotPrograms != programs || gotProcedures != procedures {
			t.Errorf("%s: got %d programs and %d procedures, want %d and %d", scenario, gotPrograms, gotProcedures, programs, procedures)
		}
		total["external programs"] += len(calls.Programs)
		total["external procedures"] += len(calls.Procedures)
		total["programs"] += programs
		total["procedures"] += procedures

		codes, wantCodes := map[model.DiagnosticCode]int{}, readExpected(t, scenario).codes
		for _, d := range calls.Diagnostics {
			codes[d.Code]++
			total[string(d.Code)]++
		}
		for _, code := range []model.DiagnosticCode{model.DiagnosticUnknownProgram, model.DiagnosticUnknownProcedure, model.DiagnosticDynamicCall, model.DiagnosticUnknownSymbol} {
			if codes[code] != wantCodes[code] {
				t.Errorf("%s: got %d of %s, want %d", scenario, codes[code], code, wantCodes[code])
			}
		}
		if len(calls.Exports) != 0 {
			t.Errorf("%s: got %v", scenario, calls.Exports)
		}
	}
	want := map[string]int{
		"possible": 39, "EXACT": 31, "AMBIGUOUS": 4, "calls of program": 18, "calls of procedure": 17, "external programs": 8, "external procedures": 1, "programs": 37, "procedures": 15,
		"UNKNOWN_PROGRAM": 8, "UNKNOWN_PROCEDURE": 1, "DYNAMIC_CALL": 3, "AMBIGUOUS_REFERENCE": 2,
	}
	if !maps.Equal(total, want) {
		t.Errorf("got %v, want %v", total, want)
	}
}

// The places of the diagnostics are not part of the expected results. They
// are taken from the sources by hand.
func TestPlacesOfCallProblems(t *testing.T) {
	for scenario, want := range map[string][]string{
		"02-procedures":           {"ORDERCALC.rpgle:40 UNKNOWN_PROCEDURE"},
		"03-program-calls":        {"ORDER.rpgle:34 UNKNOWN_PROGRAM", "PAYMENT.rpgle:30 UNKNOWN_PROGRAM"},
		"07-dynamic-references":   {"BATCHRUN.sqlrpgle:34 DYNAMIC_CALL", "BATCHRUN.sqlrpgle:37 DYNAMIC_CALL", "BATCHRUN.sqlrpgle:41 UNKNOWN_PROGRAM", "BATCHRUN.sqlrpgle:41 DYNAMIC_CALL"},
		"09-unsupported-syntax":   {"INVCHECK.sqlrpgle:42 UNKNOWN_PROGRAM"},
		"10-ambiguous-references": {"BILLING.sqlrpgle:35 AMBIGUOUS_REFERENCE", "BILLING.sqlrpgle:36 AMBIGUOUS_REFERENCE"},
	} {
		var got []string
		for _, d := range call(t, readProject(t, path.Join(samplesDir, scenario))...).Diagnostics {
			got = append(got, fmt.Sprintf("%s %s", describePlace(d.FileID, d.Location), d.Code))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", scenario, got, want)
		}
	}
}

// The complete example has its programs, dependencies and the diagnostic in
// the report. Only the numbers and the tables are still missing.
func TestCallsOfOrderDemo(t *testing.T) {
	var report struct {
		Programs     []model.Program
		Procedures   []model.Procedure
		Dependencies []model.Dependency
		Diagnostics  []model.Diagnostic
	}
	text, err := os.ReadFile(path.Join(expectedDir, "11-order-demo", "analyze.json"))
	if err == nil {
		err = json.Unmarshal(text, &report)
	}
	if err != nil {
		t.Fatal(err)
	}
	sources := readProject(t, path.Join(samplesDir, "11-order-demo"))
	entities, calls := build(t, sources...), call(t, sources...)
	programs := append(calls.Programs, entities.Programs...)
	if !reflect.DeepEqual(programs, report.Programs) || !reflect.DeepEqual(entities.Procedures, report.Procedures) {
		t.Errorf("got %s", toJSON(t, programs))
	}
	var want []model.Dependency
	for _, d := range report.Dependencies {
		if d.Type == model.DependencyCalls || d.Type == model.DependencyIncludes {
			d.ID = ""
			want = append(want, d)
		}
	}
	got := append(slices.Clone(calls.Dependencies), entities.Includes...)
	slices.SortFunc(got, func(a, b model.Dependency) int {
		return slices.IndexFunc(want, func(d model.Dependency) bool { return d == a }) - slices.IndexFunc(want, func(d model.Dependency) bool { return d == b })
	})
	if !slices.Equal(got, want) {
		t.Errorf("got %s, want %s", toJSON(t, got), toJSON(t, want))
	}
	report.Diagnostics[0].ID = ""
	if !reflect.DeepEqual(calls.Diagnostics, report.Diagnostics) {
		t.Errorf("got %s, want %s", toJSON(t, calls.Diagnostics), toJSON(t, report.Diagnostics))
	}
}
