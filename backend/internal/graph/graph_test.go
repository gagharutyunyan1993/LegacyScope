package graph

import (
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// example has an entity of every kind and a dependency of every type:
//
//	A.rpgle       program:A with procedure:A.P and variable:A.V.F
//	b.rpgleinc    copybook with procedure:@b.rpgleinc:Q
//	program:X     external
//	procedure:y   external
//	table:T       with the columns C and D
func example() Input {
	code := func(name string, line int) model.SourceLocation {
		return model.SourceLocation{File: name, StartLine: line, EndLine: line + 1}
	}
	dependency := func(id, source string, kind model.DependencyType, target string, line int) model.Dependency {
		return model.Dependency{ID: id, Source: source, Target: target, Type: kind, Resolution: model.ResolutionExact, Evidence: code("A.rpgle", line)}
	}
	in := Input{
		Files: []model.SourceFile{
			{ID: "file:A.rpgle", Path: "A.rpgle", Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusParsed},
			{ID: "file:b.rpgleinc", Path: "b.rpgleinc", Role: new(model.SourceRoleCopybook), Status: model.SourceStatusPartial},
			{ID: "file:c.rpgle", Path: "c.rpgle", Status: model.SourceStatusFailed},
			{ID: "file:d.cbl", Path: "d.cbl", Status: model.SourceStatusSkipped},
		},
		Programs: []model.Program{{ID: "program:A", Name: "A", FileID: new("file:A.rpgle")}, {ID: "program:X", Name: "X", External: true}},
		Procedures: []model.Procedure{
			{ID: "procedure:A.P", Name: "P", OwnerID: new("program:A")},
			{ID: "procedure:@b.rpgleinc:Q", Name: "Q", OwnerID: new("file:b.rpgleinc")},
			{ID: "procedure:y", Name: "y", External: true},
		},
		Variables: []model.Variable{
			{ID: "variable:A.V", Name: "V", OwnerID: "program:A"},
			{ID: "variable:A.V.F", Name: "F", OwnerID: "variable:A.V"},
			{ID: "variable:A.P.L", Name: "L", OwnerID: "procedure:A.P"},
			{ID: "variable:@b.rpgleinc:W", Name: "W", OwnerID: "file:b.rpgleinc"},
		},
		Tables:  []model.DatabaseTable{{ID: "table:T", Name: "T"}},
		Columns: []model.DatabaseColumn{{ID: "column:T.D", Name: "D", TableID: "table:T"}, {ID: "column:T.C", Name: "C", TableID: "table:T"}},
		Dependencies: []model.Dependency{
			dependency("dep:1", "program:A", model.DependencyCalls, "procedure:A.P", 1),
			dependency("dep:2", "program:A", model.DependencyIncludes, "file:b.rpgleinc", 2),
			dependency("dep:9", "procedure:A.P", model.DependencyCalls, "program:X", 3),
			dependency("dep:10", "procedure:A.P", model.DependencyCalls, "program:X", 4),
			dependency("dep:11", "procedure:A.P", model.DependencyCalls, "procedure:A.P", 5),
			dependency("dep:12", "program:A", model.DependencyReads, "table:T", 6),
			dependency("dep:13", "program:A", model.DependencyReads, "column:T.C", 6),
			dependency("dep:14", "program:A", model.DependencyWrites, "table:T", 7),
			dependency("dep:15", "program:A", model.DependencyWrites, "column:T.C", 7),
			dependency("dep:16", "program:A", model.DependencyUpdates, "table:T", 8),
			dependency("dep:17", "program:A", model.DependencyUpdates, "column:T.C", 8),
			dependency("dep:18", "program:A", model.DependencyDeletes, "table:T", 9),
			dependency("dep:19", "program:A", model.DependencyReferences, "table:T", 9),
			dependency("dep:20", "program:A", model.DependencyReferences, "column:T.D", 9),
			dependency("dep:100", "file:b.rpgleinc", model.DependencyCalls, "procedure:y", 1),
			dependency("dep:101", "procedure:@b.rpgleinc:Q", model.DependencyCalls, "procedure:y", 2),
		},
	}
	in.Dependencies[5].AllColumns = true
	in.Dependencies[2].Resolution = model.ResolutionAmbiguous
	in.Dependencies[14].Evidence.File, in.Dependencies[15].Evidence.File = "b.rpgleinc", "b.rpgleinc"
	return in
}

func build(t testing.TB, in Input) *Graph {
	t.Helper()
	g, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestEmptyGraph(t *testing.T) {
	g := build(t, Input{})
	if _, ok := g.Node(""); ok || g.NodeCount() != 0 || g.EdgeCount() != 0 {
		t.Errorf("got %+v", g)
	}
	if _, ok := g.Dependency("dep:1"); ok {
		t.Error("got a dependency")
	}
}

func TestNodes(t *testing.T) {
	g := build(t, example())
	want := []Node{
		{ID: "file:A.rpgle", Kind: "FILE", Role: "PROGRAM_SOURCE"}, {ID: "file:b.rpgleinc", Kind: "FILE", Role: "COPYBOOK"}, {ID: "file:c.rpgle", Kind: "FILE"}, {ID: "file:d.cbl", Kind: "FILE"},
		{ID: "program:A", Kind: "PROGRAM"}, {ID: "program:X", Kind: "PROGRAM", External: true},
		{ID: "procedure:A.P", Kind: "PROCEDURE"}, {ID: "procedure:@b.rpgleinc:Q", Kind: "PROCEDURE"}, {ID: "procedure:y", Kind: "PROCEDURE", External: true},
		{ID: "variable:A.V", Kind: "VARIABLE"}, {ID: "variable:A.V.F", Kind: "VARIABLE"}, {ID: "variable:A.P.L", Kind: "VARIABLE"}, {ID: "variable:@b.rpgleinc:W", Kind: "VARIABLE"},
		{ID: "table:T", Kind: "TABLE"}, {ID: "column:T.C", Kind: "COLUMN"}, {ID: "column:T.D", Kind: "COLUMN"},
	}
	if g.NodeCount() != len(want) {
		t.Errorf("got %d nodes, want %d", g.NodeCount(), len(want))
	}
	for _, node := range want {
		if got, ok := g.Node(node.ID); !ok || got != node {
			t.Errorf("%s: got %+v, %t", node.ID, got, ok)
		}
	}
	for _, id := range []string{"", "program:B", "PROGRAM:A", "dep:1"} {
		if got, ok := g.Node(id); ok || got != (Node{}) {
			t.Errorf("%q: got %+v", id, got)
		}
	}
}

func TestDependencies(t *testing.T) {
	in := example()
	g := build(t, in)
	if g.EdgeCount() != len(in.Dependencies) {
		t.Errorf("got %d edges, want %d", g.EdgeCount(), len(in.Dependencies))
	}
	for _, want := range in.Dependencies {
		if got, ok := g.Dependency(want.ID); !ok || got != want {
			t.Errorf("got %+v, %t, want %+v", got, ok, want)
		}
	}
	for _, id := range []string{"", "dep:3", "dep:01", "1", "program:A"} {
		if got, ok := g.Dependency(id); ok || got != (model.Dependency{}) {
			t.Errorf("%q: got %+v", id, got)
		}
	}
}

// Numbers can have any size; they are never converted.
func TestDependencyIDs(t *testing.T) {
	for id, isValid := range map[string]bool{
		"dep:1": true, "dep:90": true, "dep:99999999999999999999999999": true,
		"": false, "dep:": false, "dep:0": false, "dep:01": false, "dep:-1": false, "dep:+1": false, "dep:1.5": false, "dep:1 ": false, " dep:1": false, "dep: 1": false,
		"dep:1a": false, "dep:1a2": false, "dep:0x1": false, "dep:१": false, "DEP:1": false, "diag:1": false, "1": false, "dep:dep:1": false,
	} {
		in := example()
		in.Dependencies = in.Dependencies[:1]
		in.Dependencies[0].ID = id
		if _, err := Build(in); (err == nil) != isValid {
			t.Errorf("%q: got error %v", id, err)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		name   string
		id     string // which the error must contain
		change func(*Input)
	}{
		{"empty identifier", `""`, func(in *Input) { in.Variables[0].ID = "" }},
		{"file twice", "file:A.rpgle", func(in *Input) { in.Files[3].ID = "file:A.rpgle" }},
		{"identifier of another kind", "table:T", func(in *Input) { in.Programs[1].ID = "table:T" }},
		{"dependency twice", "dep:9", func(in *Input) { in.Dependencies[0].ID = "dep:9" }},
		{"equal dependencies", "dep:100", func(in *Input) { in.Dependencies[0] = in.Dependencies[14] }},
		{"missing source", "program:NONE", func(in *Input) { in.Dependencies[3].Source = "program:NONE" }},
		{"empty source", "dep:10", func(in *Input) { in.Dependencies[3].Source = "" }},
		{"missing target", "program:NONE", func(in *Input) { in.Dependencies[3].Target = "program:NONE" }},

		// The source is the entity that contains the code.
		{"table as source", "dep:10", func(in *Input) { in.Dependencies[3].Source = "table:T" }},
		{"variable as source", "dep:10", func(in *Input) { in.Dependencies[3].Source = "variable:A.V" }},
		{"program source file as source", "dep:10", func(in *Input) { in.Dependencies[3].Source = "file:A.rpgle" }},
		{"external source", "dep:10", func(in *Input) { in.Dependencies[3].Source = "program:X" }},

		{"procedure without owner", "procedure:A.P", func(in *Input) { in.Procedures[0].OwnerID = nil }},
		{"missing owner of a procedure", "procedure:A.P", func(in *Input) { in.Procedures[0].OwnerID = new("program:NONE") }},
		{"procedure in a procedure", "procedure:A.P", func(in *Input) { in.Procedures[0].OwnerID = new("procedure:@b.rpgleinc:Q") }},
		{"procedure in a program source file", "procedure:A.P", func(in *Input) { in.Procedures[0].OwnerID = new("file:A.rpgle") }},
		{"procedure in an external program", "procedure:A.P", func(in *Input) { in.Procedures[0].OwnerID = new("program:X") }},
		{"external procedure with an owner", "procedure:y", func(in *Input) { in.Procedures[2].OwnerID = new("program:A") }},
		{"missing table", "column:T.C", func(in *Input) { in.Columns[1].TableID = "table:NONE" }},
		{"column of a program", "column:T.C", func(in *Input) { in.Columns[1].TableID = "program:A" }},
		{"missing owner of a variable", "variable:A.V.F", func(in *Input) { in.Variables[1].OwnerID = "variable:NONE" }},
		{"variable without owner", "variable:A.V.F", func(in *Input) { in.Variables[1].OwnerID = "" }},
		{"variable of a table", "variable:A.V.F", func(in *Input) { in.Variables[1].OwnerID = "table:T" }},
		{"variable in itself", "variable:A.V", func(in *Input) { in.Variables[0].OwnerID = "variable:A.V" }},
		{"variables in each other", "variable:A.V", func(in *Input) { in.Variables[0].OwnerID = "variable:A.V.F" }},
		{"program without file", "program:A", func(in *Input) { in.Programs[0].FileID = nil }},
		{"missing file of a program", "program:A", func(in *Input) { in.Programs[0].FileID = new("file:NONE") }},
		{"program in a program", "program:A", func(in *Input) { in.Programs[0].FileID = new("program:X") }},
		{"external program with a file", "program:X", func(in *Input) { in.Programs[1].FileID = new("file:A.rpgle") }},
		{"file without path", "file:c.rpgle", func(in *Input) { in.Files[2].Path = "" }},
		{"path twice", "file:c.rpgle", func(in *Input) { in.Files[2].Path = "A.rpgle" }},

		{"unknown type", "dep:12", func(in *Input) { in.Dependencies[5].Type = "USES" }},
		{"no type", "dep:12", func(in *Input) { in.Dependencies[5].Type = "" }},
		{"all columns of a column", "dep:13", func(in *Input) { in.Dependencies[6].AllColumns = true }},
		{"all columns of a program", "dep:10", func(in *Input) { in.Dependencies[3].AllColumns = true }},
		{"unknown resolution", "dep:12", func(in *Input) { in.Dependencies[5].Resolution = "exact" }},
		{"no resolution", "dep:12", func(in *Input) { in.Dependencies[5].Resolution = "" }},
		{"missing evidence", "dep:12", func(in *Input) { in.Dependencies[5].Evidence.File = "none.rpgle" }},
		{"identifier as evidence", "dep:12", func(in *Input) { in.Dependencies[5].Evidence.File = "file:A.rpgle" }},
		{"no line", "dep:12", func(in *Input) { in.Dependencies[5].Evidence.StartLine = 0 }},
		{"end before start", "dep:12", func(in *Input) { in.Dependencies[5].Evidence.EndLine = 5 }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := example()
			tt.change(&in)
			if g, err := Build(in); err == nil || g != nil || !strings.Contains(err.Error(), tt.id) {
				t.Errorf("got %+v and error %v", g, err)
			}
		})
	}
}

// Every type is tried with a target of every kind.
func TestTargets(t *testing.T) {
	kinds := map[string]string{"file": "file:b.rpgleinc", "program": "program:X", "procedure": "procedure:y", "variable": "variable:A.V", "table": "table:T", "column": "column:T.C"}
	for dependencyType, allowed := range map[model.DependencyType]string{
		"CALLS": "program procedure", "INCLUDES": "file", "DELETES": "table",
		"READS": "table column", "WRITES": "table column", "UPDATES": "table column", "REFERENCES": "table column",
	} {
		for kind, id := range kinds {
			in := example()
			in.Dependencies = in.Dependencies[:1]
			in.Dependencies[0].Type, in.Dependencies[0].Target = dependencyType, id
			if _, err := Build(in); (err == nil) != strings.Contains(allowed, kind) {
				t.Errorf("%s with a %s: got error %v", dependencyType, kind, err)
			}
		}
	}
}
