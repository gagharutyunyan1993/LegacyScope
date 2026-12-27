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

type expectedDatabase struct {
	tables, columns int
	entities        []map[string]any // with the fields that are given
	dependencies    map[expectedDependency]bool
}

// readExpectedDatabase returns what the report must contain about tables and columns.
func readExpectedDatabase(t *testing.T, scenario string) expectedDatabase {
	t.Helper()
	var content struct {
		Expected struct {
			Tables, Columns int
			Entities        []map[string]any
			Dependencies    []expectedDependency
		}
		Tables, Columns []map[string]any
		Dependencies    []expectedDependency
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
	isDatabase := func(id string) bool { return strings.HasPrefix(id, "table:") || strings.HasPrefix(id, "column:") }
	want := expectedDatabase{tables: content.Expected.Tables + len(content.Tables), columns: content.Expected.Columns + len(content.Columns), dependencies: map[expectedDependency]bool{}}
	for _, entity := range slices.Concat(content.Expected.Entities, content.Tables, content.Columns) {
		if isDatabase(entity["id"].(string)) {
			want.entities = append(want.entities, entity)
		}
	}
	for _, d := range append(content.Expected.Dependencies, content.Dependencies...) {
		if isDatabase(d.Target) {
			want.dependencies[d] = true
		}
	}
	return want
}

func TestDatabaseOfSamples(t *testing.T) {
	// References to tables and columns, tables, columns and dependencies.
	wantNumbers := map[string][4]int{"05-embedded-sql": {33, 6, 16, 33}, "06-native-files": {13, 10, 0, 11}, "07-dynamic-references": {2, 1, 0, 1}, "09-unsupported-syntax": {3, 1, 2, 3}, "10-ambiguous-references": {9, 4, 6, 11}, "11-order-demo": {3, 1, 2, 3}}
	total := map[string]int{}
	for scenario := range sampleCounts {
		want := readExpectedDatabase(t, scenario)
		sources := readProject(t, path.Join(samplesDir, scenario))
		result := database(t, sources...)

		numbers := [4]int{0, len(result.Tables), len(result.Columns), len(result.Dependencies)}
		for _, source := range sources {
			if source.Unit != nil {
				for _, r := range source.Unit.References {
					if r.TargetKind == model.TargetTable || r.TargetKind == model.TargetColumn {
						numbers[0]++
					}
				}
			}
		}
		if len(result.Tables) != want.tables || len(result.Columns) != want.columns || numbers != wantNumbers[scenario] {
			t.Errorf("%s: got %v, want %v, %d tables and %d columns", scenario, numbers, wantNumbers[scenario], want.tables, want.columns)
		}
		total["references"] += numbers[0]
		total["tables"] += numbers[1]
		total["columns"] += numbers[2]
		var entities []map[string]any
		if err := json.Unmarshal([]byte(toJSON(t, result.Tables)), &entities); err != nil {
			t.Fatal(err)
		}
		var columns []map[string]any
		if err := json.Unmarshal([]byte(toJSON(t, result.Columns)), &columns); err != nil {
			t.Fatal(err)
		}
		entities = append(entities, columns...)
		for _, entity := range want.entities {
			if !slices.ContainsFunc(entities, func(other map[string]any) bool { return maps.Equal(other, entity) }) {
				t.Errorf("%s: %v is missing in %v", scenario, entity, entities)
			}
		}

		got := map[expectedDependency]bool{}
		for _, d := range result.Dependencies {
			got[expectedDependency{d.Source, d.Target, string(d.Type), string(d.Resolution), d.AllColumns, d.Evidence}] = true
			total[string(d.Type)]++
			total[string(d.Resolution)]++
			kind, _, _ := strings.Cut(d.Target, ":")
			total["on "+kind]++
			if d.AllColumns {
				total["all columns"]++
			}
		}
		if !maps.Equal(got, want.dependencies) {
			t.Errorf("%s: got\n%s\nwant\n%v", scenario, describeDatabase(result), want.dependencies)
		}
		for _, d := range result.Diagnostics {
			total[string(d.Code)]++
		}
	}
	want := map[string]int{
		"references": 63, "tables": 23, "columns": 26, "READS": 21, "WRITES": 4, "UPDATES": 5, "DELETES": 4, "REFERENCES": 28, "EXACT": 58, "AMBIGUOUS": 4, "on table": 30, "on column": 32,
		"all columns": 16, "DYNAMIC_FILE": 3, "AMBIGUOUS_REFERENCE": 2,
	}
	if !maps.Equal(total, want) {
		t.Errorf("got %v, want %v", total, want)
	}
}

// The places of the diagnostics are not part of the expected results. They
// are taken from the sources by hand.
func TestPlacesOfDatabaseProblems(t *testing.T) {
	for scenario, want := range map[string][]string{
		"06-native-files":         {"REGIONLD.rpgle:7 DYNAMIC_FILE REGIONFILE", "REGIONLD.rpgle:11 DYNAMIC_FILE EXPORTFILE"},
		"07-dynamic-references":   {"FILELOAD.rpgle:6 DYNAMIC_FILE INBOUNDFILE"},
		"10-ambiguous-references": {"BILLING.sqlrpgle:28 AMBIGUOUS_REFERENCE STATUS", "PURGE.sqlrpgle:10 AMBIGUOUS_REFERENCE AUDIT_LOG"},
	} {
		var got []string
		for _, d := range database(t, readProject(t, path.Join(samplesDir, scenario))...).Diagnostics {
			got = append(got, fmt.Sprintf("%s %s %s", describePlace(d.FileID, d.Location), d.Code, strings.Split(d.Message, "\"")[1]))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", scenario, got, want)
		}
	}
}

// All three steps together find every dependency of the samples, and no other.
func TestAllDependenciesOfSamples(t *testing.T) {
	total := map[model.DependencyType]int{}
	for scenario := range sampleCounts {
		sources := readProject(t, path.Join(samplesDir, scenario))
		want := readExpectedDatabase(t, scenario).dependencies
		maps.Copy(want, readExpected(t, scenario).includes)
		calls, _, _ := readExpectedCalls(t, scenario)
		maps.Copy(want, calls)
		got := map[expectedDependency]bool{}
		for _, d := range slices.Concat(build(t, sources...).Includes, call(t, sources...).Dependencies, database(t, sources...).Dependencies) {
			got[expectedDependency{d.Source, d.Target, string(d.Type), string(d.Resolution), d.AllColumns, d.Evidence}] = true
			total[d.Type]++
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got\n%v\nwant\n%v", scenario, got, want)
		}
	}
	want := map[model.DependencyType]int{model.DependencyCalls: 35, model.DependencyIncludes: 13, model.DependencyReads: 21, model.DependencyWrites: 4, model.DependencyUpdates: 5, model.DependencyDeletes: 4, model.DependencyReferences: 28}
	if !maps.Equal(total, want) { // 110 in all
		t.Errorf("got %v, want %v", total, want)
	}
}

func TestDatabaseOfOrderDemo(t *testing.T) {
	var report struct {
		Tables  []model.DatabaseTable
		Columns []model.DatabaseColumn
	}
	text, err := os.ReadFile(path.Join(expectedDir, "11-order-demo", "analyze.json"))
	if err == nil {
		err = json.Unmarshal(text, &report)
	}
	if err != nil {
		t.Fatal(err)
	}
	result := database(t, readProject(t, path.Join(samplesDir, "11-order-demo"))...)
	if !reflect.DeepEqual(result.Tables, report.Tables) || !reflect.DeepEqual(result.Columns, report.Columns) || len(result.Diagnostics) > 0 {
		t.Errorf("got %s", toJSON(t, result))
	}
}
