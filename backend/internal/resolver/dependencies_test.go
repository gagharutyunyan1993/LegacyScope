package resolver

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

func TestOwnersOfIncludes(t *testing.T) {
	e := build(t,
		source("ORDER.rpgle", `/copy copy/a.rpgleinc
dcl-ds row qualified;
/copy copy/a.rpgleinc
end-ds;
dcl-proc calc;
  dcl-ds row qualified;
/copy copy/a.rpgleinc
  end-ds;
end-proc;
dcl-proc calc;
/copy copy/a.rpgleinc
end-proc;
dcl-proc 5;
/copy copy/a.rpgleinc
end-proc;
dcl-proc other;
/copy qcpy,b
/copy none.rpgle
end-proc;`),
		source("liba/PAY.rpgle", "dcl-proc p;\n/copy copy/a.rpgleinc\nend-proc;"), source("libb/PAY.rpgle", "/copy copy/a.rpgleinc"),
		source("copy/a.rpgleinc", "/copy qcpy,b\ndcl-proc help;\n/copy copy/a.rpgleinc\nend-proc;"), source("x/qcpy/b.rpgle", ""), failed("y/qcpy/b.rpgleinc"),
		limited("old.rpgle", "copy/a.rpgleinc"))
	var got []string
	for _, d := range e.Includes {
		if d.ID != "" || d.Type != model.DependencyIncludes || d.AllColumns {
			t.Errorf("got %+v", d)
		}
		got = append(got, fmt.Sprintf("%s:%d %s -> %s %s", d.Evidence.File, d.Evidence.StartLine, d.Source, d.Target, d.Resolution))
	}
	// The second procedure CALC is not used, and the one in line 14 has no name.
	// What they include still belongs to the program.
	want := `ORDER.rpgle:2 program:ORDER -> file:copy/a.rpgleinc EXACT
ORDER.rpgle:4 program:ORDER -> file:copy/a.rpgleinc EXACT
ORDER.rpgle:8 procedure:ORDER.CALC -> file:copy/a.rpgleinc EXACT
ORDER.rpgle:12 program:ORDER -> file:copy/a.rpgleinc EXACT
ORDER.rpgle:15 program:ORDER -> file:copy/a.rpgleinc EXACT
ORDER.rpgle:18 procedure:ORDER.OTHER -> file:x/qcpy/b.rpgle AMBIGUOUS
ORDER.rpgle:18 procedure:ORDER.OTHER -> file:y/qcpy/b.rpgleinc AMBIGUOUS
copy/a.rpgleinc:2 file:copy/a.rpgleinc -> file:x/qcpy/b.rpgle AMBIGUOUS
copy/a.rpgleinc:2 file:copy/a.rpgleinc -> file:y/qcpy/b.rpgleinc AMBIGUOUS
copy/a.rpgleinc:4 procedure:@copy/a.rpgleinc:HELP -> file:copy/a.rpgleinc EXACT
liba/PAY.rpgle:3 procedure:PAY@liba/PAY.rpgle:P -> file:copy/a.rpgleinc EXACT
libb/PAY.rpgle:2 program:PAY@libb/PAY.rpgle -> file:copy/a.rpgleinc EXACT`
	if got := strings.Join(got, "\n"); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestEvidenceOfIncludes(t *testing.T) {
	a := parsed("a.rpgle", "b.rpgle")
	a.Unit.References[1].Location.EndLine = 7
	want := []model.Dependency{{Source: "program:A", Target: "file:b.rpgle", Type: model.DependencyIncludes, Resolution: model.ResolutionExact, Evidence: model.SourceLocation{File: "a.rpgle", StartLine: 1, EndLine: 7}}}
	if got := build(t, a, parsed("b.rpgle")).Includes; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
