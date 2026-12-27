package impact

import (
	"strings"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// input reads a project from lines like these:
//
//	1 program:A -> procedure:B.P    a dependency with its number
//	2 program:A -> table:T *        the same with allColumns
//	table:T                         an entity
//
// Entities are created when they are named for the first time, together with
// their owner, which these tests take from the identifier: procedure:A.P
// belongs to program:A, procedure:@c:P to the copybook file:c, and procedure:P
// is external. A number can be given as "dep:1", too.
func input(text string) graph.Input {
	in := graph.Input{}
	known := map[string]string{} // entity and the path of its file
	var add func(id string) string
	add = func(id string) string {
		if path, ok := known[id]; ok {
			return path
		}
		kind, name, _ := strings.Cut(id, ":")
		path := ""
		switch kind {
		case "file":
			path = name
			in.Files = append(in.Files, model.SourceFile{ID: id, Path: path, Role: new(model.SourceRoleCopybook), Status: model.SourceStatusParsed})
		case "program":
			path = name + ".rpgle"
			in.Files = append(in.Files, model.SourceFile{ID: "file:" + path, Path: path, Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusPartial})
			in.Programs = append(in.Programs, model.Program{ID: id, FileID: new("file:" + path)})
		case "procedure":
			p := model.Procedure{ID: id}
			if copybook, _, ok := strings.Cut(strings.TrimPrefix(name, "@"), ":"); ok {
				p.OwnerID = new("file:" + copybook)
			} else if program, _, ok := strings.Cut(name, "."); ok {
				p.OwnerID = new("program:" + program)
			}
			if p.External = p.OwnerID == nil; !p.External {
				path = add(*p.OwnerID)
			}
			in.Procedures = append(in.Procedures, p)
		case "variable":
			in.Variables = append(in.Variables, model.Variable{ID: id, OwnerID: "program:" + strings.Split(name, ".")[0]})
			add(in.Variables[len(in.Variables)-1].OwnerID)
		case "table":
			in.Tables = append(in.Tables, model.DatabaseTable{ID: id})
		case "column":
			table, _ := model.TableOfColumn(id)
			add(table)
			in.Columns = append(in.Columns, model.DatabaseColumn{ID: id, TableID: table})
		}
		known[id] = path
		return path
	}
	for line := range strings.Lines(text) {
		words := strings.Fields(line)
		if len(words) < 4 || words[2] != "->" {
			for _, id := range words {
				add(id)
			}
			continue
		}
		d := model.Dependency{ID: "dep:" + strings.TrimPrefix(words[0], "dep:"), Source: words[1], Target: words[3], Resolution: model.ResolutionExact, AllColumns: len(words) > 4}
		d.Evidence = model.SourceLocation{File: add(d.Source), StartLine: 1, EndLine: 1}
		add(d.Target)
		switch kind, _, _ := strings.Cut(d.Target, ":"); kind {
		case "file":
			d.Type = model.DependencyIncludes
		case "table", "column":
			d.Type = model.DependencyReads
		default:
			d.Type = model.DependencyCalls
		}
		in.Dependencies = append(in.Dependencies, d)
	}
	return in
}

func build(t testing.TB, in graph.Input) *graph.Graph {
	t.Helper()
	g, err := graph.Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
