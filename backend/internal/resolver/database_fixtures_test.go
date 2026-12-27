package resolver

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

type expectedDatabase struct {
	tables       int
	entities     []map[string]any // tables, with the fields that are given
	dependencies map[expectedDependency]bool
}

// readExpectedDatabase returns what the report must contain about tables.
func readExpectedDatabase(t *testing.T, scenario string) expectedDatabase {
	t.Helper()
	var content struct {
		Expected struct {
			Tables       int
			Entities     []map[string]any
			Dependencies []expectedDependency
		}
		Tables       []map[string]any
		Dependencies []expectedDependency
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
	want := expectedDatabase{tables: content.Expected.Tables + len(content.Tables), dependencies: map[expectedDependency]bool{}}
	for _, entity := range append(content.Expected.Entities, content.Tables...) {
		if strings.HasPrefix(entity["id"].(string), "table:") {
			want.entities = append(want.entities, entity)
		}
	}
	for _, d := range append(content.Expected.Dependencies, content.Dependencies...) {
		if strings.HasPrefix(d.Target, "table:") {
			want.dependencies[d] = true
		}
	}
	return want
}

func TestDatabaseOfSamples(t *testing.T) {
	total := map[string]int{}
	for scenario := range sampleCounts {
		want := readExpectedDatabase(t, scenario)
		sources := readProject(t, path.Join(samplesDir, scenario))
		result := database(t, sources...)

		if len(result.Tables) != want.tables {
			t.Errorf("%s: got %d tables, want %d", scenario, len(result.Tables), want.tables)
		}
		total["tables"] += len(result.Tables)
		var entities []map[string]any
		if err := json.Unmarshal([]byte(toJSON(t, result.Tables)), &entities); err != nil {
			t.Fatal(err)
		}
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
	want := map[string]int{"tables": 23, "READS": 9, "WRITES": 2, "UPDATES": 2, "DELETES": 4, "REFERENCES": 13, "EXACT": 28, "AMBIGUOUS": 2, "all columns": 16, "DYNAMIC_FILE": 3, "AMBIGUOUS_REFERENCE": 1}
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
		"10-ambiguous-references": {"PURGE.sqlrpgle:10 AMBIGUOUS_REFERENCE AUDIT_LOG"},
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
