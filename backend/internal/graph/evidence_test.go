package graph

import (
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
)

// The evidence of a dependency is in the file that contains the code of its
// source. dep:9 starts at a procedure of program:A, dep:1 at program:A itself,
// dep:100 at a copybook and dep:101 at a procedure of the copybook.
func TestFilesOfDependencies(t *testing.T) {
	const program, copybook = "A.rpgle", "b.rpgleinc"
	role := func(file int, role *model.SourceRole) func(*Input) {
		return func(in *Input) { in.Files[file].Role = role }
	}
	status := func(file int, status model.SourceStatus) func(*Input) {
		return func(in *Input) { in.Files[file].Status = status }
	}
	evidence := func(id, file string) func(*Input) {
		return func(in *Input) {
			for i := range in.Dependencies {
				if in.Dependencies[i].ID == id {
					in.Dependencies[i].Evidence.File = file
				}
			}
		}
	}
	include := func(file string) func(*Input) {
		return func(in *Input) { in.Dependencies[1].Target = file }
	}
	// onlyCopybook leaves only the files and what the copybook does itself.
	onlyCopybook := func(in *Input) {
		in.Procedures = in.Procedures[2:]
		in.Programs, in.Variables, in.Dependencies = nil, nil, in.Dependencies[14:15]
	}
	for _, tt := range []struct {
		name    string
		want    string // identifier in the error, or empty if the input is valid
		changes []func(*Input)
	}{
		{"unchanged", "", nil},
		{"1: program", "dep:1", []func(*Input){evidence("dep:1", copybook)}},
		{"2: procedure of a program", "dep:9", []func(*Input){evidence("dep:9", copybook)}},
		{"3: copybook", "dep:100", []func(*Input){evidence("dep:100", program)}},
		{"4: procedure of a copybook", "dep:101", []func(*Input){evidence("dep:101", program)}},
		{"file that was not parsed", "dep:1", []func(*Input){evidence("dep:1", "c.rpgle")}},
		{"5: include of a program source", "dep:2", []func(*Input){include("file:A.rpgle")}},
		{"6: include of a file without role", "dep:2", []func(*Input){include("file:c.rpgle")}},
		{"7: program in a copybook", "program:A", []func(*Input){role(0, new(model.SourceRoleCopybook))}},
		{"program in a file without role", "program:A", []func(*Input){role(0, nil)}},
		{"8: skipped copybook as source", "dep:100", []func(*Input){onlyCopybook, status(1, model.SourceStatusSkipped)}},
		{"9: failed copybook as source", "dep:100", []func(*Input){onlyCopybook, status(1, model.SourceStatusFailed)}},
		{"copybook without status as source", "dep:100", []func(*Input){onlyCopybook, status(1, "")}},
		{"10: include of a skipped copybook", "", []func(*Input){role(3, new(model.SourceRoleCopybook)), include("file:d.cbl")}},
		{"11: include of a failed copybook", "", []func(*Input){role(2, new(model.SourceRoleCopybook)), include("file:c.rpgle")}},
		{"12: partial copybook as source", "", []func(*Input){status(1, model.SourceStatusPartial)}},
		{"parsed copybook as source", "", []func(*Input){status(1, model.SourceStatusParsed)}},
		{"partial program", "", []func(*Input){status(0, model.SourceStatusPartial)}},
		{"skipped program", "program:A", []func(*Input){status(0, model.SourceStatusSkipped)}},
		{"failed program", "program:A", []func(*Input){status(0, model.SourceStatusFailed)}},
		{"program without status", "program:A", []func(*Input){status(0, "")}},
		{"procedure of a skipped copybook", "procedure:@b.rpgleinc:Q", []func(*Input){status(1, model.SourceStatusSkipped)}},
		{"variable of a failed copybook", "variable:@b.rpgleinc:W", []func(*Input){func(in *Input) { in.Procedures, in.Dependencies = nil, nil; in.Variables = in.Variables[3:] }, status(1, model.SourceStatusFailed)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := example()
			for _, change := range tt.changes {
				change(&in)
			}
			g, err := Build(in)
			if tt.want == "" {
				if err != nil || g == nil {
					t.Errorf("got error %v", err)
				}
				return
			}
			if err == nil || g != nil || !strings.Contains(err.Error(), `"`+tt.want+`"`) {
				t.Errorf("got %+v and error %v, want an error for %s", g, err, tt.want)
			}
		})
	}
}

// The file is found through the fields of the entities. Identifiers say
// nothing to the graph.
func TestIdentifiersAreOpaque(t *testing.T) {
	in := Input{
		Files: []model.SourceFile{
			{ID: "x", Path: "one", Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusParsed},
			{ID: "file:one", Path: "two", Role: new(model.SourceRoleCopybook), Status: model.SourceStatusParsed},
		},
		Programs:   []model.Program{{ID: "table:P", FileID: new("x")}},
		Procedures: []model.Procedure{{ID: "file:two", OwnerID: new("table:P")}},
		Dependencies: []model.Dependency{{ID: "dep:1", Source: "file:two", Target: "table:P", Type: model.DependencyCalls, Resolution: model.ResolutionExact,
			Evidence: model.SourceLocation{File: "one", StartLine: 1, EndLine: 1}}},
	}
	build(t, in)
	in.Dependencies[0].Evidence.File = "two"
	if _, err := Build(in); err == nil {
		t.Error("got no error for the evidence in another file")
	}
}

// FuzzResolvedProject checks that the graph accepts every project that the
// resolver returns: its errors must never be a problem of the analyzed code.
func FuzzResolvedProject(f *testing.F) {
	f.Add("/copy b.rpgleinc\ndcl-pr q end-pr;\nq();\n/copy a.rpgle", "/copy a.rpgle\ndcl-proc q export;\nexec sql delete from T;\nend-proc;", "/copy d.cbl\n/copy c.rpgle")
	f.Add("dcl-ds r extname('T') qualified; f char(1); end-ds;\ndcl-proc p; /copy b.rpgleinc\nend-proc;", "dcl-s = ;\n/include c.rpgle\nexec sql select * from T;", "dcl-f F;\ndcl-proc;\n/copy b.rpgleinc\nend-proc;")
	f.Add("exec sql include d;", "**free\ndcl-s x char(1);\nx();", "     D x  S  1\n      /copy b.rpgleinc")
	f.Fuzz(func(t *testing.T, first, second, third string) {
		if len(first)+len(second)+len(third) > 2000 {
			return
		}
		var sources []resolver.Source
		for _, s := range [][2]string{{"a.rpgle", first}, {"b.rpgleinc", second}, {"c.rpgle", third}} {
			file := model.SourceFile{ID: model.FileID(s[0]), Path: s[0], Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}
			unit := rpgle.Parse(file, s[1])
			sources = append(sources, resolver.Source{File: file, Unit: &unit})
		}
		for name, problem := range map[string]model.DiagnosticCode{"d.cbl": model.DiagnosticUnsupportedLanguage, "e.rpgleinc": model.DiagnosticUnreadableFile} {
			file := model.SourceFile{ID: model.FileID(name), Path: name, Language: model.LanguageRPGLE, Status: model.SourceStatusFailed}
			d, _ := model.NewDiagnostic(problem, file.ID, nil, "Test.")
			sources = append(sources, resolver.Source{File: file, Diagnostics: []model.Diagnostic{d}})
		}
		p, err := resolver.Resolve(sources, resolver.DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		in := Input{Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables, Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies}
		g, err := Build(in)
		if err != nil {
			t.Fatalf("%v\n%+v", err, in)
		}
		checkGraph(t, g, in)
	})
}
