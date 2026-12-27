package resolver

import (
	"strings"
	"testing"

	"legacyscope/internal/model"
)

func TestRoles(t *testing.T) {
	for _, tt := range []struct {
		name    string
		sources []Source
		want    string
	}{
		{"alone", []Source{parsed("a.rpgle"), parsed("b.RPGLEINC"), limited("c.rpgleinc"), limited("d.rpgle"), skipped("e.cbl"), failed("f.rpgle"), failed("g.rpgleinc"), parsed("h.rpgleinc.rpgle")},
			"a.rpgle PROGRAM_SOURCE PARSED\nb.RPGLEINC COPYBOOK PARSED\nc.rpgleinc COPYBOOK PARSED\nd.rpgle - SKIPPED\ne.cbl - SKIPPED\nf.rpgle - FAILED\ng.rpgleinc COPYBOOK FAILED\nh.rpgleinc.rpgle PROGRAM_SOURCE PARSED"},
		{"included", []Source{parsed("a.rpgle", "b.rpgle", "c.rpgle", "d.cbl", "e.rpgle"), parsed("b.rpgle"), limited("c.rpgle"), skipped("d.cbl"), failed("e.rpgle")},
			"a.rpgle PROGRAM_SOURCE PARSED\nb.rpgle COPYBOOK PARSED\nc.rpgle COPYBOOK PARSED\nd.cbl COPYBOOK SKIPPED\ne.rpgle COPYBOOK FAILED"},
		{"included by a program in an unsupported format", []Source{limited("a.rpgle", "b.rpgle", "c.rpgle", "d.rpg"), parsed("b.rpgle"), limited("c.rpgle"), skipped("d.rpg")},
			"a.rpgle - SKIPPED\nb.rpgle PROGRAM_SOURCE PARSED\nc.rpgle - SKIPPED\nd.rpg - SKIPPED"},
		{"included through others", []Source{parsed("a.rpgleinc", "b.rpgle"), limited("b.rpgle", "c.rpgle"), limited("c.rpgle", "d.rpgle"), parsed("d.rpgle")},
			"a.rpgleinc COPYBOOK PARSED\nb.rpgle COPYBOOK PARSED\nc.rpgle COPYBOOK PARSED\nd.rpgle COPYBOOK PARSED"},
		{"included by itself", []Source{parsed("a.rpgle", "a.rpgle"), limited("b.rpgle", "b.rpgle")}, "a.rpgle COPYBOOK PARSED\nb.rpgle - SKIPPED"},
		{"candidates", []Source{parsed("a.rpgle", "b.*"), limited("b.rpgle"), limited("b.sqlrpgle", "c.rpgle"), limited("c.rpgle")}, "a.rpgle PROGRAM_SOURCE PARSED\nb.rpgle COPYBOOK PARSED\nb.sqlrpgle COPYBOOK PARSED\nc.rpgle COPYBOOK PARSED"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, file := range resolve(t, tt.sources).Files {
				got = append(got, describeFile(file.SourceFile))
			}
			if got := strings.Join(got, "\n"); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestStatusOfParsedFiles(t *testing.T) {
	partial := map[model.DiagnosticCode]bool{
		model.DiagnosticSyntaxError: true, model.DiagnosticUnsupportedSyntax: true, model.DiagnosticUnsupportedSQL: true, model.DiagnosticUnsupportedNativeIO: true,
		model.DiagnosticConditionalCompilation: false, model.DiagnosticDynamicSQL: false, model.DiagnosticUnresolvedInclude: false,
	}
	for code, isPartial := range partial {
		want := model.SourceStatusParsed
		if isPartial {
			want = model.SourceStatusPartial
		}
		// The status does not depend on what the caller thinks of it.
		other := limited("b.rpgle").found(model.DiagnosticConditionalCompilation).found(code)
		other.File.Status = model.SourceStatusPartial
		for _, file := range resolve(t, []Source{parsed("a.rpgle", "b.rpgle").found(code), other}).Files {
			if file.Status != want {
				t.Errorf("%s in %s: got %s, want %s", code, file.Path, file.Status, want)
			}
		}
	}

	// A problem that is found here does not change the status.
	if file := resolve(t, []Source{parsed("a.rpgle", "x.rpgle")}).Files[0]; file.Status != model.SourceStatusParsed {
		t.Errorf("got %s", file.Status)
	}
}

func TestDiscardedFiles(t *testing.T) {
	order := limited("order.rpgle", "x.rpgle", "order.rpgle").found(model.DiagnosticSyntaxError).found(model.DiagnosticConditionalCompilation)
	result := resolve(t, []Source{order, parsed("a.rpgle").found(model.DiagnosticDynamicSQL)})
	if got, want := describe(result), "a.rpgle PROGRAM_SOURCE PARSED\norder.rpgle - SKIPPED\n\na.rpgle:1 DYNAMIC_SQL\nfile:order.rpgle UNSUPPORTED_FORMAT"; got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if file := result.Files[1]; file.Unit != nil || file.Included != nil {
		t.Errorf("got %+v", file)
	}
	if got, want := result.Diagnostics[1].Message, "The program source is not fully free-form. Only copybooks are supported in this format."; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
