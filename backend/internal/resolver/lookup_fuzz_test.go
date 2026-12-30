package resolver

import (
	"fmt"
	"testing"

	"legacyscope/internal/model"
)

// FuzzLookup compares the lookup with a simple version, which walks through
// the included files again for every name. Every file has a procedure.
func FuzzLookup(f *testing.F) {
	f.Add([]byte{4, 0, 1, 0, 2, 1, 2, 2, 3, 3, 0, 100, 3, 1, 100, 1, 2, 100, 2, 0})
	f.Add([]byte{7, 0, 3, 3, 0, 0, 5, 5, 6, 6, 5, 3, 1, 101, 6, 0, 101, 1, 5, 101, 2, 0, 0, 4, 4, 4})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) == 0 || len(program) > 120 {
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
		count := 1 + take(8)
		sources := make([]Source, count)
		included := make([][2][]int, count)  // by the file and by its procedure
		declared := make([][4]string, count) // names of a variable, a prototype, an open subfield and a variable of the procedure
		for i := range sources {
			sources[i] = parsed(fmt.Sprintf("%d.rpgleinc", i))
		}
		for len(program) > 0 {
			file, what, value := take(count), take(8), 0
			unit := sources[file].Unit
			switch what {
			case 0, 1, 2:
				value = take(count)
				r := model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, PathPatterns: []string{sources[value].File.Path}, Location: model.SourceLocation{File: unit.Path, StartLine: 1, EndLine: 1}}
				if what == 2 {
					r.Owner, r.Scope = 1, []string{"PROC"}
				}
				included[file][r.Owner] = append(included[file][r.Owner], value)
				unit.References = append(unit.References, r)
			case 7: // in a procedure without a readable name
				value = take(count)
				unit.References = append(unit.References, model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, UnknownOwner: true, PathPatterns: []string{sources[value].File.Path}, Location: model.SourceLocation{File: unit.Path, StartLine: 1, EndLine: 1}})
			default:
				if declared[file][what-3] == "" {
					declared[file][what-3] = string(rune('A' + take(4)))
				}
			}
		}
		for i, names := range declared {
			f := declaring{sources[i]}
			procedure, structure := f.procedure("PROC"), f.variable(0, "ROW", model.VariableKindDataStructure)
			f.Unit.Declarations[1].Qualified = false
			for kind, name := range names {
				switch {
				case name == "":
				case kind == 0:
					f.variable(0, name, model.VariableKindVariable)
				case kind == 1:
					f.prototype(name)
				case kind == 2:
					f.variable(structure, name, model.VariableKindSubfield)
				default:
					f.variable(procedure, name, model.VariableKindVariable)
				}
			}
		}
		files := resolvedFiles(t, sources)
		e, err := BuildEntities(files)
		if err != nil {
			t.Fatal(err)
		}

		var search func(file int, name string, visited map[int]bool) string
		search = func(file int, name string, visited map[int]bool) string {
			if visited[file] {
				return ""
			}
			visited[file] = true
			for kind, declaredName := range declared[file][:3] {
				if declaredName == name {
					return fmt.Sprintf("%d %d", file, kind)
				}
			}
			for _, next := range included[file][0] {
				if found := search(next, name, visited); found != "" {
					return found
				}
			}
			return ""
		}
		searchInProcedure := func(file int, name string) string {
			if declared[file][3] == name {
				return fmt.Sprintf("%d 3", file)
			}
			visited := map[int]bool{}
			for _, next := range included[file][1] {
				if found := search(next, name, visited); found != "" {
					return found
				}
			}
			return search(file, name, map[int]bool{})
		}
		l := newLookup(e.symbols, map[string]bool{"A": true, "B": true, "C": true, "D": true, "E": true})
		for range 2 {
			for place := range 2 * count {
				file, inProcedure := place/2, place%2 == 1
				from := e.symbols.scopes[file][0]
				if inProcedure {
					from = e.symbols.scopes[file][1]
				}
				for _, name := range []string{"A", "B", "C", "D", "E", "B"} {
					got := ""
					if s, _ := l.find(from, name); s != nil {
						kind := 0
						if s.Kind == model.DeclarationPrototype {
							kind = 1
						} else if *s.VariableKind == model.VariableKindSubfield {
							kind = 2
						} else if s.scope.parent != nil {
							kind = 3
						}
						got = fmt.Sprintf("%d %d", s.scope.reading, kind)
					}
					want := search(file, name, map[int]bool{})
					if inProcedure {
						want = searchInProcedure(file, name)
					}
					if got != want {
						t.Fatalf("%s from file %d: got %q, want %q (includes %v, names %q)", name, file, got, want, included, declared)
					}
				}
			}
		}
	})
}
