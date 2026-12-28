package graph

import (
	"maps"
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

// resolved parses three files, of which the second one is a copybook, and
// resolves them together with two files that were not parsed.
func resolved(t *testing.T, texts [3]string) Input {
	t.Helper()
	var sources []resolver.Source
	for i, name := range []string{"a.rpgle", "b.rpgleinc", "c.rpgle"} {
		file := model.SourceFile{ID: model.FileID(name), Path: name, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}
		unit := rpgle.Parse(file, texts[i])
		sources = append(sources, resolver.Source{File: file, Unit: &unit})
	}
	for _, unparsed := range []struct {
		file    model.SourceFile
		problem model.DiagnosticCode
	}{
		{model.SourceFile{Path: "d.cbl", Language: model.LanguageCOBOL, Status: model.SourceStatusSkipped}, model.DiagnosticUnsupportedLanguage},
		{model.SourceFile{Path: "e.rpgleinc", Language: model.LanguageRPGLE, Status: model.SourceStatusFailed}, model.DiagnosticUnreadableFile},
	} {
		file := unparsed.file
		file.ID = model.FileID(file.Path)
		d, _ := model.NewDiagnostic(unparsed.problem, file.ID, nil, "Test.")
		sources = append(sources, resolver.Source{File: file, Diagnostics: []model.Diagnostic{d}})
	}
	p, err := resolver.Resolve(sources, resolver.DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	return Input{Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables, Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies}
}

// freeSeeds are valid sources. Without them, the fuzz test starts only with
// projects that have no dependencies.
var freeSeeds = []struct {
	texts [3]string
	want  map[model.DependencyType]int
}{
	{[3]string{`**free
/copy b.rpgleinc
dcl-pr nextProgram extpgm('C') end-pr;
dcl-pr help extproc('HELP') end-pr;
nextProgram();
help();
work();
dcl-proc work;
  exec sql select NAME into :name from CUSTOMERS;
  work();
end-proc;`, `**free
dcl-ds row extname('CUSTOMERS') end-ds;
dcl-proc shared;
  exec sql delete from ORDERS;
end-proc;`, `**free
dcl-f ITEMS;
exec sql insert into ORDERS (ID) values (:id);
exec sql update ORDERS set ID = 1 where NUMBER = 2;`},
		map[model.DependencyType]int{"CALLS": 4, "INCLUDES": 1, "READS": 2, "WRITES": 2, "UPDATES": 2, "DELETES": 1, "REFERENCES": 3}},
	{[3]string{`**free
/copy b.rpgleinc
/copy e.rpgleinc
exec sql select * from S.T, T;`, `**free
/copy b.rpgleinc`, `**free
/copy d.cbl
dcl-proc p;
  dcl-pr c extpgm end-pr;
  c();
end-proc;`},
		map[model.DependencyType]int{"CALLS": 1, "INCLUDES": 4, "READS": 2}},
}

func TestFreeSeeds(t *testing.T) {
	for i, seed := range freeSeeds {
		in := resolved(t, seed.texts)
		got := map[model.DependencyType]int{}
		for _, d := range in.Dependencies {
			got[d.Type]++
		}
		if !maps.Equal(got, seed.want) {
			t.Errorf("seed %d: got %v, want %v", i, got, seed.want)
		}
		checkGraph(t, build(t, in), in)
	}
}

// FuzzResolvedProject checks that the graph accepts every project that the
// resolver returns: its errors must never be a problem of the analyzed code.
func FuzzResolvedProject(f *testing.F) {
	for _, seed := range freeSeeds {
		f.Add(seed.texts[0], seed.texts[1], seed.texts[2])
	}
	f.Add("/copy b.rpgleinc\ndcl-pr q end-pr;\nq();\n/copy a.rpgle", "/copy a.rpgle\ndcl-proc q export;\nexec sql delete from T;\nend-proc;", "/copy d.cbl\n/copy c.rpgle")
	f.Add("dcl-ds r extname('T') qualified; f char(1); end-ds;\ndcl-proc p; /copy b.rpgleinc\nend-proc;", "dcl-s = ;\n/include c.rpgle\nexec sql select * from T;", "dcl-f F;\ndcl-proc;\n/copy b.rpgleinc\nend-proc;")
	f.Add("/copy b.rpgleinc\ndcl-ds T ext; x ind; end-ds;\ndcl-ds T ext end-ds;", "dcl-ds U ext end-ds;\ndcl-ds *n ext end-ds;", "dcl-proc p; dcl-ds T ext end-ds; dcl-ds i psds; s *status; end-ds; end-proc;")
	f.Add("/copy b.rpgleinc\nq(%paddr(r) : q());\ndcl-proc q; end-proc;", "dcl-s p pointer(*proc) inz(%paddr(q));\ndcl-f D workstn handler('A');", "data-gen a %data(b) %gen('A');\ndcl-proc;\ndata-into %handler(q : a) %data(b) %parser(c);")
	f.Add("exec sql include d;", "**free\ndcl-s x char(1);\nx();", "     D x  S  1\n      /copy b.rpgleinc")
	f.Fuzz(func(t *testing.T, first, second, third string) {
		if len(first)+len(second)+len(third) > 2000 {
			return
		}
		in := resolved(t, [3]string{first, second, third})
		g, err := Build(in)
		if err != nil {
			t.Fatalf("%v\n%+v", err, in)
		}
		checkGraph(t, g, in)
	})
}
