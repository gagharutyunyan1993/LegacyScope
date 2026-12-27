package resolver

import (
	"fmt"
	"testing"

	"legacyscope/internal/model"
)

// FuzzLookup compares the lookup with a simple version, which walks through
// the included files again for every name.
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
		included := make([][]int, count)
		declared := make([][3]string, count) // names of a variable, a prototype and an open subfield
		for i := range sources {
			sources[i] = parsed(fmt.Sprintf("%d.rpgleinc", i))
		}
		for len(program) > 0 {
			file, what, value := take(count), take(5), 0
			unit := sources[file].Unit
			switch what {
			case 0, 1:
				value = take(count)
				included[file] = append(included[file], value)
				unit.References = append(unit.References, model.Reference{Type: model.DependencyIncludes, PathPatterns: []string{sources[value].File.Path}})
			default:
				if declared[file][what-2] == "" {
					declared[file][what-2] = string(rune('A' + take(4)))
				}
			}
		}
		for i, names := range declared {
			f := declaring{sources[i]}
			structure := f.variable(0, "ROW", model.VariableKindDataStructure)
			f.Unit.Declarations[0].Qualified = false
			for kind, name := range names {
				switch {
				case name == "":
				case kind == 0:
					f.variable(0, name, model.VariableKindVariable)
				case kind == 1:
					f.prototype(name)
				default:
					f.variable(structure, name, model.VariableKindSubfield)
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
			for kind, declaredName := range declared[file] {
				if declaredName == name {
					return fmt.Sprintf("%d %d", file, kind)
				}
			}
			for _, next := range included[file] {
				if found := search(next, name, visited); found != "" {
					return found
				}
			}
			return ""
		}
		l := newLookup(files, e.symbols)
		for range 2 {
			for file := range sources {
				for _, name := range []string{"A", "B", "C", "D", "E", "B"} {
					got := ""
					if s := l.find(e.symbols.scopes[file][0], name); s != nil {
						kind := 0
						if s.Kind == model.DeclarationPrototype {
							kind = 1
						} else if *s.VariableKind == model.VariableKindSubfield {
							kind = 2
						}
						got = fmt.Sprintf("%d %d", s.scope.file, kind)
					}
					if want := search(file, name, map[int]bool{}); got != want {
						t.Fatalf("%s from file %d: got %q, want %q (includes %v, names %q)", name, file, got, want, included, declared)
					}
				}
			}
		}
	})
}
