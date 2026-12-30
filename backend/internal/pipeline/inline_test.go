package pipeline

import (
	"fmt"
	"maps"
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

// A program and the same program with parts of it in copybooks must mean the
// same. The text in one file does not use anything that was written for files
// inside of declarations, so it is an independent reference.

// line is a line of a source. Its number is the same in both variants.
type line struct {
	number int
	text   string
}

// variants builds both variants from the same decisions.
type variants struct {
	take   func(n int) int // the next decision, from 0 to n-1
	budget int             // of lines that can still be written

	lines      int // number of the last line
	fields     int // names that are used so far
	names      int
	started    int // files
	files      []*copybook
	isBroken   bool // a structure that cannot contain others does
	isRepeated bool // a file is used again
	isPlain    bool // the program contains nothing that gets a diagnostic

	features map[string]int // how often something was written
}

// copybook is a finished file.
type copybook struct {
	name   string
	inline []line
	split  []line
	isIn   bodyKind
	uses   map[int]bool // numbers of this file and all that it includes
}

type bodyKind int

const (
	inFile      bodyKind = iota // declarations of a program or procedure
	inStructure                 // subfields
	inEnum                      // constants
)

// body is a part of the program that is being written.
type body struct {
	kind          bodyKind
	inline, split []line
	uses          map[int]bool // files in this part
	around        map[int]bool // files in the same scope outside of this part, which cannot be used again
	depth         int          // data structures around it
	canNest       bool
	files         int // copybooks around it
}

func (v *variants) line(b *body, format string, arguments ...any) {
	v.lines++
	v.budget--
	added := line{v.lines, fmt.Sprintf(format, arguments...)}
	v.add(b, []line{added}, []line{added})
}

// add appends lines to a body. Sometimes the first one is joined with the line
// before. Directives and the texts in place of them stay alone.
func (v *variants) add(b *body, inline, split []line) {
	i, j := len(b.inline)-1, len(b.split)-1
	if min(i, j) >= 0 && len(inline) > 0 && len(split) > 0 && b.inline[i] == b.split[j] && inline[0] == split[0] && v.take(6) == 0 {
		b.inline[i].text += " " + inline[0].text
		b.split[j].text = b.inline[i].text
		inline, split = inline[1:], split[1:]
		v.features["joined"]++
	}
	b.inline, b.split = append(b.inline, inline...), append(b.split, split...)
}

func (v *variants) name(prefix string) string {
	v.names++
	return fmt.Sprint(prefix, v.names)
}

// inside writes a part that belongs to the body and stands in the same file.
func (v *variants) inside(b *body, part body, write func(*body)) {
	if part.uses == nil {
		part.uses, part.around = b.uses, b.around
	}
	part.files = b.files
	write(&part)
	v.add(b, part.inline, part.split)
}

// include writes a part of the body into a new file, or uses a finished one.
func (v *variants) include(b *body, write func(*body)) {
	var file *copybook
	if v.take(3) == 0 {
		var fitting []*copybook
		for _, f := range v.files {
			isFree := !slices.ContainsFunc(slices.Collect(maps.Keys(f.uses)), func(n int) bool { return b.uses[n] || b.around[n] })
			if f.isIn == b.kind && isFree && len(f.inline) <= v.budget && b.kind != inFile {
				fitting = append(fitting, f)
			}
		}
		if len(fitting) > 0 {
			file = fitting[v.take(len(fitting))]
			v.features["file used again"]++
			v.isRepeated = true
			if v.isPlain && b.kind == inStructure && !b.canNest {
				return
			}
			if b.kind == inStructure && !b.canNest && slices.ContainsFunc(file.inline, func(l line) bool { return strings.HasPrefix(l.text, "dcl-ds") }) {
				v.isBroken = true
			}
		}
	}
	if file == nil {
		v.started++
		file = &copybook{name: fmt.Sprintf("C%d.rpgleinc", v.started), isIn: b.kind, uses: map[int]bool{v.started: true}}
		around := maps.Clone(b.uses)
		maps.Copy(around, b.around)
		part := body{kind: b.kind, uses: file.uses, around: around, depth: b.depth, canNest: b.canNest, files: b.files + 1}
		write(&part)
		file.inline, file.split = part.inline, part.split
		v.files = append(v.files, file)
		v.features["file"]++
	}
	maps.Copy(b.uses, file.uses)
	v.lines++
	v.budget -= len(file.inline)
	directive := []string{"/copy", "/include"}[v.take(2)]
	b.inline = append(b.inline, file.inline...)
	b.split = append(b.split, line{v.lines, directive + " " + file.name})
}

// write fills a body with statements.
func (v *variants) write(b *body) {
	for range 1 + v.take(4) {
		if v.budget <= 0 {
			return
		}
		if b.files < 5 && v.take(3) == 0 {
			v.include(b, v.write)
			continue
		}
		switch b.kind {
		case inEnum:
			format := []string{"dcl-c K%d const('T%d');", "dcl-c K%d 'T%d';", "K%d 'T%d';"}[v.take(3)]
			v.line(b, format, v.take(6), v.take(6))
		case inStructure:
			if v.take(3) == 0 {
				v.structure(b)
			} else {
				v.fields++
				v.line(b, "f%d char(1) dim(3);", v.fields)
			}
		default:
			v.declaration(b)
		}
	}
}

func (v *variants) declaration(b *body) {
	kind := v.take(3)
	if kind == 1 && v.isPlain {
		kind = 2
	}
	switch kind {
	case 0:
		// Every constant has another name and value.
		v.names++
		v.line(b, "dcl-c K%d const('P%d');", v.names, v.names)
	case 1:
		v.line(b, "dcl-enum %s%s;", v.name("e"), []string{"", " qualified"}[v.take(2)])
		v.inside(b, body{kind: inEnum, uses: map[int]bool{}}, v.write)
		v.line(b, "end-enum;")
		v.features["enumeration"]++
	default:
		v.structure(b)
	}
}

// structure writes a data structure, sometimes with many others around it.
func (v *variants) structure(b *body) {
	if b.kind == inStructure && !b.canNest {
		if v.isPlain || v.take(8) > 0 {
			return
		}
		v.isBroken = true
	}
	levels := 0
	if !v.isPlain && v.take(4) == 0 {
		levels = []int{1, 13, 27, 28, 29, 30}[v.take(6)]
	}
	v.level(b, levels)
}

func (v *variants) level(b *body, levels int) {
	depth, canNest := b.depth+1, b.kind == inStructure || levels > 0 || v.take(2) == 0
	name, uses := v.name("s"), map[int]bool{}
	if v.take(6) == 0 && b.kind == inStructure { // its subfields belong to the structure around it
		name, uses = "*n", nil
		v.features["without a name"]++
	}
	header := "dcl-ds " + name
	if canNest && (b.kind != inStructure || v.take(2) == 0) {
		header += " qualified"
	}
	if v.take(3) == 0 {
		header += fmt.Sprintf(" extname('%s')", v.name("T"))
	}
	if depth == model.MaxNesting+1 {
		v.features["too deep"]++
		if b.files > 0 {
			v.features["too deep in a copybook"]++
		}
	}
	if levels == 0 && v.take(5) == 0 {
		v.line(b, "%s end-ds;", header)
		return
	}
	v.line(b, "%s;", header)
	part := body{kind: inStructure, uses: uses, depth: depth, canNest: canNest}
	switch {
	case levels == 0:
		v.inside(b, part, v.write)
	case v.take(6) == 0:
		v.inside(b, part, func(b *body) { v.include(b, func(b *body) { v.level(b, levels-1) }) })
	default:
		v.inside(b, part, func(b *body) { v.level(b, levels-1) })
	}
	v.line(b, "end-ds;")
}

// program writes both variants of a program that uses its names.
func (v *variants) program() (inline, split []line) {
	b := &body{uses: map[int]bool{}}
	v.isPlain = v.take(4) == 0
	v.line(b, "dcl-s x char(1);")
	use := func(b *body) {
		if v.isPlain {
			return
		}
		for range 1 + v.take(3) {
			if v.take(2) == 0 {
				name := v.name("r")
				v.line(b, "dcl-pr %s extpgm(K%d) end-pr;", name, v.take(v.names+1))
				v.line(b, "%s();", name)
			} else {
				v.line(b, "x = f%d(1);", v.take(v.fields+2))
			}
		}
	}
	for range 1 + v.take(3) {
		v.write(b)
		use(b)
	}
	if v.take(2) == 0 {
		v.line(b, "dcl-proc p;")
		v.inside(b, body{uses: map[int]bool{}}, func(b *body) { v.write(b); use(b) })
		v.line(b, "end-proc;")
	}
	return b.inline, b.split
}

// meaning is what both variants must have in common. Every place is the number
// of a line in variants, so places in different files can be compared.
type meaning struct {
	complete     bool
	dependencies string // without INCLUDES and without their source
	diagnostics  string
	variables    string
	impact       map[string][]string // programs and procedures for every table and program
}

func meaningOf(t *testing.T, files map[string][]line) meaning {
	t.Helper()
	var sources []resolver.Source
	for path, lines := range files {
		var text strings.Builder
		text.WriteString("**FREE\n")
		for _, l := range lines {
			text.WriteString(l.text + "\n")
		}
		file := model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}
		unit := rpgle.Parse(file, text.String())
		sources = append(sources, resolver.Source{File: file, Unit: &unit})
	}
	for i := range 10 { // some of the programs that constants name
		path := fmt.Sprintf("P%d.rpgle", i)
		file := model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}
		unit := rpgle.Parse(file, "**FREE\nreturn;\n")
		sources = append(sources, resolver.Source{File: file, Unit: &unit})
	}
	result, err := resolver.Resolve(sources, resolver.DefaultConfig())
	noError(t, err)
	g, err := graph.Build(graph.Input{Files: result.Files, Programs: result.Programs, Procedures: result.Procedures, Variables: result.Variables, Tables: result.Tables, Columns: result.Columns, Dependencies: result.Dependencies})
	noError(t, err)

	number := func(l model.SourceLocation) int { return files[l.File][l.StartLine-2].number }
	set := func(lines []string) string {
		slices.Sort(lines)
		return strings.Join(slices.Compact(lines), "\n")
	}
	m := meaning{complete: true, impact: map[string][]string{}}
	var dependencies, diagnostics, variables []string
	targets := map[string]bool{}
	for _, d := range result.Dependencies {
		if d.Type != model.DependencyIncludes {
			dependencies = append(dependencies, fmt.Sprint(d.Type, " ", d.Target, " ", d.Resolution, " ", number(d.Evidence)))
			targets[d.Target] = true
		}
	}
	for _, d := range result.Diagnostics {
		m.complete = m.complete && !d.MayHideDependencies
		diagnostics = append(diagnostics, fmt.Sprint(number(*d.Location), " ", d.Code, " ", d.Message))
	}
	for _, v := range result.Variables {
		variables = append(variables, fmt.Sprint(v.Name, " ", v.Kind, " ", number(v.Location)))
	}
	for target := range targets {
		if strings.HasPrefix(target, "program:T") {
			t.Fatalf("a constant of an enumeration is used: %s", target)
		}
		found, err := impact.Analyze(g, result.Diagnostics, target)
		noError(t, err)
		var items []string
		for _, item := range found.Items {
			if !strings.HasPrefix(item.EntityID, "file:") { // the copybooks between
				items = append(items, item.EntityID)
			}
		}
		slices.Sort(items)
		m.impact[target] = items
	}
	m.dependencies, m.diagnostics, m.variables = set(dependencies), set(diagnostics), set(variables)
	return m
}

// checkVariants compares both variants of the program that take describes.
func checkVariants(t *testing.T, take func(n int) int, features map[string]int) {
	t.Helper()
	v := &variants{take: take, budget: 200, features: features}
	inline, split := v.program()
	files := map[string][]line{"APP.rpgle": split}
	for _, f := range v.files {
		files[f.name] = f.split
	}
	want, got := meaningOf(t, map[string][]line{"APP.rpgle": inline}), meaningOf(t, files)
	if v.isBroken { // after such a mistake, the end of the structure is lost only in one file
		features["not allowed"]++
		if got.complete || want.complete {
			t.Fatalf("a structure cannot stand there: complete is %t, in one file %t\n%s", got.complete, want.complete, describeFiles(files))
		}
		return
	}
	for _, r := range []struct{ name, got, want string }{
		{"dependencies", got.dependencies, want.dependencies}, {"diagnostics", got.diagnostics, want.diagnostics},
		{"variables", got.variables, want.variables}, {"complete", fmt.Sprint(got.complete), fmt.Sprint(want.complete)},
	} {
		if r.got != r.want {
			t.Fatalf("other %s: got\n%s\nbut in one file\n%s\n\n%s", r.name, r.got, r.want, describeFiles(files))
		}
	}
	// A copybook has its dependencies only once. If it stands behind the limit in
	// one place and before it in another, both of them are affected.
	isShared := strings.Contains(want.diagnostics, model.NestedTooDeep) && v.isRepeated
	for target, items := range want.impact {
		isMissing := slices.ContainsFunc(items, func(id string) bool { return !slices.Contains(got.impact[target], id) })
		if isMissing || !isShared && len(items) != len(got.impact[target]) {
			t.Fatalf("other impact for %s: got %s, but in one file %s\n\n%s", target, got.impact[target], items, describeFiles(files))
		}
	}
	if want.complete {
		features["complete"]++
	}
	if strings.Contains(want.dependencies, "table:") {
		features["table"]++
	}
	if strings.Contains(want.dependencies, "CALLS") {
		features["call"]++
	}
}

func describeFiles(files map[string][]line) string {
	var names []string
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "%s\n", name)
		for _, l := range files[name] {
			fmt.Fprintf(&b, "  %d\t%s\n", l.number, l.text)
		}
	}
	return b.String()
}

func TestInlineAndIncluded(t *testing.T) {
	const count = 2000
	features := map[string]int{}
	for seed := range uint64(count) {
		random := rand.New(rand.NewPCG(seed, 117))
		t.Run(fmt.Sprint(seed), func(t *testing.T) { checkVariants(t, random.IntN, features) })
	}
	t.Log(features)
	// Otherwise the comparison would not mean much.
	for _, feature := range []string{"file", "file used again", "enumeration", "too deep", "too deep in a copybook", "without a name", "not allowed", "complete", "table", "call", "joined"} {
		if features[feature] < count/50 {
			t.Errorf("only %d programs with %q", features[feature], feature)
		}
	}
}

// The bytes decide what the program contains.
func FuzzInlineAndIncluded(f *testing.F) {
	for seed := range uint64(40) {
		random := rand.New(rand.NewPCG(seed, 0))
		decisions := make([]byte, 200)
		for i := range decisions {
			decisions[i] = byte(random.IntN(256))
		}
		f.Add(decisions)
	}
	f.Fuzz(func(t *testing.T, decisions []byte) {
		take := func(n int) int {
			if len(decisions) == 0 {
				return n - 1 // no more copybooks
			}
			decision := int(decisions[0])
			decisions = decisions[1:]
			return decision % n
		}
		checkVariants(t, take, map[string]int{})
	})
}
