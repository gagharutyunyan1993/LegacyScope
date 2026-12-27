package impact

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// randomProject turns the data of a fuzz test into the text of a project. The
// numbers of the dependencies are in no order and have different lengths.
func randomProject(data []byte, maxDependencies int) string {
	next := func(limit int) int {
		if len(data) == 0 {
			return 0
		}
		value := int(data[0]) % limit
		data = data[1:]
		return value
	}
	sources := []string{"program:A", "procedure:A.P", "procedure:A.Q", "program:B", "procedure:B.P", "file:c", "procedure:@c:P", "program:D", "file:e", "procedure:B.Q"}
	sources = sources[:2+next(len(sources)-1)]
	data0 := []string{"table:T", "table:T *", "column:T.C", "column:T.D", "table:S.T", "table:S.T *", "column:S.T.C"}
	targets := append(append(slices.Clone(sources), "procedure:y"), data0...)
	var lines []string
	numbers := map[int]bool{}
	for range 1 + next(maxDependencies) {
		number := 1 + next(256)
		for numbers[number] {
			number++
		}
		numbers[number] = true
		text := fmt.Sprint(number)
		if number%16 == 0 {
			text += "00000000000000000000" // larger than uint64
		}
		lines = append(lines, fmt.Sprintf("%s %s -> %s", text, sources[next(len(sources))], targets[next(len(targets))]))
	}
	return strings.Join(lines, "\n")
}

func addSeeds(f *testing.F) {
	f.Add([]byte{})
	random := rand.New(rand.NewPCG(1, 2))
	for range 80 {
		data := make([]byte, 10+random.IntN(150))
		for i := range data {
			data[i] = byte(random.Uint32())
		}
		f.Add(data)
	}
}

// FuzzImpact compares the results for small projects with an implementation
// that tries all simple paths.
func FuzzImpact(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		checkAll(t, input(randomProject(data, 14)), (*rules).tryAll)
	})
}

// FuzzImpactPaths does the same for larger projects with another
// implementation, because the number of simple paths grows exponentially.
func FuzzImpactPaths(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		checkAll(t, input(randomProject(data, 90)), (*rules).improve)
	})
}

// FuzzImpactDeterminism checks that neither the order of the input nor that of
// the diagnostics has an influence, and that any text is safe as a target.
func FuzzImpactDeterminism(f *testing.F) {
	for _, target := range []string{"", "program:A", "column:T.NEW", "column:S.T.%2E", "variable:A.V", "file:A.rpgle"} {
		f.Add([]byte("\x09\x30abcdefghijklmnopqrstuvwxyz0123456789"), target)
	}
	f.Fuzz(func(t *testing.T, data []byte, other string) {
		in := input(randomProject(data, 60) + "\nvariable:A.V")
		g := build(t, in)
		random := rand.New(rand.NewPCG(uint64(len(data)), 7))
		var diagnostics []model.Diagnostic
		for i, code := range []model.DiagnosticCode{model.DiagnosticAmbiguousReference, model.DiagnosticCircularInclude, model.DiagnosticDynamicCall} {
			if i < len(data)%4 {
				d, _ := model.NewDiagnostic(code, "file:A.rpgle", nil, "Test.")
				diagnostics = append(diagnostics, d)
			}
		}
		graphs := []*graph.Graph{build(t, shuffled(in, random)), build(t, shuffled(in, random)), g}
		existing, missing := targetsOf(in)
		for _, target := range append(append(existing, missing...), other) {
			want, wantErr := Analyze(g, diagnostics, target)
			if (wantErr == nil) != (want != nil) {
				t.Fatalf("%q: got %+v and error %v", target, want, wantErr)
			}
			for _, g := range graphs {
				random.Shuffle(len(diagnostics), reflect.Swapper(diagnostics))
				if got, err := Analyze(g, diagnostics, target); !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(wantErr) {
					t.Fatalf("%q: another order gives another result: %+v and error %v instead of %+v and %v", target, got, err, want, wantErr)
				}
			}
			if wantErr == nil {
				checkResult(t, g, in, want)
			}
		}
	})
}
