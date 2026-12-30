package resolver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// FuzzScopes builds declarations in any order and compares the result with
// that of a simple version, which looks at all earlier declarations again for
// each new one.
func FuzzScopes(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0, 0, 1, 0, 1, 2, 0, 0, 0, 0, 0, 1, 1, 2, 0, 3, 0, 0, 4, 1, 1})
	f.Add([]byte{1, 1, 0, 0, 1, 0, 0, 3, 0, 0, 0, 1, 2, 0, 1, 1, 0, 2, 1, 0, 3, 2, 1, 4, 3, 0, 5, 3})
	f.Add([]byte{2, 4, 0, 0, 5, 0, 0, 0, 0, 0, 3, 0, 0, 4, 1, 1, 4, 1, 1, 6, 2, 2})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) == 0 || len(program) > 150 {
			return
		}
		take := func(count int) int {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return int(b) % count
		}
		project := take(3)
		paths := [][2]string{{"a/ORDER.rpgle", "b/order.x.rpgle"}, {"a/ORDER.rpgle", "b/ORDER.rpgleinc"}, {"a/100%.A.rpgle", "b@c:d.rpgle"}}[project]
		units := [][2]string{{"ORDER@a/ORDER.rpgle", "ORDER@b/order.x.rpgle"}, {"ORDER", "b/ORDER.rpgleinc"}, {"100%25", "B%40C%3AD"}}[project]
		escape := strings.NewReplacer("%", "%25", ".", "%2E", "@", "%40", ":", "%3A").Replace

		sources := []Source{parsed(paths[0], paths[1]), parsed(paths[1])}
		if project != 1 {
			sources[0] = parsed(paths[0])
		}
		var programs, procedures, variables, includes, duplicates, exports []string
		type place struct{ id, prefix string }
		inside := [2][]place{} // by file and number
		for i, unit := range units {
			own := place{"program:" + unit, unit + "."}
			switch {
			case project == 1 && i == 1:
				own = place{"file:" + paths[1], "@" + unit + ":"}
			case project == 0:
				own.prefix = unit + ":"
			}
			inside[i] = []place{own}
			if strings.HasPrefix(own.id, "program:") {
				programs = append(programs, own.id)
			}
		}
		if project == 1 {
			// The second one is in a procedure without a readable name.
			includes = append(includes, inside[0][0].id, inside[0][0].id)
			sources[0].Unit.References = append(sources[0].Unit.References, model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, UnknownOwner: true, Location: model.SourceLocation{File: paths[0], StartLine: 2, EndLine: 2}, PathPatterns: []string{paths[1]}})
		}

		const maxDepth = 5
		isUsed := [2][]bool{{true}, {true}}
		for len(program) > 0 {
			file := take(2)
			unit := sources[file].Unit
			count := len(unit.Declarations)
			d := model.Declaration{Name: []string{"A", "B", "A.B", "%"}[take(4)], Location: model.SourceLocation{File: unit.Path, StartLine: count + 1, EndLine: count + 1}}
			kind := take(9)
			if kind != 0 && kind != 1 {
				d.Owner = take(count + 1)
			}
			for d.Owner > 0 {
				o := unit.Declarations[d.Owner-1]
				if (o.Kind == model.DeclarationProcedure || o.VariableKind != nil && *o.VariableKind == model.VariableKindDataStructure) && len(o.Scope) < maxDepth {
					d.Scope = append(slices.Clone(o.Scope), o.Name)
					break
				}
				d.Owner--
			}
			switch kind {
			case 0:
				d.Kind = model.DeclarationProcedure
			case 1:
				d.Kind, d.Linkage, d.LinkageName = model.DeclarationProcedure, new(model.LinkageProcedure), &model.NameExpression{Kind: model.NameLiteral, Text: "x"}
			case 2:
				d.Kind, d.Linkage, d.LinkageName = model.DeclarationPrototype, new(model.LinkageProcedure), &model.NameExpression{}
			case 3:
				d.Kind, d.Linkage, d.LinkageName = model.DeclarationPrototype, new(model.LinkageProgram), &model.NameExpression{}
			case 4, 5:
				d.Kind, d.VariableKind = model.DeclarationVariable, new(model.VariableKindDataStructure)
				// Structures inside others always are.
				d.Depth = 1
				if d.Owner > 0 {
					d.Depth += unit.Declarations[d.Owner-1].Depth
				}
				d.Qualified = kind == 4 || d.Owner > 0 && unit.Declarations[d.Owner-1].Kind == model.DeclarationVariable
			case 8:
				d.Kind = model.DeclarationFile
				for d.Owner > 0 && unit.Declarations[d.Owner-1].Kind != model.DeclarationProcedure { // not in a structure
					d.Owner = unit.Declarations[d.Owner-1].Owner
				}
				d.Scope = nil
				if d.Owner > 0 {
					d.Scope = []string{unit.Declarations[d.Owner-1].Name}
				}
			default:
				d.Kind, d.VariableKind = model.DeclarationVariable, new(model.VariableKindVariable)
			}

			outer := inside[file][d.Owner]
			used := isUsed[file][d.Owner]
			for i, other := range unit.Declarations {
				if !used || !isUsed[file][i+1] || other.Owner != d.Owner || other.Name != d.Name || (other.Kind == model.DeclarationFile) != (d.Kind == model.DeclarationFile) {
					continue
				}
				kinds := []model.DeclarationKind{other.Kind, d.Kind}
				isPair := slices.Contains(kinds, model.DeclarationProcedure) && slices.Contains(kinds, model.DeclarationPrototype)
				for _, one := range []model.Declaration{other, d} {
					if one.Kind == model.DeclarationPrototype && *one.Linkage == model.LinkageProgram {
						isPair = false
					}
				}
				if !isPair {
					used = false
					duplicates = append(duplicates, fmt.Sprintf("%d:%d", file, count+1))
				}
			}
			unit.Declarations = append(unit.Declarations, d)
			isUsed[file] = append(isUsed[file], used)
			key := outer.prefix + escape(d.Name)
			inside[file] = append(inside[file], place{"variable:" + key, key + "."})
			if d.Kind == model.DeclarationProcedure {
				inside[file][count+1].id = "procedure:" + key
				line := count + 10 // apart from the first directive
				if project == 1 && file == 0 {
					unit.References = append(unit.References, model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, Scope: []string{d.Name}, Owner: count + 1, Location: model.SourceLocation{File: unit.Path, StartLine: line, EndLine: line}, PathPatterns: []string{paths[1]}})
					if used {
						includes = append(includes, "procedure:"+key)
					} else {
						includes = append(includes, outer.id)
					}
				}
			}
			switch text := fmt.Sprintf("%d:%s in %s", file, inside[file][count+1].id, outer.id); {
			case !used:
			case d.Kind == model.DeclarationProcedure:
				procedures = append(procedures, text)
				if d.Linkage != nil {
					exports = append(exports, fmt.Sprintf("%d:%s", file, inside[file][count+1].id))
				}
			case d.Kind == model.DeclarationVariable:
				variables = append(variables, text)
			}
		}

		e := build(t, sources...)
		fileOf := func(path string) int { return slices.Index(paths[:], path) }
		got := [5][]string{}
		var sourcesOfIncludes []string
		for _, p := range e.Programs {
			got[0] = append(got[0], p.ID)
		}
		for _, p := range e.Procedures {
			got[1] = append(got[1], fmt.Sprintf("%d:%s in %s", fileOf(p.Location.File), p.ID, *p.OwnerID))
		}
		for _, v := range e.Variables {
			got[2] = append(got[2], fmt.Sprintf("%d:%s in %s", fileOf(v.Location.File), v.ID, v.OwnerID))
		}
		for _, d := range e.Includes {
			sourcesOfIncludes = append(sourcesOfIncludes, d.Source)
		}
		for _, d := range e.Diagnostics {
			got[3] = append(got[3], fmt.Sprintf("%d:%d", fileOf(d.Location.File), d.Location.StartLine))
		}
		for _, s := range e.symbols.exports["x"] {
			got[4] = append(got[4], fmt.Sprintf("%d:%s", s.scope.reading, s.id))
		}
		for i, want := range [][]string{programs, procedures, variables, duplicates, exports} {
			// The simple version mixes the files. A declaration can also have two
			// earlier ones with its name: a procedure and its prototype.
			slices.SortStableFunc(want, func(a, b string) int { return int(a[0]) - int(b[0]) })
			if want = slices.Compact(want); !slices.Equal(got[i], want) {
				t.Fatalf("list %d: got %q, want %q", i, got[i], want)
			}
		}
		if !slices.Equal(sourcesOfIncludes, includes) {
			t.Fatalf("includes: got %q, want %q", sourcesOfIncludes, includes)
		}

		// Every declaration that is used is found by its name, and no other.
		for file, source := range sources {
			for i, d := range source.Unit.Declarations {
				s := e.symbols.scopeOf(file, model.Reference{Owner: d.Owner})
				if (s != nil) != isUsed[file][d.Owner] {
					t.Fatalf("declaration %d in file %d: the scope around it is %v", i+1, file, s)
				}
				if s == nil {
					continue
				}
				found := s.names[d.Name].entity
				if d.Kind == model.DeclarationPrototype {
					found = s.names[d.Name].prototype
				}
				if d.Kind == model.DeclarationFile {
					found = nil
					if files := s.files[d.Name]; files != nil {
						found = files.last
					}
					if inside := e.symbols.scopeOf(file, model.Reference{Owner: d.Owner, Declaration: i + 1}); (inside != nil) != isUsed[file][i+1] {
						t.Fatalf("file %d in file %d: the scope of its references is %v", i+1, file, inside)
					}
				}
				if (found != nil && found.Declaration == &source.Unit.Declarations[i]) != isUsed[file][i+1] {
					t.Fatalf("declaration %d in file %d: found %v", i+1, file, found)
				}
			}
		}
	})
}

// FuzzSources checks with any source text that the parser and the resolver
// fit together. The rest is checked by build.
func FuzzSources(f *testing.F) {
	f.Add("dcl-ds a qualified;\ndcl-ds b;\nc ind;\nend-ds;\ndcl-ds b;\nc ind;\nend-ds;\nend-ds;", "dcl-pr p end-pr; dcl-proc p export; dcl-s a ind; a(); end-proc;\ndcl-proc p; /copy b.rpgleinc\nend-proc;")
	f.Add("dcl-proc 5;\ndcl-s a ind;\n/copy a.rpgle\ndcl-proc a export;\ndcl-pi *n extproc(x);\na ind;", "dcl-ds *n;\na ind;\na ind;\nend-ds;\n/copy b.rpgleinc")
	f.Add("dcl-pr ;\n/copy a.rpgle\nd", "dcl-ds *n;\na ind;\nend-ds;\n/copy b.rpgleinc") // two readings of the first file
	f.Fuzz(func(t *testing.T, first, second string) {
		if len(first)+len(second) > 2000 {
			return
		}
		sources := []Source{source("a.rpgle", first), source("b.rpgleinc", second), source("c/a.rpgle", second)}
		e := build(t, sources...)
		files, err := ResolveIncludes(sources)
		if err != nil {
			t.Fatal(err)
		}
		if len(files.Readings) != len(e.symbols.scopes) {
			t.Fatalf("%d readings, but %d of them have scopes", len(files.Readings), len(e.symbols.scopes))
		}
		used := map[string]bool{} // a file with several readings has its entities only once
		for i, reading := range files.Readings {
			for _, r := range reading.Unit.References {
				if s := e.symbols.scopeOf(i, r); s != nil && s.reading != i {
					t.Fatalf("a reference in reading %d has a scope of reading %d", i, s.reading)
				}
			}
			for _, s := range e.symbols.scopes[i] {
				if s != nil {
					for _, names := range s.names {
						if names.entity != nil {
							used[names.entity.id] = true
						}
					}
				}
			}
		}
		for _, p := range e.Procedures {
			if !used[p.ID] {
				t.Fatalf("no symbol has the procedure %s", p.ID)
			}
			delete(used, p.ID)
		}
		for _, v := range e.Variables {
			if !used[v.ID] {
				t.Fatalf("no symbol has the variable %s", v.ID)
			}
			delete(used, v.ID)
		}
		if len(used) > 0 {
			t.Fatalf("these symbols have no entity: %v", used)
		}
	})
}

// FuzzPrograms checks the names and identifiers of programs with any paths.
func FuzzPrograms(f *testing.F) {
	f.Add("ORDER.rpgle\na/order.x.rpgle\nb/PAY.sqlrpgle\nORDER@a/x.rpgle")
	f.Add("a.b/c\na/b.c\n.x\na/\nß.rpgle\nẞ.rpgle\n\xff.rpgle\n\xfe.rpgle")
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 1000 {
			return
		}
		paths := strings.Split(text, "\n")
		slices.Sort(paths)
		var sources []Source
		names := map[string]int{}
		for _, path := range slices.Compact(paths) {
			sources = append(sources, parsed(path))
			if !hasCopybookExtension(path) {
				names[strings.ToUpper(strings.SplitN(path[strings.LastIndex(path, "/")+1:], ".", 2)[0])]++
			}
		}
		e := build(t, sources...)
		for _, p := range e.Programs {
			want := model.ProgramID(p.Name)
			if names[p.Name] > 1 {
				want += "@" + strings.TrimPrefix(*p.FileID, "file:")
			}
			if names[p.Name] == 0 || p.ID != want || len(e.symbols.programs[p.Name]) != names[p.Name] {
				t.Fatalf("got %+v, want %s", p, want)
			}
		}
		if len(names) != len(e.symbols.programs) {
			t.Fatalf("got %v, want %v", e.symbols.programs, names)
		}
	})
}
