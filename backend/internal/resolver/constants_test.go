package resolver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

const ambiguousConstant = "dcl-c\nhelper (1);\n"

// twoOthers makes a copybook the largest one, with constants that are damaged.
// One of their names must also be declared in another file, because names that
// are declared in the same places count as one.
const twoOthers = "dcl-pr more;\nend-pr;\ndcl-pr less;\nend-pr;\ndcl-c\nmore (1);\ndcl-c\nless (1);"

// ISSUE-121 and 122: the constant is only left out if a procedure or prototype
// has the name where it stands. Files that include it cannot remove it.
func TestDamagedConstants(t *testing.T) {
	const (
		prototype, procedure = "dcl-pr helper end-pr;\n", "dcl-proc helper;\nend-proc;\n"

		constant  = "constant"
		elsewhere = "constant, but not everywhere" // and reported
		damaged   = "reported"
		none      = "" // another declaration is used, or none
	)
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"alone", map[string]string{"A.rpgle": ambiguousConstant}, constant},
		{"other names", map[string]string{"A.rpgle": ambiguousConstant + "dcl-pr other end-pr;"}, constant},
		{"prototype", map[string]string{"A.rpgle": ambiguousConstant + prototype}, damaged},
		{"procedure before it", map[string]string{"A.rpgle": procedure + ambiguousConstant}, damaged},
		{"copybook", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + ambiguousConstant, "C.rpgleinc": prototype}, damaged},
		{"in a copybook", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + prototype, "C.rpgleinc": ambiguousConstant}, elsewhere},
		{"in a nested copybook", map[string]string{"A.rpgle": "/copy B.rpgleinc\n" + prototype, "B.rpgleinc": "/copy C.rpgleinc\n", "C.rpgleinc": ambiguousConstant}, elsewhere},
		{"in a copybook of a procedure", map[string]string{"A.rpgle": prototype + "dcl-proc p;\n/copy C.rpgleinc\nend-proc;", "C.rpgleinc": ambiguousConstant}, elsewhere},
		{"next to a copybook of a procedure", map[string]string{"A.rpgle": ambiguousConstant + "dcl-proc p;\n/copy C.rpgleinc\nend-proc;", "C.rpgleinc": prototype}, constant},
		{"both in copybooks of a procedure", map[string]string{"A.rpgle": "dcl-proc p;\n/copy B.rpgleinc\n/copy C.rpgleinc\nend-proc;", "B.rpgleinc": ambiguousConstant, "C.rpgleinc": prototype}, elsewhere},
		{"in copybooks of two procedures", map[string]string{"A.rpgle": "dcl-proc p;\n/copy B.rpgleinc\nend-proc;\ndcl-proc q;\n/copy C.rpgleinc\nend-proc;", "B.rpgleinc": ambiguousConstant, "C.rpgleinc": prototype}, constant},
		{"in a procedure of a copybook", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + prototype, "C.rpgleinc": "dcl-proc p;\n" + ambiguousConstant + "end-proc;"}, constant},
		{"other program", map[string]string{"A.rpgle": ambiguousConstant, "B.rpgle": prototype}, constant},
		{"only one program has it", map[string]string{"A.rpgle": "/copy C.rpgleinc\n", "B.rpgle": "/copy C.rpgleinc\n" + prototype, "C.rpgleinc": ambiguousConstant}, elsewhere},
		{"cycle", map[string]string{"A.rpgle": "/copy B.rpgleinc\n", "B.rpgleinc": "/copy C.rpgleinc\n" + ambiguousConstant, "C.rpgleinc": "/copy B.rpgleinc\n" + prototype}, damaged},
		{"cycle without one", map[string]string{"A.rpgle": "/copy B.rpgleinc\n", "B.rpgleinc": "/copy C.rpgleinc\n" + ambiguousConstant, "C.rpgleinc": "/copy B.rpgleinc\n", "D.rpgle": prototype}, constant},
		{"variable is nearer", map[string]string{"A.rpgle": "/copy C.rpgleinc\ndcl-s helper ind dim(3);\n" + ambiguousConstant, "C.rpgleinc": prototype}, none},
		{"variable of the program is nearer", map[string]string{"A.rpgle": "/copy C.rpgleinc\ndcl-s helper ind dim(3);\n", "C.rpgleinc": ambiguousConstant, "B.rpgle": prototype}, constant},
		{"subfield in the same scope", map[string]string{"A.rpgle": "/copy C.rpgleinc\n" + ambiguousConstant + "dcl-ds row;\n  helper ind;\nend-ds;", "C.rpgleinc": prototype}, constant},
		{"subfield is nearer", map[string]string{"A.rpgle": "/copy B.rpgleinc\n/copy C.rpgleinc\ndcl-ds row;\n  helper ind;\nend-ds;", "B.rpgleinc": ambiguousConstant, "C.rpgleinc": prototype}, constant},
		{"qualified subfield", map[string]string{"A.rpgle": "/copy B.rpgleinc\n/copy C.rpgleinc\ndcl-ds row qualified;\n  helper ind;\nend-ds;", "B.rpgleinc": ambiguousConstant, "C.rpgleinc": prototype}, elsewhere},
		{"qualified subfield in a copybook", map[string]string{"A.rpgle": "/copy B.rpgleinc\ndcl-ds row qualified;\n/copy S.rpgleinc\nend-ds;\n/copy C.rpgleinc", "B.rpgleinc": ambiguousConstant, "S.rpgleinc": "helper ind;", "C.rpgleinc": prototype}, elsewhere},
		{"cycle with a nearer variable", map[string]string{"A.rpgle": "/copy B.rpgleinc", "B.rpgleinc": ambiguousConstant + "/copy C.rpgleinc", "C.rpgleinc": "/copy D.rpgleinc\ndcl-s helper ind;", "D.rpgleinc": "/copy B.rpgleinc\n" + prototype}, elsewhere},
		{"cycle with a nearer prototype", map[string]string{"A.rpgle": "/copy B.rpgleinc", "B.rpgleinc": ambiguousConstant + "/copy C.rpgleinc", "C.rpgleinc": "/copy D.rpgleinc\n" + prototype, "D.rpgleinc": "/copy B.rpgleinc\ndcl-s helper ind;"}, elsewhere},
		{"cycle with a prototype beside it", map[string]string{"A.rpgle": "/copy B.rpgleinc", "B.rpgleinc": "/copy C.rpgleinc\n/copy X.rpgleinc", "C.rpgleinc": "/copy B.rpgleinc\n/copy Y.rpgleinc", "X.rpgleinc": ambiguousConstant, "Y.rpgleinc": prototype}, elsewhere},
		{"behind a variable in a cycle", map[string]string{"A.rpgle": "/copy B.rpgleinc\n" + ambiguousConstant, "B.rpgleinc": "dcl-s helper ind;\n/copy C.rpgleinc", "C.rpgleinc": "/copy B.rpgleinc\n" + prototype}, constant},
		{"behind the same variable and another copybook", map[string]string{"A.rpgle": "/copy D.rpgleinc\n/copy B.rpgleinc\n" + ambiguousConstant, "B.rpgleinc": "dcl-s helper ind;\n/copy C.rpgleinc", "C.rpgleinc": "/copy B.rpgleinc\n" + prototype, "D.rpgleinc": twoOthers, "E.rpgle": "dcl-pr less;\nend-pr;"}, constant},
		{"procedure of a cycle with a variable", map[string]string{"A.rpgle": "/copy B.rpgleinc", "B.rpgleinc": "dcl-s helper ind;\n/copy C.rpgleinc\ndcl-proc p;\n" + ambiguousConstant + "end-proc;", "C.rpgleinc": "/copy B.rpgleinc\n" + prototype}, constant},
		{"first of three copybooks", map[string]string{"A.rpgle": "/copy B.rpgleinc\n/copy C.rpgleinc\n/copy D.rpgleinc\n" + ambiguousConstant, "B.rpgleinc": "dcl-s helper ind;", "C.rpgleinc": prototype, "D.rpgleinc": twoOthers, "E.rpgle": "dcl-pr less;\nend-pr;"}, constant},
		{"after one in a duplicate", map[string]string{"A.rpgle": "dcl-proc p;\nend-proc;\ndcl-proc p;\n" + ambiguousConstant + "end-proc;\ndcl-proc q;\n" + prototype + ambiguousConstant + "end-proc;"}, damaged},
		{"in a duplicate", map[string]string{"A.rpgle": prototype + "dcl-proc p;\nend-proc;\ndcl-proc p;\n" + ambiguousConstant + "end-proc;"}, none},
	} {
		var sources []Source
		for name, text := range tt.files {
			sources = append(sources, source(name, text))
		}
		slices.SortFunc(sources, func(a, b Source) int { return strings.Compare(a.File.Path, b.File.Path) })
		sources = append(sources, failed("Z.rpgle"))
		p := project(t, sources...)
		got := ""
		if slices.ContainsFunc(p.Variables, func(v model.Variable) bool { return v.Kind == model.VariableKindConstant }) {
			got = constant
		}
		for _, d := range p.Diagnostics {
			if d.Code != model.DiagnosticSyntaxError || d.Location.EndLine != d.Location.StartLine+1 {
				continue
			}
			got += map[string]string{
				`"HELPER" is a procedure or prototype, so this statement is not taken as a constant.`:                                       damaged,
				`"HELPER" is a procedure or prototype in code that includes this file, so this statement is not taken as a constant there.`: ", but not everywhere",
			}[d.Message]
		}
		if got != tt.want {
			t.Errorf("%s: got %q with %v", tt.name, got, p.Diagnostics)
		}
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
