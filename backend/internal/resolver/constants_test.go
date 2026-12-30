package resolver

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

const ambiguousConstant = "dcl-c\nhelper (1);\n"

// ISSUE-121: the constant is only left out where it would hide a procedure or
// prototype.
func TestDamagedConstants(t *testing.T) {
	const prototype, procedure = "dcl-pr helper end-pr;\n", "dcl-proc helper;\nend-proc;\n"
	for _, tt := range []struct {
		name      string
		files     map[string]string
		isDamaged bool
	}{
		{"alone", map[string]string{"A.rpgle": ambiguousConstant}, false},
		{"other names", map[string]string{"A.rpgle": ambiguousConstant + "dcl-pr other end-pr;"}, false},
		{"prototype", map[string]string{"A.rpgle": ambiguousConstant + prototype}, true},
		{"procedure before it", map[string]string{"A.rpgle": procedure + ambiguousConstant}, true},
		{"copybook", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + ambiguousConstant, "C.rpgleinc": prototype}, true},
		{"in a copybook", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + prototype, "C.rpgleinc": ambiguousConstant}, true},
		{"in a nested copybook", map[string]string{"A.rpgle": "/copy B.rpgleinc\n" + prototype, "B.rpgleinc": "/copy C.rpgleinc\n", "C.rpgleinc": ambiguousConstant}, true},
		{"in a copybook of a procedure", map[string]string{"A.rpgle": prototype + "dcl-proc p;\n/copy C.rpgleinc\nend-proc;", "C.rpgleinc": ambiguousConstant}, true},
		{"next to a copybook of a procedure", map[string]string{"A.rpgle": ambiguousConstant + "dcl-proc p;\n/copy C.rpgleinc\nend-proc;", "C.rpgleinc": prototype}, false},
		{"both in copybooks of a procedure", map[string]string{"A.rpgle": "dcl-proc p;\n/copy B.rpgleinc\n/copy C.rpgleinc\nend-proc;", "B.rpgleinc": ambiguousConstant, "C.rpgleinc": prototype}, true},
		{"in copybooks of two procedures", map[string]string{"A.rpgle": "dcl-proc p;\n/copy B.rpgleinc\nend-proc;\ndcl-proc q;\n/copy C.rpgleinc\nend-proc;", "B.rpgleinc": ambiguousConstant, "C.rpgleinc": prototype}, false},
		{"in a procedure of a copybook", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + prototype, "C.rpgleinc": "dcl-proc p;\n" + ambiguousConstant + "end-proc;"}, false},
		{"other program", map[string]string{"A.rpgle": ambiguousConstant, "B.rpgle": prototype}, false},
		{"only one program has it", map[string]string{"A.rpgle": "/copy C.rpgleinc\n", "B.rpgle": "/copy C.rpgleinc\n" + prototype, "C.rpgleinc": ambiguousConstant}, true},
		{"cycle", map[string]string{"A.rpgle": "/copy B.rpgleinc\n", "B.rpgleinc": "/copy C.rpgleinc\n" + ambiguousConstant, "C.rpgleinc": "/copy B.rpgleinc\n" + prototype}, true},
		{"cycle without one", map[string]string{"A.rpgle": "/copy B.rpgleinc\n", "B.rpgleinc": "/copy C.rpgleinc\n" + ambiguousConstant, "C.rpgleinc": "/copy B.rpgleinc\n", "D.rpgle": prototype}, false},
		{"variable is nearer", map[string]string{"A.rpgle": "/copy C.rpgleinc\ndcl-s helper ind dim(3);\n" + ambiguousConstant, "C.rpgleinc": prototype}, false},
		{"variable of the program is nearer", map[string]string{"A.rpgle": "/copy C.rpgleinc\ndcl-s helper ind dim(3);\n", "C.rpgleinc": ambiguousConstant, "B.rpgle": prototype}, false},
		{"in a duplicate", map[string]string{"A.rpgle": prototype + "dcl-proc p;\nend-proc;\ndcl-proc p;\n" + ambiguousConstant + "end-proc;"}, false},
	} {
		var sources []Source
		for name, text := range tt.files {
			sources = append(sources, source(name, text))
		}
		slices.SortFunc(sources, func(a, b Source) int { return strings.Compare(a.File.Path, b.File.Path) })
		sources = append(sources, failed("Z.rpgle"))
		p := project(t, sources...)
		isDamaged := slices.ContainsFunc(p.Diagnostics, func(d model.Diagnostic) bool {
			return d.Code == model.DiagnosticSyntaxError && strings.HasPrefix(d.Message, `"HELPER" is a procedure or prototype`) && d.Location.EndLine == d.Location.StartLine+1
		})
		if isDamaged != tt.isDamaged {
			t.Errorf("%s: got %t with %v", tt.name, isDamaged, p.Diagnostics)
		}
		isConstant := slices.ContainsFunc(p.Variables, func(v model.Variable) bool { return v.Kind == model.VariableKindConstant })
		if want := !tt.isDamaged && tt.name != "variable is nearer" && tt.name != "in a duplicate"; isConstant != want {
			t.Errorf("%s: the project contains the constant: %t", tt.name, isConstant)
		}
	}
}

// Random projects are compared with a simple search through all paths.
func TestDamagedConstantsOfRandomProjects(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	damagedCount := 0
	for range 3000 {
		const count = 5
		var includes [count][]int
		var texts [count]string
		has := [count]string{}
		var sources []Source
		for i := range count {
			has[i] = []string{"", "", "constant", "prototype", "array"}[random.IntN(5)]
			for range random.IntN(3) {
				next := random.IntN(count)
				includes[i] = append(includes[i], next)
				texts[i] += fmt.Sprintf("/copy F%d.rpgleinc\n", next)
			}
			texts[i] += map[string]string{"constant": ambiguousConstant, "prototype": "dcl-pr helper end-pr;\n", "array": "dcl-s helper ind dim(3);\n"}[has[i]]
			sources = append(sources, source(fmt.Sprintf("F%d.rpgleinc", i), texts[i]))
		}
		// nearest is the first file with a declaration that is no constant,
		// and reached are all files.
		search := func(from int) (nearest string, reached map[int]bool) {
			reached = map[int]bool{}
			var visit func(i int)
			visit = func(i int) {
				if reached[i] {
					return
				}
				reached[i] = true
				if nearest == "" && has[i] != "constant" {
					nearest = has[i]
				}
				for _, next := range includes[i] {
					visit(next)
				}
			}
			visit(from)
			return nearest, reached
		}
		want := map[declarationAt]bool{}
		for i := range count {
			nearest, reached := search(i)
			for j := range count {
				if nearest == "prototype" && reached[j] && has[j] == "constant" {
					want[declarationAt{j, 0}] = true
				}
			}
		}
		got := damagedConstants(resolvedFiles(t, sources))
		if len(got) != len(want) || fmt.Sprint(got) != fmt.Sprint(want) && len(want) > 0 {
			t.Fatalf("%q: got %v, want %v", texts, got, want)
		}
		damagedCount += len(want)
	}
	if damagedCount < 500 {
		t.Errorf("only %d constants were damaged", damagedCount)
	}
}

// A call that finds only such a constant is not lost without a word.
func TestCallOfConstant(t *testing.T) {
	p := project(t, source("A.rpgle", ambiguousConstant+"dcl-c other (1);\nhelper(3:4);\nother(1);\nx = helper;"))
	if len(p.Dependencies) != 0 || len(p.Diagnostics) != 1 || p.Diagnostics[0].Code != model.DiagnosticUnknownSymbol || p.Diagnostics[0].Location.StartLine != 5 {
		t.Errorf("got %v and %v", p.Dependencies, p.Diagnostics)
	}
}

func (f declaring) ambiguousConstant(name string) {
	f.add(0, model.Declaration{Kind: model.DeclarationVariable, Name: name, VariableKind: new(model.VariableKindConstant), MayBeCall: true})
}

// ambiguousConstants has constants that hide a prototype of a copybook, and as
// many that hide nothing.
func ambiguousConstants(count int) []Source {
	order, copybook, other := newFile("ORDER.rpgle"), newFile("C.rpgleinc"), newFile("OTHER.rpgle")
	order.include("C.rpgleinc")
	for i := range count {
		order.ambiguousConstant(fmt.Sprintf("PROC%d", i))
		copybook.prototype(fmt.Sprintf("PROC%d", i))
		order.ambiguousConstant(fmt.Sprintf("OTHER%d", i))
		other.prototype(fmt.Sprintf("OTHER%d", i))
	}
	return []Source{copybook.Source, order.Source, other.Source}
}

// ambiguousCopybooks has programs that include one copybook with such constants
// and another one of their own.
func ambiguousCopybooks(count int) []Source {
	shared, other := newFile("SHARED.rpgleinc"), newFile("OTHER.rpgle")
	for i := range 10 {
		shared.ambiguousConstant(fmt.Sprintf("OTHER%d", i))
		other.prototype(fmt.Sprintf("OTHER%d", i))
	}
	sources := []Source{shared.Source, other.Source}
	for i := range count {
		program, copybook := newFile(fmt.Sprintf("PGM%d.rpgle", i)), newFile(fmt.Sprintf("C%d.rpgleinc", i))
		program.include("SHARED.rpgleinc")
		program.include(copybook.Unit.Path)
		program.prototype(fmt.Sprintf("PROC%d", i))
		copybook.ambiguousConstant(fmt.Sprintf("PROC%d", i))
		sources = append(sources, program.Source, copybook.Source)
	}
	return sources
}

func TestMemoryOfAmbiguousConstants(t *testing.T) {
	const factor = 8
	for name, build := range map[string]func(int) []Source{"constants": ambiguousConstants, "copybooks": ambiguousCopybooks} {
		small, large := build(500), build(500*factor)
		measure.MemoryGrowth(t, name, factor, func() { project(t, small...) }, func() { project(t, large...) })
	}
}
