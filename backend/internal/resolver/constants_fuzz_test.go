package resolver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// FuzzAmbiguousConstants writes a program with copybooks, and then adds a
// damaged "dcl-c" with a line that can be a constant or a call. No dependency
// may appear or disappear. Only if the line has the name of a constant that
// contains the name of a program, this one can be hidden, but never without a
// diagnostic that says so.
func FuzzAmbiguousConstants(f *testing.F) {
	f.Add([]byte{0, 0, 0, 4, 1, 0, 2, 0, 0, 1, 1, 0, 3, 0, 0, 0})
	f.Add([]byte("programs with copybooks, prototypes and arrays"))
	f.Add([]byte("procedures; calls; constants and more copybooks 0123456789"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650 0101020305081321"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 300 {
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
		addedFile, addedLine := take(4), take(16)
		addedName := []string{"a", "B", "c", "K"}[take(4)]
		added := "dcl-c" + []string{"", " // (a);"}[take(2)] + "\n" + addedName +
			[]string{" (1)", " ('T')", " (1:2)", " (a(1))", " (%size(b : *all))", "(1)", " (b) + 1", " ((1) + (2))"}[take(8)] + ";"

		files := [4][]string{} // the lines
		paths := [4]string{"P.rpgle", "C1.rpgleinc", "C2.rpgleinc", "Q.rpgle"}
		for i := range files {
			inProcedure := false
			for range take(12) {
				name := []string{"A", "b", "C"}[take(3)]
				line := ""
				switch take(9) {
				case 0, 1:
					line = "/copy " + paths[1+take(2)]
				case 2:
					line = fmt.Sprintf("dcl-pr %s extpgm('R%d') end-pr;", name, take(4))
				case 3:
					line = "dcl-pr " + name + " extpgm(K) end-pr;"
				case 4:
					line = "dcl-s " + name + " ind dim(3);"
				case 5:
					line = fmt.Sprintf("dcl-c K 'S%d';", take(4))
				case 6:
					line = map[bool]string{false: "dcl-proc " + name + ";", true: "end-proc;"}[inProcedure]
					inProcedure = !inProcedure
				default:
					line = []string{name + "(3:4);", "x = " + name + "(1);", name + "();"}[take(3)]
				}
				files[i] = append(files[i], line)
			}
			if inProcedure {
				files[i] = append(files[i], "end-proc;")
			}
		}
		addedLine = min(addedLine, len(files[addedFile]))

		// resolved returns the dependencies, with the lines of the text
		// without the addition, and whether the result can be incomplete.
		resolved := func(isAdded bool) (dependencies []string, isIncomplete bool, text string) {
			var sources []Source
			for i, lines := range files {
				if isAdded && i == addedFile {
					lines = slices.Insert(slices.Clone(lines), addedLine, added)
				}
				code := strings.Join(lines, "\n")
				text += paths[i] + "\n" + code + "\n"
				sources = append(sources, source(paths[i], code))
			}
			p, err := Resolve(sources, DefaultConfig())
			if err != nil {
				t.Fatalf("%s\n%v", text, err)
			}
			for _, d := range p.Dependencies {
				line := d.Evidence.StartLine
				if isAdded && d.Evidence.File == paths[addedFile] && line > addedLine+2 {
					line -= 2
				}
				dependencies = append(dependencies, fmt.Sprintf("%s %s %s %s:%d %s", d.Source, d.Type, d.Target, d.Evidence.File, line, d.Resolution))
			}
			slices.Sort(dependencies)
			return dependencies, slices.ContainsFunc(p.Diagnostics, func(d model.Diagnostic) bool { return d.MayHideDependencies }), text
		}
		before, _, _ := resolved(false)
		after, isIncomplete, text := resolved(true)
		if slices.Equal(before, after) || addedName == "K" && isIncomplete {
			return
		}
		t.Fatalf("%s\ngot\n%s\nwant\n%s", text, strings.Join(after, "\n"), strings.Join(before, "\n"))
	})
}
