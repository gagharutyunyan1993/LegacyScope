package resolver

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// FuzzSharedConstants compares the meaning of a name in every file and every
// procedure with a simple version, which copies the text of all included files
// into one list for each of them.
func FuzzSharedConstants(f *testing.F) {
	f.Add([]byte{2, 0, 1, 1, 0, 2, 3, 1, 0, 0, 3})
	f.Add([]byte("copybooks, procedures and constants"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650"))
	f.Add([]byte("970020707000700000000720C0C10&")) // two constants in a circle
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) <= 200 {
			checkSharedConstants(t, program)
		}
	})
}

func TestSharedConstantsOfRandomProjects(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	total := sharedConstants{}
	for range 8000 {
		program := make([]byte, 20+random.IntN(60))
		for i := range program {
			program[i] = byte(random.IntN(256))
		}
		found := checkSharedConstants(t, program)
		total.damaged += found.damaged
		total.contextual += found.contextual
		total.replaced += found.replaced
		total.circles += found.circles
	}
	if min(total.damaged, total.contextual, total.replaced) < 250 || total.circles < 40 {
		t.Errorf("the projects are too simple: %+v", total)
	}
}

// sharedConstants says how often something happens in a project.
type sharedConstants struct {
	damaged, contextual int
	replaced            int // a constant is nearer than a procedure or prototype that counts
	circles             int // a name has both meanings in files that include each other
}

func checkSharedConstants(t *testing.T, program []byte) (found sharedConstants) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	// Every file consists of the file level and of a procedure.
	type declaration struct {
		file, line int
		kind       string // "doubt", "call" or "variable"
	}
	type level struct {
		declared []declaration
		included []int
	}
	const names = "KL"
	count := 1 + take(6)
	files := make([][2]map[byte]*level, count)
	sources := make([]Source, count)
	project := ""
	for i := range files {
		lines := []string{"**FREE"}
		for l := range files[i] {
			files[i][l] = map[byte]*level{'K': {}, 'L': {}}
			if l == 1 {
				lines = append(lines, "dcl-proc Q;")
			}
			for range take(4) {
				name := names[take(4)/3]
				at := files[i][l][name]
				kind := ""
				line := len(lines) + 1
				switch what := take(8); what {
				case 0, 1, 2:
					next := take(count)
					for _, other := range files[i][l] {
						other.included = append(other.included, next)
					}
					lines = append(lines, fmt.Sprintf("/copy F%d.rpgleinc", next))
				case 3, 4:
					kind = "doubt"
					lines = append(lines, "dcl-c", fmt.Sprintf("%c (1);", name))
				case 5:
					kind = "call"
					lines = append(lines, fmt.Sprintf("dcl-pr %c extpgm('R') end-pr;", name))
				case 6:
					kind = "variable"
					lines = append(lines, fmt.Sprintf("dcl-c %c 'T';", name))
				default:
					if l == 0 {
						kind = "call"
						lines = append(lines, fmt.Sprintf("dcl-proc %c;", name), "end-proc;")
					} else {
						kind = "variable"
						lines = append(lines, fmt.Sprintf("dcl-s %c ind dim(3);", name))
					}
				}
				if kind != "" {
					at.declared = append(at.declared, declaration{i, line, kind})
				}
			}
		}
		lines = append(lines, "end-proc;")
		sources[i] = source(fmt.Sprintf("F%d.rpgleinc", i), strings.Join(lines[1:], "\n"))
		project += fmt.Sprintf("F%d.rpgleinc\n%s\n", i, strings.Join(lines, "\n"))
	}

	// visible returns all declarations of a name that can be used in a level,
	// the nearest one first, and those that a directive brings there.
	visible := func(i, l int, name byte, isUsed func(declaration) bool) (all, brought []declaration) {
		var walk func(file int, reached map[int]bool) []declaration
		add := func(at *level, reached map[int]bool) (list []declaration) {
			for _, d := range at.declared {
				if isUsed(d) {
					list = append(list, d)
					break // the others are duplicates
				}
			}
			for _, next := range at.included {
				included := walk(next, reached)
				brought = append(brought, included...)
				list = append(list, included...)
			}
			return list
		}
		walk = func(file int, reached map[int]bool) []declaration {
			if reached[file] {
				return nil
			}
			reached[file] = true
			return add(files[file][0][name], reached)
		}
		if l == 1 {
			all = add(files[i][1][name], map[int]bool{})
			before := brought
			all = append(all, walk(i, map[int]bool{})...)
			return all, before
		}
		all = walk(i, map[int]bool{})
		return all, brought
	}
	firstOther := func(i, l int, name byte) string {
		if all, _ := visible(i, l, name, func(d declaration) bool { return d.kind != "doubt" }); len(all) > 0 {
			return all[0].kind
		}
		return ""
	}

	result := resolvedFiles(t, sources)
	e, err := BuildEntities(result)
	if err != nil {
		t.Fatal(err)
	}
	l := newLookup(e.symbols, map[string]bool{"K": true, "L": true})
	var got, want []string // the reported constants
	isDuplicate := map[string]bool{}
	for _, d := range e.Diagnostics {
		if d.Code == model.DiagnosticDuplicateDeclaration {
			isDuplicate[fmt.Sprintf("%s:%d", d.Location.File, d.Location.StartLine)] = true
		}
		if d.Code == model.DiagnosticSyntaxError {
			isContextual := strings.Contains(d.Message, "includes this file")
			got = append(got, fmt.Sprintf("%s:%d %t", d.Location.File, d.Location.StartLine, isContextual))
		}
	}
	hasCircle := map[byte]bool{}
	for i := range names {
		name := names[i]
		// In a circle, each file can have another first declaration, so it matters
		// whether the files in it lead to declarations of both kinds.
		kinds := func(from int) (reached map[int]bool, all map[string]bool) {
			reached, all = map[int]bool{}, map[string]bool{}
			for open := []int{from}; len(open) > 0; open = open[1:] {
				at := files[open[0]][0][name]
				for _, d := range at.declared {
					if d.kind != "doubt" {
						all[d.kind] = true
						break
					}
				}
				for _, next := range at.included {
					if !reached[next] {
						reached[next] = true
						open = append(open, next)
					}
				}
			}
			return reached, all
		}
		for a := range count {
			for b := range a {
				reachedFromA, all := kinds(a)
				if reachedFromB, _ := kinds(b); reachedFromA[b] && reachedFromB[a] && len(all) == 2 {
					hasCircle[name] = true
				}
			}
		}
		if hasCircle[name] {
			found.circles++
		}

		isDamaged, inConflict := map[declaration]bool{}, map[declaration]bool{}
		for i := range files {
			for l := range files[i] {
				if firstOther(i, l, name) != "call" {
					continue
				}
				for _, d := range files[i][l][name].declared {
					isDamaged[d] = d.kind == "doubt"
				}
				var bring func(at *level, reached map[int]bool)
				bring = func(at *level, reached map[int]bool) {
					for _, next := range at.included {
						if !reached[next] {
							reached[next] = true
							for _, d := range files[next][0][name].declared {
								inConflict[d] = d.kind == "doubt"
							}
							bring(files[next][0][name], reached)
						}
					}
				}
				bring(files[i][l][name], map[int]bool{})
			}
		}
		used := func(d declaration) bool { return !isDamaged[d] }
		for i := range files {
			for level := range files[i] {
				declared := files[i][level][name].declared
				hasOther := slices.ContainsFunc(declared, func(d declaration) bool { return d.kind != "doubt" })
				isFirst := true
				for _, d := range declared {
					switch {
					case isDamaged[d]:
						want = append(want, fmt.Sprintf("F%d.rpgleinc:%d false", i, d.line))
						found.damaged++
						continue
					case d.kind == "doubt" && isFirst && inConflict[d] && !hasOther:
						want = append(want, fmt.Sprintf("F%d.rpgleinc:%d true", i, d.line))
						found.contextual++
					}
					isFirst = false
				}

				// The meaning of the name.
				var expected *declaration
				if all, _ := visible(i, level, name, used); len(all) > 0 {
					expected = &all[0]
				}
				if expected != nil && expected.kind == "doubt" {
					// Another declaration in its scope makes it a usual constant.
					scope := files[expected.file][0][name].declared
					if slices.Contains(declared, *expected) {
						scope = declared
					}
					if !slices.ContainsFunc(scope, func(d declaration) bool { return d.kind != "doubt" }) && firstOther(i, level, name) == "call" {
						all, _ := visible(i, level, name, func(d declaration) bool { return d.kind != "doubt" })
						expected = &all[0]
						found.replaced++
					}
				}
				from := e.symbols.scopes[i][0]
				if level == 1 {
					from = from.names["Q"].entity.inside
				}
				s, _ := l.find(from, string(name))
				text, wanted := "-", "-"
				if s != nil {
					text = fmt.Sprintf("%s:%d", s.Location.File, s.Location.StartLine)
				}
				if expected != nil {
					wanted = fmt.Sprintf("F%d.rpgleinc:%d", expected.file, expected.line)
				}
				if text != wanted && !(hasCircle[name] && s != nil && s.Kind == model.DeclarationVariable && (expected == nil || expected.kind != "call")) {
					t.Fatalf("%s%c in file %d, level %d: got %s, want %s", project, name, i, level, text, wanted)
				}
			}
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if len(hasCircle) == 0 && !slices.Equal(got, want) {
		t.Fatalf("%sgot %v, want %v", project, got, want)
	}
	// In a circle, more constants are contextual. They stay, so a second one in
	// the same scope is a duplicate.
	for _, place := range want {
		file, _, _ := strings.Cut(place, " ")
		if !isDuplicate[file] && !slices.ContainsFunc(got, func(g string) bool { return strings.HasPrefix(g, file+" ") }) {
			t.Fatalf("%sgot %v, want %v", project, got, want)
		}
	}
	return found
}
