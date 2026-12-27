package resolver

import (
	"reflect"
	"slices"
	"testing"

	"legacyscope/internal/model"
)

func addProjects(f *testing.F) {
	f.Add("/copy b.rpgleinc\ndcl-c n '';\ndcl-pr p extpgm(n) end-pr;\np(); q(); q();\nexec sql delete from T;", "dcl-pr q extproc('x') end-pr;\ndcl-ds r extname('L/T') end-ds;\ndcl-s = ;", "dcl-proc p export; dcl-pi *n extproc(n) end-pi; end-proc;\ndcl-c n 'x';")
	f.Add("exec sql include b; exec sql include b;\nexec sql select A, B into :a, :b from T, S.T;", "/copy a.rpgle\ndcl-f F extfile(x);\ndcl-s x ind;", "dcl-pr a extpgm end-pr;\na();\ndcl-pr c extpgm('QCMDEXC') end-pr;\nc();")
	f.Add("dcl-proc p; end-proc;\ndcl-proc p; exec sql delete from T where A = 1; end-proc;\ndcl-proc;\n/copy b.rpgleinc\nend-proc;", "**CTDATA\nx", "exec sql update \"a.b\" set \"c:d\" = 1;\n/copy none\n/if defined(X)\ndcl-pr y extpgm('LIB/') end-pr;\ny();")
}

// FuzzResolve checks that the result for any source text has no
// contradictions and contains what all steps found.
func FuzzResolve(f *testing.F) {
	addProjects(f)
	f.Fuzz(func(t *testing.T, first, second, third string) {
		if len(first)+len(second)+len(third) > 2000 {
			return
		}
		project(t, source("a.rpgle", first), source("b.rpgleinc", second), source("c.sqlrpgle", third), skipped("p.cbl"))
	})
}

// FuzzResolveDeterminism checks that all orders of the files lead to the same
// result, also with programs of the same name, files that count only if they
// are included, and files that were not parsed.
func FuzzResolveDeterminism(f *testing.F) {
	addProjects(f)
	f.Fuzz(func(t *testing.T, first, second, third string) {
		if len(first)+len(second)+len(third) > 2000 {
			return
		}
		onlyCopybook := source("lib/b.rpgle", third)
		onlyCopybook.Unit.CopybookOnly = true
		sources := []Source{source("a.rpgle", first), source("x/a.rpgle", second), source("b.rpgleinc", third), onlyCopybook, failed("c/b.rpgleinc").alsoFound(model.DiagnosticUnreadableFile)}
		want, err := Resolve(sources, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		checkProject(t, want)
		forEachOrder(sources, 0, func(order []Source) {
			if got, err := Resolve(order, DefaultConfig()); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("another order gives another result: %v\n%s\n%s", err, toJSON(t, got), toJSON(t, want))
			}
		})
	})
}

// alsoFound adds a diagnostic to a file that was not parsed.
func (s Source) alsoFound(code model.DiagnosticCode) Source {
	d, _ := model.NewDiagnostic(code, s.File.ID, nil, "Test.")
	s.Diagnostics = append(slices.Clone(s.Diagnostics), d)
	return s
}

// forEachOrder calls check with every order of the sources from the given
// index on.
func forEachOrder(sources []Source, from int, check func([]Source)) {
	if from == len(sources) {
		check(sources)
		return
	}
	for i := from; i < len(sources); i++ {
		sources[from], sources[i] = sources[i], sources[from]
		forEachOrder(sources, from+1, check)
		sources[from], sources[i] = sources[i], sources[from]
	}
}
