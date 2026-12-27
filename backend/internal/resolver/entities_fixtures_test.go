package resolver

import (
	"encoding/json"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// counts are the entities that the files of a sample define. The numbers were
// counted in the sources, not taken from the result.
type counts struct{ programs, procedures, variables int }

var sampleCounts = map[string]counts{
	"01-basic":                 {1, 0, 19},
	"02-procedures":            {2, 4, 10},
	"03-program-calls":         {3, 1, 9},
	"04-copybooks":             {3, 0, 11},
	"05-embedded-sql":          {2, 1, 9},
	"06-native-files":          {3, 1, 4},
	"07-dynamic-references":    {3, 0, 6},
	"08-circular-dependencies": {3, 1, 11},
	"09-unsupported-syntax":    {2, 2, 2},
	"10-ambiguous-references":  {6, 3, 11},
	"11-order-demo":            {1, 1, 3},
}

// readExpectedEntities returns the expected entities that the project itself
// defines, by identifier. Tables, columns and files are left out. The fields
// can be incomplete.
func readExpectedEntities(t *testing.T, scenario string) map[string]map[string]any {
	t.Helper()
	type entity = map[string]any
	var content struct {
		Expected struct {
			Programs, Procedures, Variables any // only their number
			Entities                        []entity
		}
		Programs, Procedures, Variables []entity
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
	want := map[string]map[string]any{}
	for _, e := range slices.Concat(content.Expected.Entities, content.Programs, content.Procedures, content.Variables) {
		id := e["id"].(string)
		kind, _, _ := strings.Cut(id, ":")
		if slices.Contains([]string{"program", "procedure", "variable"}, kind) && e["external"] != true {
			want[id] = e
		}
	}
	return want
}

func TestEntitiesOfSamples(t *testing.T) {
	kinds := map[model.VariableKind]int{}
	var exported []string
	expected := 0
	for scenario, want := range sampleCounts {
		entities := build(t, readProject(t, path.Join(samplesDir, scenario))...)
		if got := (counts{len(entities.Programs), len(entities.Procedures), len(entities.Variables)}); got != want {
			t.Errorf("%s: got %+v, want %+v\n%s", scenario, got, want, describeEntities(entities))
		}
		for _, v := range entities.Variables {
			kinds[v.Kind]++
		}
		for _, p := range entities.Procedures {
			if p.ExternalName != nil {
				exported = append(exported, p.Name+" "+*p.ExternalName)
			}
		}

		got := map[string]map[string]any{}
		for _, list := range []any{entities.Programs, entities.Procedures, entities.Variables} {
			var values []map[string]any
			if err := json.Unmarshal([]byte(toJSON(t, list)), &values); err != nil {
				t.Fatal(err)
			}
			for _, value := range values {
				got[value["id"].(string)] = value
			}
		}
		expectedEntities := readExpectedEntities(t, scenario)
		for id, fields := range expectedEntities {
			expected++
			for name, value := range fields {
				if actual, ok := got[id][name]; !ok || !reflect.DeepEqual(actual, value) {
					t.Errorf("%s: %s of %s is %v, want %v", scenario, name, id, actual, value)
				}
			}
		}
		if scenario == "11-order-demo" && len(expectedEntities) != len(got) {
			t.Errorf("%s: got %v, want %v", scenario, got, expectedEntities)
		}
	}
	if want := map[model.VariableKind]int{model.VariableKindVariable: 32, model.VariableKindConstant: 11, model.VariableKindDataStructure: 6, model.VariableKindSubfield: 11, model.VariableKindParameter: 35}; !reflect.DeepEqual(kinds, want) {
		t.Errorf("got %v, want %v", kinds, want)
	}
	slices.Sort(exported)
	if want := []string{"CALCTAX CALCTAX", "FORMATDATE FORMATDATE", "FORMATDATE FORMATDATE", "ROUNDAMOUNT roundAmount"}; !slices.Equal(exported, want) {
		t.Errorf("got %q, want %q", exported, want)
	}
	if expected < 30 {
		t.Errorf("only %d entities were compared", expected)
	}
	t.Logf("%d entities compared with the expected results", expected)
}
