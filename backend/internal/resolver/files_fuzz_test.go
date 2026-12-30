package resolver

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// conditionalBlock has some branches. If it has no /else, it is possible that
// none of them counts.
type conditionalBlock struct {
	branches int
	hasElse  bool
}

// branchPath says which branch of each block around a place contains it.
type branchPath map[int]int

// alwaysCounts reports whether one of the given places counts whenever a
// branch of each block is chosen as given. It tries everything for the others.
func alwaysCounts(blocks []conditionalBlock, places []branchPath, chosen branchPath) bool {
	unknown := -1
	for _, place := range places {
		isPossible, missing := true, -1
		for block, branch := range place {
			if choice, isChosen := chosen[block]; !isChosen {
				missing = block
			} else if choice != branch {
				isPossible = false
			}
		}
		if isPossible && missing < 0 {
			return true
		}
		if isPossible {
			unknown = missing
		}
	}
	if unknown < 0 {
		return false
	}
	first := 0
	if !blocks[unknown].hasElse {
		first = -1 // none of them
	}
	for branch := first; branch < blocks[unknown].branches; branch++ {
		next := maps.Clone(chosen)
		next[unknown] = branch
		if !alwaysCounts(blocks, places, next) {
			return false
		}
	}
	return true
}

// FuzzNativeFiles writes programs with files of all devices, in many layouts
// and with damaged and repeated declarations, and compares the tables with
// those of a simple version. It knows only which declaration of a name comes
// first in a scope, and looks through all uses of tables for each of them. For
// files in conditional branches it tries all ways in which one branch of each
// block can count, or none if there is no /else.
func FuzzNativeFiles(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 2, 0, 0, 0})
	f.Add([]byte{1, 0, 0, 0, 1, 0, 2, 1, 1, 0, 0, 3, 0, 3, 2, 0, 0, 0, 4, 0, 1, 5, 1, 2, 0, 0, 2, 2, 1, 1})
	f.Add([]byte{0, 11, 1, 9, 1, 3, 0, 0, 0, 0, 0, 1, 10, 0, 1, 3, 0, 0, 0, 1, 1, 11, 0, 0, 3, 0, 0, 0, 2, 2})
	f.Add([]byte("/if /else /endif: conditions and files, 9:;<=>?@ABCDEFGH"))
	f.Add([]byte("some files, procedures, statements and copybooks"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650 0101020305081321"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) <= 300 {
			checkNativeFiles(t, program, []string{"A", "b", "a", "B"}, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11})
		}
	})
}

// These programs contain only directives and one file. Otherwise hardly any of them
// would declare a file in all branches of a block.
func TestNativeFilesOfRandomPrograms(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	inEveryBranch := 0
	for range 15000 {
		program := make([]byte, 60+random.IntN(100))
		for i := range program {
			program[i] = byte(random.IntN(256))
		}
		inEveryBranch += checkNativeFiles(t, program, []string{"A", "a"}, []int{3, 3, 3, 9, 10, 10, 11})
	}
	if inEveryBranch < 50 {
		t.Errorf("only %d files were declared in every branch of a block before", inEveryBranch)
	}
}

// checkNativeFiles makes a program of the given files and kinds of statements. It
// returns
// the number of files that are duplicates only because all branches of a block
// declare them.
func checkNativeFiles(t *testing.T, program []byte, files []string, kinds []int) (inEveryBranch int) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	const everyBranch = ", in every branch" // instead of one line
	type use struct {
		source, place string
		evidence      string // type and last line
		table         string // "T" or "L.T"
	}
	var uses []use
	var want []string
	report := func(place string, codes ...model.DiagnosticCode) {
		for _, code := range codes {
			want = append(want, place+" "+string(code))
		}
	}
	constants := map[string]string{"one": "T", "two": "L.T", "none": ""} // of the copybook; "gone" is not declared
	texts := [2]string{"/copy b.rpgleinc\n", "dcl-c one 'T';\ndcl-c two 'L/T';\ndcl-c none '';\ndcl-s field char(9);"}
	for i, name := range []string{"a.rpgle", "b.rpgleinc"} {
		text := &texts[i]
		file := []string{"program:A", "file:b.rpgleinc"}[i]
		owner, isUsed := file, true
		procedures, taken, names := map[string]bool{}, map[string][]branchPath{}, map[string]bool{}

		// If the directives do not fit together, every part between two of
		// them is a block that nothing is known about.
		isBroken := take(4) == 0
		var blocks []conditionalBlock
		path := branchPath{}
		var open []int // the blocks around the current place
		enter := func(block, branch int) {
			path = maps.Clone(path)
			path[block] = branch
		}
		if isBroken {
			blocks = append(blocks, conditionalBlock{}) // also in front of the first directive
			enter(0, 0)
		}
		directives, firstDirective := 0, ""
		direct := func(word string) {
			if firstDirective == "" {
				firstDirective = fmt.Sprintf("%s:%d", name, strings.Count(*text, "\n")+3)
			}
			directives++
			*text += "\n/" + word + "\n"
			switch {
			case isBroken:
				path = branchPath{len(blocks): 0}
				blocks = append(blocks, conditionalBlock{})
			case word == "endif":
				path = maps.Clone(path)
				delete(path, open[len(open)-1])
				open = open[:len(open)-1]
			case word[0] == 'i':
				open = append(open, len(blocks))
				enter(len(blocks), 0)
				blocks = append(blocks, conditionalBlock{branches: 1})
			default:
				block := open[len(open)-1]
				enter(block, blocks[block].branches)
				blocks[block].branches++
				blocks[block].hasElse = word == "else"
			}
		}
		for range 1 + take(12) {
			if take(5) != 0 { // otherwise in the same line
				*text += "\n"
			}
			place := func() string { return fmt.Sprintf("%s:%d", name, strings.Count(*text, "\n")+2) }
			switch kinds[take(len(kinds))] {
			case 0: // a procedure, which can be a duplicate
				if owner != file {
					*text += "end-proc; "
				}
				procedure := []string{"P", "Q"}[take(2)]
				if owner, isUsed = "procedure:A."+procedure, !procedures[procedure]; i == 1 {
					owner = "procedure:@b.rpgleinc:" + procedure
				}
				if !isUsed {
					report(place(), model.DiagnosticDuplicateDeclaration)
				}
				procedures[procedure] = true
				taken, names = map[string][]branchPath{}, map[string]bool{}
				*text += "dcl-proc " + procedure + ";"
			case 1: // SQL
				table := []string{"T", "L.T", "A"}[take(3)]
				if isUsed && i == 0 { // a copybook with other statements would be code, too, but this keeps it simple
					uses = append(uses, use{owner, place(), "DELETES", table})
					*text += "exec sql delete from " + table + ";"
				}
			case 2: // something else with the name of a file
				if name := []string{"A", "B"}[take(2)]; !names[name] {
					names[name] = true
					*text += "dcl-ds " + name + " qualified; x ind; end-ds;"
				}
			case 9:
				direct("if defined(X)")
			case 10: // another branch or a new block
				word := []string{"elseif defined(Y)", "else"}[take(2)]
				if !isBroken && (len(open) == 0 || blocks[open[len(open)-1]].hasElse) {
					word = "if defined(Z)"
				}
				direct(word)
			case 11:
				if isBroken || len(open) > 0 {
					direct("endif")
				}
			default:
				at := place()
				between := []string{" ", "\n", " // dcl-f A;\n\n  "}[take(3)]
				declared := files[take(len(files))]
				*text += "dcl-f" + between + declared
				declared = strings.ToUpper(declared)
				isProgramDescribed, hasTable := false, true
				var codes []model.DiagnosticCode
				switch take(9) {
				case 0:
					*text += between + "workstn"
					hasTable = false
				case 1:
					*text += between + "printer(132)"
					hasTable = false
				case 2:
					*text += between + "disk template"
					hasTable = false
					codes = append(codes, model.DiagnosticUnsupportedSyntax)
				case 3:
					// Nothing else in several lines, because a wrong word can start another statement.
					*text += " extfile('T') wrong;"
					report(at, model.DiagnosticSyntaxError)
					continue
				case 4, 5:
					*text += between + "disk(80)"
					isProgramDescribed = true
				case 6:
					*text += " usage(*input)"
				}
				tables := [2]string{declared, declared} // when it is compiled and run
				symbols := [2]string{}
				for n, keyword := range []string{"extdesc", "extfile"} {
					switch chosen := take(8); chosen {
					case 0, 1:
						tables[n] = []string{"T", "L.T"}[chosen]
						*text += between + keyword + "('" + strings.ReplaceAll(tables[n], ".", "/") + "')"
					case 2, 3, 4, 5, 6:
						symbols[n] = []string{"one", "two", "none", "field", "gone"}[chosen-2]
						*text += " " + keyword + "(" + symbols[n] + ")"
					}
				}
				*text += ";"
				if hasTable {
					codes = append(codes, model.DiagnosticUnsupportedNativeIO)
				}
				report(at, codes...)
				isDuplicate := alwaysCounts(blocks, taken[declared], path)
				if isUsed && isDuplicate {
					if slices.ContainsFunc(taken[declared], func(place branchPath) bool { return alwaysCounts(blocks, []branchPath{place}, path) }) {
						report(at, model.DiagnosticDuplicateDeclaration)
					} else {
						report(at, model.DiagnosticDuplicateDeclaration+everyBranch)
						inEveryBranch++
					}
				}
				counts := isUsed && !isDuplicate && hasTable
				if !isDuplicate {
					taken[declared] = append(taken[declared], path)
				}
				for n := range tables {
					if !counts || n == 0 && isProgramDescribed {
						continue
					}
					if symbols[n] != "" {
						value, isConstant := constants[symbols[n]]
						tables[n] = value
						switch {
						case symbols[n] == "field":
							report(at, model.DiagnosticDynamicFile)
						case !isConstant:
							report(at, model.DiagnosticUnknownSymbol)
						case value == "":
							report(at, model.DiagnosticUnsupportedSyntax)
						}
					}
					if tables[n] != "" {
						uses = append(uses, use{owner, at, "REFERENCES to " + place(), tables[n]})
					}
				}
			}
		}
		if owner != file {
			*text += "\nend-proc;"
		}
		for len(open) > 0 {
			direct("endif")
		}
		if isBroken { // one more than there can be
			for range directives + 1 {
				direct("endif")
			}
		}
		if firstDirective != "" {
			report(firstDirective, model.DiagnosticConditionalCompilation)
		}
	}

	resolutions := map[string]model.Resolution{} // an exact use in the same line comes first
	for _, u := range uses {
		targets := map[string]bool{}
		for _, other := range uses {
			if other.table == u.table || other.table == "L."+u.table {
				targets[other.table] = true
			}
		}
		resolution := model.ResolutionExact
		if len(targets) > 1 {
			resolution = model.ResolutionAmbiguous
			report(u.place, model.DiagnosticAmbiguousReference)
		}
		for table := range targets {
			want = append(want, "table:"+table)
			if key := fmt.Sprintf("%s %s %s table:%s", u.place, u.source, u.evidence, table); resolutions[key] != model.ResolutionExact {
				resolutions[key] = resolution
			}
		}
	}
	for key, resolution := range resolutions {
		want = append(want, key+" "+string(resolution))
	}
	var got []string
	result, err := Resolve([]Source{source("a.rpgle", texts[0]), source("b.rpgleinc", texts[1])}, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range result.Dependencies {
		evidence := string(d.Type)
		switch d.Type {
		case model.DependencyIncludes:
			continue
		case model.DependencyReferences:
			evidence += fmt.Sprintf(" to %s:%d", d.Evidence.File, d.Evidence.EndLine)
		}
		got = append(got, fmt.Sprintf("%s:%d %s %s %s %s", d.Evidence.File, d.Evidence.StartLine, d.Source, evidence, d.Target, d.Resolution))
	}
	for _, d := range result.Diagnostics {
		code := d.Code
		if strings.Contains(d.Message, "in every branch") {
			code += everyBranch
		}
		got = append(got, fmt.Sprintf("%s:%d %s", d.Location.File, d.Location.StartLine, code))
	}
	for _, table := range result.Tables {
		got = append(got, table.ID)
	}
	for _, list := range []*[]string{&got, &want} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("a.rpgle\n%s\nb.rpgleinc\n%s\ngot\n%s\nwant\n%s", texts[0], texts[1], strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return inEveryBranch
}
