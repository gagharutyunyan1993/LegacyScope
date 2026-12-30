package pipeline

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/impact"
	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
)

// FuzzNewConsumer adds a program to a project. It includes the same copybooks
// and has a prototype with the name of a constant in them that can also be a
// call. That must not change anything for the programs that were there before.
func FuzzNewConsumer(f *testing.F) {
	f.Add([]byte{0, 4, 1, 0, 3, 0, 0, 5, 1, 2})
	f.Add([]byte("programs, copybooks and constants"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) <= 200 {
			checkNewConsumer(t, program)
		}
	})
}

func TestNewConsumerOfRandomProjects(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	conflicts := 0
	for range 1500 {
		program := make([]byte, 20+random.IntN(60))
		for i := range program {
			program[i] = byte(random.IntN(256))
		}
		if checkNewConsumer(t, program) {
			conflicts++
		}
	}
	if conflicts < 300 {
		t.Errorf("only %d of the new programs had a conflict", conflicts)
	}
}

func checkNewConsumer(t *testing.T, program []byte) (hasConflict bool) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	copybooks := []string{"C1.rpgleinc", "C2.rpgleinc", "C3.rpgleinc"}
	files := map[string]string{"REAL.rpgle": "", "TARGET.rpgle": "", "T.rpgle": "dcl-proc work export;\nend-proc;"}
	number := 0
	for _, path := range append([]string{"APP.rpgle", "APP2.rpgle"}, copybooks...) {
		var text strings.Builder
		inProcedure := false
		for range 1 + take(8) {
			number++ // no name is declared twice
			name := []string{"K", "L"}[take(3)/2]
			switch what := take(12); what {
			case 0, 1, 2:
				fmt.Fprintf(&text, "/copy %s\n", copybooks[take(len(copybooks))])
			case 3, 4:
				fmt.Fprintf(&text, "dcl-c\n%s ('REAL');\n", name)
			case 5:
				fmt.Fprintf(&text, "dcl-c %s 'TARGET';\n", name)
			case 6:
				fmt.Fprintf(&text, "dcl-pr %s extpgm('TARGET') end-pr;\n", name)
			case 7:
				fmt.Fprintf(&text, "dcl-pr run%d %s(%s) end-pr;\nrun%[1]d();\n", number, []string{"extpgm", "extproc"}[take(2)], name)
			case 8:
				fmt.Fprintf(&text, "dcl-f file%d disk %s(%s);\n", number, []string{"extfile", "extdesc"}[take(2)], name)
			case 9:
				fmt.Fprintf(&text, "dcl-ds row%d extname(%s) end-ds;\n", number, name)
			case 10:
				fmt.Fprintf(&text, "%s(1);\n", name)
			default:
				if inProcedure {
					text.WriteString("end-proc;\n")
				} else {
					fmt.Fprintf(&text, "dcl-proc proc%d%s;\n", number, []string{"", " export"}[take(2)])
				}
				inProcedure = !inProcedure
			}
		}
		if inProcedure {
			text.WriteString("end-proc;\n")
		}
		files[path] = text.String()
	}
	added := ""
	for _, i := range [][]int{{0}, {1}, {2}, {0, 1}, {2, 0}, {0, 1, 2}}[take(6)] {
		added += "/copy " + copybooks[i] + "\n"
	}
	added += "dcl-pr K extpgm('REAL') end-pr;\nK();\n"
	if take(2) == 0 {
		added = "dcl-proc consumer;\n" + added + "end-proc;\n"
	}

	resolve := func(first int, files map[string]string) (*resolver.ResolvedProject, string) {
		var sources []resolver.Source
		text := ""
		for path, code := range files {
			unit := rpgle.Parse(model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}, "**FREE\n"+code)
			sources = append(sources, resolver.Source{File: model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}, Unit: &unit})
			text += path + "\n**FREE\n" + code + "\n"
		}
		slices.SortFunc(sources, func(a, b resolver.Source) int { return strings.Compare(a.File.Path, b.File.Path) })
		sources = append(sources[first:], sources[:first]...)
		result, err := resolver.Resolve(sources, resolver.DefaultConfig())
		noError(t, err)
		return result, text
	}
	before, _ := resolve(take(len(files)), files)
	files["B.rpgle"] = added
	after, text := resolve(take(len(files)), files)

	old, now := withoutB(t, before, nil), withoutB(t, after, before)
	if !slices.Equal(old, now) {
		t.Fatalf("%s\ngot\n%s\nwant\n%s", text, strings.Join(now, "\n"), strings.Join(old, "\n"))
	}
	return slices.ContainsFunc(after.Diagnostics, func(d model.Diagnostic) bool { return strings.Contains(d.Message, "includes this file") })
}

// withoutB describes everything in a project without its numbers. With an
// earlier version of the project, what belongs to the program B or is reported
// about copybooks because of it is left out.
func withoutB(t *testing.T, p, earlier *resolver.ResolvedProject) (lines []string) {
	t.Helper()
	add := func(format string, values ...any) { lines = append(lines, fmt.Sprintf(format, values...)) }
	isNew := func(id string) bool {
		return earlier != nil && (id == "program:B" || strings.HasPrefix(id, "procedure:B.") || strings.Contains(id, "B.rpgle"))
	}
	targets := []string{}
	for _, e := range p.Programs {
		if !isNew(e.ID) {
			add("%s %t", e.ID, e.External)
			targets = append(targets, e.ID)
		}
	}
	for _, e := range p.Procedures {
		if !isNew(e.ID) {
			name := "-"
			if e.ExternalName != nil {
				name = *e.ExternalName
			}
			add("%s %s %v", e.ID, name, e.Location)
			targets = append(targets, e.ID)
		}
	}
	for _, e := range p.Variables {
		add("%s %s %s %v", e.ID, e.Kind, e.OwnerID, e.Location)
	}
	for _, e := range p.Tables {
		add("%s", e.ID)
		targets = append(targets, e.ID)
	}
	describe := func(d model.Dependency) string {
		return fmt.Sprintf("%s %s %s %s %v", d.Source, d.Type, d.Target, d.Resolution, d.Evidence)
	}
	dependencies := map[string]string{}
	for _, d := range p.Dependencies {
		dependencies[d.ID] = describe(d)
		if !isNew(d.Source) {
			add("%s", describe(d))
		}
	}
	for _, d := range p.Diagnostics {
		if strings.Contains(d.Message, "includes this file") || d.Location.File == "B.rpgle" {
			continue // about the whole project, or about the new program
		}
		add("%s %v %s", d.Code, *d.Location, d.Message)
	}
	g, err := graph.Build(graph.Input{Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables, Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies})
	noError(t, err)
	for _, target := range targets {
		result, err := impact.Analyze(g, p.Diagnostics, target)
		noError(t, err)
		for _, item := range result.Items {
			if isNew(item.EntityID) {
				continue
			}
			path := ""
			for _, id := range item.Path {
				path += " / " + dependencies[id]
			}
			add("impact of %s: %s %d%s", target, item.EntityID, item.Distance, path)
		}
	}
	slices.Sort(lines)
	return lines
}
