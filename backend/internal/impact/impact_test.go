package impact

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

func analyze(t testing.TB, g *graph.Graph, target string) *model.ImpactResult {
	t.Helper()
	result, err := Analyze(g, nil, target)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// describe returns one line for each item, such as "program:A 2 [1 3]".
func describe(result *model.ImpactResult) string {
	var lines []string
	for _, item := range result.Items {
		lines = append(lines, fmt.Sprintf("%s %d %s", item.EntityID, item.Distance, strings.ReplaceAll(fmt.Sprint(item.Path), "dep:", "")))
	}
	return strings.Join(lines, "\n")
}

func TestPaths(t *testing.T) {
	for _, tt := range []struct{ name, project, target, want string }{
		{"isolated program", "program:A", "program:A", ""},
		{"only its own dependencies", "1 program:A -> program:B", "program:A", ""},
		{"direct and indirect", "1 program:A -> program:B\n2 program:C -> program:A", "program:B", "program:A 1 [1]\nprogram:C 2 [1 2]"},
		{"call of itself", "1 program:A -> program:A\n2 program:B -> program:A\n3 program:B -> program:B", "program:A", "program:B 1 [2]"},
		{"parallel dependencies", "10 program:A -> program:B\n9 program:A -> program:B", "program:B", "program:A 1 [9]"},
		{"cycle", "1 program:A -> program:B\n2 program:B -> program:C\n3 program:C -> program:A", "program:A", "program:C 1 [3]\nprogram:B 2 [3 2]"},
		{"short path with a large number", "100 program:A -> program:T\n1 program:B -> program:T\n2 program:A -> program:B", "program:T", "program:A 1 [100]\nprogram:B 1 [1]"},
		{"first number decides", "2 program:A -> program:T\n3 program:B -> program:T\n50 program:C -> program:A\n1 program:C -> program:B", "program:T", "program:A 1 [2]\nprogram:B 1 [3]\nprogram:C 2 [2 50]"},
		{"last number decides", "2 program:A -> program:T\n10 program:C -> program:A\n9 program:C -> program:A", "program:T", "program:A 1 [2]\nprogram:C 2 [2 9]"},
		{"middle number decides", "5 program:A -> program:T\n8 program:B -> program:A\n7 program:C -> program:A\n1 program:D -> program:B\n99 program:D -> program:C", "program:T",
			"program:A 1 [5]\nprogram:B 2 [5 8]\nprogram:C 2 [5 7]\nprogram:D 3 [5 7 99]"},
		{"numbers of any size", "18446744073709551616 program:A -> program:T\n18446744073709551617 program:A -> program:T\n99999999999999999999999 program:B -> program:T\n100000000000000000000000 program:B -> program:T", "program:T",
			"program:A 1 [18446744073709551616]\nprogram:B 1 [99999999999999999999999]"},
		{"include", "1 program:A -> file:c\n2 file:c -> file:d", "file:d", "file:c 1 [2]\nprogram:A 2 [2 1]"},

		{"program with its procedures", "2 program:B -> program:A\n1 program:B -> procedure:A.P\n3 procedure:A.P -> procedure:A.Q", "program:A", "program:B 1 [1]"},
		{"table with its columns", "5 program:A -> table:T\n4 program:A -> column:T.C\n3 program:B -> table:T", "table:T", "program:A 1 [4]\nprogram:B 1 [3]"},
		{"column", "1 program:A -> column:T.C\n2 program:B -> column:T.D\n3 program:C -> table:T", "column:T.C", "program:A 1 [1]"},
		{"column and all columns", "1 program:A -> table:T *\n2 program:A -> column:T.C\n3 program:B -> column:T.C\n4 program:B -> table:T *\n5 program:C -> table:T *\n6 program:D -> table:T", "column:T.C", "program:A 1 [1]\nprogram:B 1 [3]\nprogram:C 1 [5]"},
		{"missing column", "2 program:A -> table:T *\n1 program:A -> table:T\n3 program:B -> column:T.C\n4 program:C -> program:A", "column:T.NEW", "program:A 1 [2]\nprogram:C 2 [2 4]"},
		{"missing column of an escaped table", "1 program:A -> table:S%2ET *\n2 program:B -> table:S.T *", "column:S%2ET.X%2EY", "program:A 1 [1]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := analyze(t, build(t, input(tt.project)), tt.target)
			if got := describe(result); got != tt.want || result.Target != tt.target {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestErrorsOfAnalyze(t *testing.T) {
	g := build(t, input("variable:A.V\n1 program:A -> table:T\n2 program:A -> table:ALL *"))
	for _, target := range []string{"", "program:B", "variable:A.V", "file:A.rpgle", "column:T.C", "column:ALL.\xff"} {
		if result, err := Analyze(g, nil, target); err == nil || result != nil {
			t.Errorf("%q: got %+v and error %v", target, result, err)
		}
	}
}

// The rule looks at the whole project, whatever the search finds.
func TestComplete(t *testing.T) {
	g := build(t, input("1 program:A -> program:B\nprogram:Z"))
	for codes, want := range map[string]bool{
		"": true, "AMBIGUOUS_REFERENCE": true, "CIRCULAR_INCLUDE": true, "CONDITIONAL_COMPILATION": true, "AMBIGUOUS_REFERENCE CIRCULAR_INCLUDE CONDITIONAL_COMPILATION": true,
		"DYNAMIC_CALL": false, "UNKNOWN_PROGRAM": false, "UNSUPPORTED_SQL": false, "INVALID_ENCODING": false, "AMBIGUOUS_REFERENCE DYNAMIC_CALL": false, "DYNAMIC_CALL AMBIGUOUS_REFERENCE": false,
	} {
		var diagnostics []model.Diagnostic
		for _, code := range strings.Fields(codes) {
			d, err := model.NewDiagnostic(model.DiagnosticCode(code), "file:Z.rpgle", nil, "Test.")
			if err != nil {
				t.Fatal(err)
			}
			diagnostics = append(diagnostics, d)
		}
		for _, target := range []string{"program:B", "program:Z"} {
			if result, err := Analyze(g, diagnostics, target); err != nil || result.Complete != want {
				t.Errorf("%q: got %+v and error %v, want %t", codes, result, err, want)
			}
		}
	}
}

func TestEmptyResult(t *testing.T) {
	text, err := json.Marshal(analyze(t, build(t, input("program:A")), "program:A"))
	if want := `{"target":"program:A","complete":true,"items":[]}`; err != nil || string(text) != want {
		t.Errorf("got %s and error %v, want %s", text, err, want)
	}
}

func TestLongCycle(t *testing.T) {
	var lines strings.Builder
	for i := range 100 {
		fmt.Fprintf(&lines, "%d program:%d -> program:%d\n", i+1, i, (i+1)%100)
	}
	result := analyze(t, build(t, input(lines.String())), "program:0")
	if len(result.Items) != 99 {
		t.Fatalf("got %d items", len(result.Items))
	}
	for i, item := range result.Items { // program:99 calls program:0, and so on
		if item.EntityID != fmt.Sprintf("program:%d", 99-i) || item.Distance != i+1 || len(item.Path) != i+1 || item.Path[i] != fmt.Sprintf("dep:%d", 100-i) {
			t.Fatalf("got %+v at position %d", item, i)
		}
	}
}

// Results are sorted by distance and then by the code points of the identifier.
func TestOrderOfItems(t *testing.T) {
	result := analyze(t, build(t, input("1 program:b -> program:T\n2 program:B -> program:T\n3 program:Ж -> program:T\n4 program:A10 -> program:T\n5 program:A9 -> program:T\n6 program:𐐀 -> program:T\n7 program:ﬀ -> program:T\n8 program:0 -> program:b")), "program:T")
	var got []string
	for _, item := range result.Items {
		got = append(got, strings.TrimPrefix(item.EntityID, "program:"))
	}
	if want := "A10 A9 B b Ж ﬀ 𐐀 0"; strings.Join(got, " ") != want {
		t.Errorf("got %v, want %s", got, want)
	}
}

func shuffled(in graph.Input, random *rand.Rand) graph.Input {
	in.Files, in.Programs, in.Procedures = slices.Clone(in.Files), slices.Clone(in.Programs), slices.Clone(in.Procedures)
	in.Tables, in.Columns, in.Dependencies = slices.Clone(in.Tables), slices.Clone(in.Columns), slices.Clone(in.Dependencies)
	for _, list := range []any{in.Files, in.Programs, in.Procedures, in.Tables, in.Columns, in.Dependencies} {
		random.Shuffle(reflect.ValueOf(list).Len(), reflect.Swapper(list))
	}
	return in
}

// The result belongs to the caller: changing it has no effect on the graph or
// on other items.
func TestResultIsIndependent(t *testing.T) {
	g := build(t, input("1 procedure:A.P -> program:T\n2 program:B -> program:A"))
	want := describe(analyze(t, g, "program:T"))
	result := analyze(t, g, "program:T")
	for i := range result.Items {
		before := describe(&model.ImpactResult{Items: result.Items[i+1:]})
		_ = append(result.Items[i].Path, "dep:9")
		clear(result.Items[i].Path)
		if after := describe(&model.ImpactResult{Items: result.Items[i+1:]}); after != before {
			t.Errorf("got\n%s\nwant\n%s", after, before)
		}
	}
	if got := describe(analyze(t, g, "program:T")); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
