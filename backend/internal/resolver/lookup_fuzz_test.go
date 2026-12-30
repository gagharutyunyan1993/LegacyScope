package resolver

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"legacyscope/internal/model"
)

// FuzzLookup compares the lookup with a simple version, which walks through
// the included files again for every name. Every file has two procedures.
func FuzzLookup(f *testing.F) {
	f.Add([]byte{4, 0, 1, 0, 2, 1, 2, 2, 3, 3, 0, 100, 3, 1, 100, 1, 2, 100, 2, 0})
	f.Add([]byte{7, 0, 3, 3, 0, 0, 5, 5, 6, 6, 5, 3, 1, 101, 6, 0, 101, 1, 5, 101, 2, 0, 0, 4, 4, 4})
	f.Add([]byte("shared copybooks, procedures and circles"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 0 && len(program) <= 120 {
			checkLookup(t, program)
		}
	})
}

// randomPrograms calls a function with the given number of random inputs.
func randomPrograms(seed uint64, count, longest int, check func(program []byte)) {
	random := rand.New(rand.NewPCG(seed, 1))
	for range count {
		program := make([]byte, 10+random.IntN(longest-10))
		for i := range program {
			program[i] = byte(random.IntN(256))
		}
		check(program)
	}
}

func TestLookupOfRandomProjects(t *testing.T) {
	found, missing, uncertain := 0, 0, 0
	randomPrograms(7, 10_000, 100, func(program []byte) {
		a, b, isUncertain := checkLookup(t, program)
		found, missing = found+a, missing+b
		if isUncertain {
			uncertain++
		}
	})
	if min(found, missing) < 100_000 || uncertain < 1000 {
		t.Errorf("the projects are too simple: %d names are found and %d are not, %d projects with uncertain names", found, missing, uncertain)
	}
}

// checkLookup returns how many searches find something, and whether an answer
// depends on the entry into a circle.
func checkLookup(t *testing.T, program []byte) (found, missing int, isUncertain bool) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	count := 1 + take(10)
	sources := make([]Source, count)
	included := make([][3][]int, count)  // by the file and by its procedures
	declared := make([][5]string, count) // names of a variable, a prototype, an open subfield and a variable of each procedure
	for i := range sources {
		sources[i] = parsed(fmt.Sprintf("%d.rpgleinc", i))
	}
	for len(program) > 0 {
		file, what, value := take(count), take(10), 0
		unit := sources[file].Unit
		switch what {
		case 0, 1, 2, 3:
			value = take(count)
			r := model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, PathPatterns: []string{sources[value].File.Path}, Location: model.SourceLocation{File: unit.Path, StartLine: 1, EndLine: 1}}
			if what > 1 {
				r.Owner, r.Scope = what-1, []string{fmt.Sprintf("PROC%d", what-1)}
			}
			included[file][r.Owner] = append(included[file][r.Owner], value)
			unit.References = append(unit.References, r)
		case 9: // in a procedure without a readable name
			value = take(count)
			unit.References = append(unit.References, model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, UnknownOwner: true, PathPatterns: []string{sources[value].File.Path}, Location: model.SourceLocation{File: unit.Path, StartLine: 1, EndLine: 1}})
		default:
			if declared[file][what-4] == "" {
				declared[file][what-4] = string(rune('A' + take(4)))
			}
		}
	}
	for i, names := range declared {
		f := declaring{sources[i]}
		procedures := []int{f.procedure("PROC1"), f.procedure("PROC2")}
		structure := f.variable(0, "ROW", model.VariableKindDataStructure)
		f.Unit.Declarations[structure-1].Qualified = false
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
				f.variable(procedures[kind-3], name, model.VariableKindVariable)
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
	searchInProcedure := func(file, procedure int, name string) string {
		if declared[file][2+procedure] == name {
			return fmt.Sprintf("%d 3", file)
		}
		visited := map[int]bool{}
		for _, next := range included[file][procedure] {
			if found := search(next, name, visited); found != "" {
				return found
			}
		}
		return search(file, name, map[int]bool{})
	}
	for _, way := range ways {
		l := newLookup(e.symbols, map[string]bool{"A": true, "B": true, "C": true, "D": true, "E": true})
		way.choose(l.nearest)
		for range 2 {
			for place := range 3 * count {
				file, procedure := place/3, place%3
				from := e.symbols.scopes[file][procedure]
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
					if procedure > 0 {
						want = searchInProcedure(file, procedure, name)
					}
					if got != want {
						t.Fatalf("%s: %s from file %d, procedure %d: got %q, want %q (includes %v, names %q)", way.name, name, file, procedure, got, want, included, declared)
					}
					if want == "" {
						missing++
					} else {
						found++
					}
				}
			}
		}
		for _, inFile := range l.scopes {
			for _, s := range inFile {
				for list := range l.nearest.lists {
					if s == nil { // a duplicate
						continue
					}
					if _, isKnown := l.nearest.answers.find(s, list); !isKnown && l.nearest.answers.areComplete(s) {
						isUncertain = true
					}
				}
			}
		}
	}
	return found, missing, isUncertain
}
