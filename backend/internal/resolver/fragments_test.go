package resolver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// describeReadings writes the places of each file and its diagnostics.
func describeReadings(t *testing.T, sources ...Source) string {
	t.Helper()
	result := resolve(t, sources)
	var lines []string
	for i, reading := range result.Readings {
		if i > 0 && result.Readings[i-1].File == reading.File {
			lines[len(lines)-1] += " " + string(reading.Place)
		} else {
			lines = append(lines, result.Files[reading.File].Path+": "+string(reading.Place))
		}
		if reading.Depth > 0 {
			lines[len(lines)-1] += fmt.Sprint(" ", reading.Depth)
		}
		if (reading.Depth > 0) != (reading.Place == model.PlaceQualified) {
			t.Errorf("%s has the depth %d at %s", result.Files[reading.File].Path, reading.Depth, reading.Place)
		}
		if want := result.Files[reading.File].Unit; want == nil && reading.Unit != nil || want != nil && reading.Unit != want.At(reading.Place) {
			t.Errorf("%s has the wrong meaning at %s", result.Files[reading.File].Path, reading.Place)
		}
	}
	for _, include := range result.Includes {
		if from, to := result.Readings[include.Reading], result.Readings[include.Included]; from.File != include.File || to.File != include.Target {
			t.Errorf("wrong readings in %+v", include)
		}
	}
	for _, d := range result.Diagnostics {
		place := strings.TrimPrefix(d.FileID, "file:")
		if d.Location != nil {
			place += fmt.Sprintf(":%d", d.Location.StartLine)
		}
		lines = append(lines, place+" "+string(d.Code))
	}
	return strings.Join(lines, "\n")
}

func TestReadings(t *testing.T) {
	const inStructure, qualified, inInterface, inPrototype, inEnumeration = "dcl-ds s;\n/copy c.rpgleinc\nend-ds;", "dcl-ds q qualified;\n/copy c.rpgleinc\nend-ds;", "dcl-pi *n;\n/copy c.rpgleinc\nend-pi;", "dcl-pr r;\n/copy c.rpgleinc\nend-pr;", "dcl-enum e;\n/copy c.rpgleinc\nend-enum;"
	copybook := source("c.rpgleinc", "code char(10);")
	for _, tt := range []struct {
		name    string
		sources []Source
		want    string
	}{
		{"not included", []Source{copybook}, "c.rpgleinc: CODE"},
		{"everywhere", []Source{source("a.rpgle", strings.Join([]string{inEnumeration, inPrototype, inInterface, qualified, inStructure, "/copy c.rpgleinc"}, "\n")), copybook},
			"a.rpgle: CODE\nc.rpgleinc: CODE STRUCTURE QUALIFIED 1 INTERFACE PROTOTYPE ENUMERATION\na.rpgle:2 UNSUPPORTED_SYNTAX"},
		{"passed on", []Source{source("a.rpgle", qualified), source("c.rpgleinc", "/copy d.rpgleinc"), source("d.rpgleinc", "code char(1);\n/copy e.rpgleinc"), source("e.rpgleinc", "name char(5);")},
			"a.rpgle: CODE\nc.rpgleinc: QUALIFIED 1\nd.rpgleinc: QUALIFIED 1\ne.rpgleinc: QUALIFIED 1"},
		{"not passed on by a procedure", []Source{source("a.rpgle", inStructure), source("c.rpgleinc", "dcl-proc p;\n/copy d.rpgleinc\nend-proc;"), source("d.rpgleinc", "dcl-s x ind;")},
			"a.rpgle: CODE\nc.rpgleinc: STRUCTURE\nd.rpgleinc: CODE\na.rpgle:3 SYNTAX_ERROR"},
		{"cycle", []Source{source("a.rpgle", inStructure), source("c.rpgleinc", "code char(10);\n/copy d.rpgleinc"), source("d.rpgleinc", "/copy c.rpgleinc")},
			"a.rpgle: CODE\nc.rpgleinc: STRUCTURE\nd.rpgleinc: STRUCTURE\nc.rpgleinc:3 CIRCULAR_INCLUDE"},
		{"cycle without a beginning", []Source{source("c.rpgleinc", "dcl-ds s;\n/copy d.rpgleinc\nend-ds;"), source("d.rpgleinc", "/copy c.rpgleinc")},
			"c.rpgleinc: CODE STRUCTURE QUALIFIED 1\nd.rpgleinc: CODE STRUCTURE QUALIFIED 1\nc.rpgleinc:2 UNSUPPORTED_SYNTAX\nc.rpgleinc:3 CIRCULAR_INCLUDE\nd.rpgleinc:2 SYNTAX_ERROR"},
		{"the smallest depth counts", []Source{source("a.rpgle", "dcl-ds a qualified;\ndcl-ds b;\n/copy c.rpgleinc\nend-ds;\n/copy d.rpgleinc\nend-ds;"), source("c.rpgleinc", "dcl-ds c;\n/copy d.rpgleinc\nend-ds;"), source("d.rpgleinc", "id int(10);")},
			"a.rpgle: CODE\nc.rpgleinc: QUALIFIED 2\nd.rpgleinc: QUALIFIED 1"},
		{"a procedure begins again", []Source{source("a.rpgle", qualified), source("c.rpgleinc", "dcl-proc p;\ndcl-ds a qualified;\ndcl-ds b;\n/copy d.rpgleinc\nend-ds;\nend-ds;\nend-proc;"), source("d.rpgleinc", "id int(10);")},
			"a.rpgle: CODE\nc.rpgleinc: QUALIFIED 1\nd.rpgleinc: QUALIFIED 2\na.rpgle:3 SYNTAX_ERROR"},
		{"a procedure without a name begins again", []Source{source("a.rpgle", qualified), source("c.rpgleinc", "dcl-proc ?;\ndcl-ds a qualified;\ndcl-ds b;\n/copy d.rpgleinc\nend-ds;\nend-ds;\nend-proc;"), source("d.rpgleinc", "id int(10);")},
			"a.rpgle: CODE\nc.rpgleinc: QUALIFIED 1\nd.rpgleinc: QUALIFIED 2\nc.rpgleinc:2 SYNTAX_ERROR"},
		{"file without a result", []Source{source("a.rpgle", inStructure), failed("c.rpgleinc")}, "a.rpgle: CODE\nc.rpgleinc: STRUCTURE\nc.rpgleinc INVALID_ENCODING"},
		{"one problem at two places", []Source{source("a.rpgle", inStructure+"\n"+inInterface), source("c.rpgleinc", "code char(10;\nname *status;")},
			"a.rpgle: CODE\nc.rpgleinc: STRUCTURE INTERFACE\nc.rpgleinc:2 SYNTAX_ERROR\nc.rpgleinc:3 SYNTAX_ERROR"},
		// The directive in b.rpgleinc is read twice, but it is only one.
		{"one problem for each directive", []Source{source("a.rpgle", "/copy b.rpgleinc\ndcl-ds s;\n/copy b.rpgleinc\nend-ds;"), source("b.rpgleinc", inInterface), source("c.rpgleinc", "dcl-s x ind;")},
			"a.rpgle: CODE\nb.rpgleinc: CODE STRUCTURE\nc.rpgleinc: INTERFACE\na.rpgle:4 SYNTAX_ERROR\nb.rpgleinc:3 SYNTAX_ERROR"},
	} {
		if got := describeReadings(t, tt.sources...); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
}

func TestMessageForWrongPlace(t *testing.T) {
	result := resolve(t, []Source{source("a.rpgle", "dcl-ds s;\n/copy c.rpgleinc\nend-ds;"), source("c.rpgleinc", "// comment\ndcl-s x ind;")})
	const want = `"c.rpgleinc" is included inside another declaration, but the statement in its line 3 cannot stand there.`
	if len(result.Diagnostics) != 1 || result.Diagnostics[0].Message != want || !result.Diagnostics[0].MayHideDependencies {
		t.Errorf("got %+v", result.Diagnostics)
	}
}

// A file is only one source of entities, however many places it has.
func TestEntitiesOfFragments(t *testing.T) {
	fields := source("c.rpgleinc", "code char(10);\ndcl-ds inner;\n  id int(10);\nend-ds;")
	const entities = `
program:A A file:a.rpgle
variable:@c.rpgleinc:CODE CODE file:c.rpgleinc %s char(10) @2`
	const inner = `
variable:@c.rpgleinc:INNER INNER file:c.rpgleinc DATA_STRUCTURE - @3
variable:@c.rpgleinc:INNER.ID ID variable:@c.rpgleinc:INNER SUBFIELD int(10) @4`
	const structure = "\nvariable:A.S S program:A DATA_STRUCTURE - @2"
	for name, tt := range map[string]struct{ program, want string }{
		"structure":              {"dcl-ds s;\n/copy c.rpgleinc\nend-ds;", fmt.Sprintf(entities, "SUBFIELD") + inner},
		"two kinds of structure": {"dcl-ds s;\n/copy c.rpgleinc\nend-ds;\ndcl-ds *n qualified;\n/copy c.rpgleinc\nend-ds;", fmt.Sprintf(entities, "SUBFIELD") + inner},
		"interface":              {"dcl-pi *n;\n/copy c.rpgleinc\nend-pi;", fmt.Sprintf(entities, "PARAMETER") + inner},
		"prototype":              {"dcl-pr p;\n/copy c.rpgleinc\nend-pr;", "\nprogram:A A file:a.rpgle"},
	} {
		want := strings.TrimSpace(tt.want)
		if strings.Contains(tt.program, "dcl-ds s") {
			want = strings.Replace(want, "a.rpgle\n", "a.rpgle"+structure+"\n", 1)
		}
		t.Run(name, func(t *testing.T) { checkEntities(t, want, source("a.rpgle", tt.program), fields) })
	}
}

// The parser gives a result for each place, so they can contradict each other.
func TestInvalidMeanings(t *testing.T) {
	for name, change := range map[string]func(unit *model.ParsedUnit){
		"other file":                     func(u *model.ParsedUnit) { u.AsSubfields.Path = "b.rpgleinc" },
		"other diagnostic":               func(u *model.ParsedUnit) { u.AsParameters.Diagnostics[0].FileID = "" },
		"include is missing":             func(u *model.ParsedUnit) { u.AsConstants.References = u.AsConstants.References[:1] },
		"additional include":             func(u *model.ParsedUnit) { u.References = slices.Delete(u.References, 1, 3) },
		"include elsewhere":              func(u *model.ParsedUnit) { u.AsSubfields.References[1].Location.EndLine++ },
		"include of others":              func(u *model.ParsedUnit) { u.AsSubfields.References[1].PathPatterns = nil },
		"statement in no line":           func(u *model.ParsedUnit) { u.Outside = &model.SourceLocation{File: "a.rpgleinc"} },
		"negative depth of a directive":  func(u *model.ParsedUnit) { u.References[0].Depth = -1 },
		"too large depth of a directive": func(u *model.ParsedUnit) { u.AsSubfields.References[1].Depth = 32 },
		"structure without a depth": func(u *model.ParsedUnit) {
			u.AsSubfields.Structures = []model.Structure{{Location: u.References[0].Location}}
		},
		"structure that is too deep": func(u *model.ParsedUnit) {
			u.Structures = []model.Structure{{Location: u.References[0].Location, Depth: 32}}
		},
		"structure in no line":   func(u *model.ParsedUnit) { u.Structures = []model.Structure{{Depth: 1}} },
		"structure in elsewhere": func(u *model.ParsedUnit) { u.AsSubfields.Nested = &model.SourceLocation{StartLine: 1, EndLine: 1} },
		"statement in elsewhere": func(u *model.ParsedUnit) { u.AsSubfields.Outside = &model.SourceLocation{StartLine: 1, EndLine: 1} },
	} {
		unit := source("a.rpgleinc", "/copy x\ncode char(10);\n/copy y\nname char(5;")
		change(unit.Unit)
		if result, err := ResolveIncludes([]Source{unit}); err == nil || result != nil || !strings.Contains(err.Error(), "a.rpgleinc") {
			t.Errorf("%s: got %+v and error %v", name, result, err)
		}
	}
	for name, change := range map[string]func(unit *model.ParsedUnit){
		"declaration":                 func(u *model.ParsedUnit) { u.Declarations[0].Owner = 5 },
		"no place":                    func(u *model.ParsedUnit) { u.References[0].Place = "" },
		"unknown place":               func(u *model.ParsedUnit) { u.References[0].Place = "OTHER" },
		"structure of a file":         func(u *model.ParsedUnit) { u.References[0].Declaration = 1 },
		"unknown and in no structure": func(u *model.ParsedUnit) { u.References[0].UnknownStructure = true },
		"include as declaration":      func(u *model.ParsedUnit) { u.References[0].IsDeclaration = true },
	} {
		files, err := ResolveIncludes([]Source{source("a.rpgle", "dcl-ds s;\n/copy c.rpgleinc\nend-ds;"), source("c.rpgleinc", "dcl-ds inner end-ds;\n/copy d.rpgleinc\ncode char(5);")})
		if err != nil {
			t.Fatal(err)
		}
		change(files.Readings[1].Unit)
		if entities, err := BuildEntities(files); err == nil || entities != nil || !strings.Contains(err.Error(), "c.rpgleinc") {
			t.Errorf("%s: got %v and error %v", name, entities, err)
		}
	}
	call := source("a.rpgle", "a();")
	call.Unit.References[0].Place = model.PlaceCode
	files, _ := ResolveIncludes([]Source{call})
	if _, err := BuildEntities(files); err == nil {
		t.Error("a call with a place is accepted")
	}
}

// The limit for nested data structures counts those of all files together. What
// is behind it leaves nothing but one diagnostic, wherever else it is included.
func TestStructuresThatAreTooDeep(t *testing.T) {
	const fields = `dcl-ds a extname(%x(1));
  x char(1);
  p pointer(*proc) inz(%paddr(y));
end-ds;
dcl-ds *n extname('B');
  dcl-ds c extname('C') end-ds;
  y char(1);
end-ds;
dcl-ds d likeds(e); dcl-ds f likeds(e);
dcl-proc q;
  dcl-ds g extname('G');
    z char(1);
  end-ds;
end-proc;
p pointer(*proc) inz(%paddr(z));
last char(1);`
	around := func(count int) string {
		return strings.Repeat("dcl-ds s qualified;\n", count) + "/copy c.rpgleinc\n" + strings.Repeat("end-ds;\n", count)
	}
	for _, tt := range []struct {
		name     string
		programs []string
		want     string // variables, tables and diagnostics of the copybook
	}{
		{"allowed", []string{around(29)}, "A A.X A.P Y D F Q.G Q.G.Z P LAST | B G | 2 UNSUPPORTED_SYNTAX, 4 UNSUPPORTED_SYNTAX, 7 UNSUPPORTED_SYNTAX, 16 UNSUPPORTED_SYNTAX"},
		{"too deep", []string{around(30)}, "Q.G Q.G.Z P LAST | G | 2 UNSUPPORTED_SYNTAX, 6 UNSUPPORTED_SYNTAX, 10 UNSUPPORTED_SYNTAX, 16 UNSUPPORTED_SYNTAX"},
		{"in a skipped structure", []string{around(31)}, "Q.G Q.G.Z | G | "},
		// Line 2 has two problems here: the form of its name and its depth.
		{"at several places", []string{around(1), around(30), around(31)}, "A A.X A.P C Y D F Q.G Q.G.Z P LAST | B C G | 2 UNSUPPORTED_SYNTAX, 2 UNSUPPORTED_SYNTAX, 4 UNSUPPORTED_SYNTAX, 6 UNSUPPORTED_SYNTAX, 10 UNSUPPORTED_SYNTAX, 16 UNSUPPORTED_SYNTAX"},
	} {
		sources := []Source{source("c.rpgleinc", fields)}
		for i, text := range tt.programs {
			sources = append(sources, source(fmt.Sprintf("p%d.rpgle", i), text))
		}
		p := project(t, sources...)
		var variables, tables, diagnostics []string
		for _, v := range p.Variables {
			if name, ok := strings.CutPrefix(v.ID, "variable:@c.rpgleinc:"); ok {
				variables = append(variables, fmt.Sprintf("%02d%s", v.Location.StartLine, name))
			}
		}
		for _, table := range p.Tables {
			tables = append(tables, table.Name)
		}
		for _, d := range p.Diagnostics {
			if d.Location.File == "c.rpgleinc" {
				diagnostics = append(diagnostics, fmt.Sprint(d.Location.StartLine, " ", d.Code))
			}
		}
		slices.Sort(variables)
		for i := range variables {
			variables[i] = variables[i][2:]
		}
		if got := strings.Join(variables, " ") + " | " + strings.Join(tables, " ") + " | " + strings.Join(diagnostics, ", "); got != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
}

func TestDepthSet(t *testing.T) {
	for _, tt := range []struct {
		depths []int
		count  int
		want   []int
	}{
		{[]int{0}, 0, []int{0}}, {[]int{0}, 1, []int{1}}, {[]int{0, 5}, 3, []int{3, 8}}, {[]int{0}, 30, []int{30}}, {[]int{0}, 31, []int{31}},
		{[]int{30}, 1, []int{31}}, {[]int{29, 30}, 1, []int{30, 31}}, {[]int{1, 20, 31}, 12, []int{13, 31}}, {[]int{31}, 31, []int{31}}, {[]int{31}, 0, []int{31}},
	} {
		var set depthSet
		for _, depth := range tt.depths {
			set |= noStructure.inside(depth)
		}
		var got []int
		for depth := range 32 {
			if set.inside(tt.count).contains(depth) {
				got = append(got, depth)
			}
		}
		if !slices.Equal(got, tt.want) || set.inside(tt.count).smallest() != tt.want[0] {
			t.Errorf("%v inside of %d: got %v, want %v", tt.depths, tt.count, got, tt.want)
		}
	}
}

// The names of a fragment can be used where those of its declaration can.
func TestNamesOfFragments(t *testing.T) {
	const array = "tax packed(5:2) dim(3);"
	for _, tt := range []visibleCase{
		{"structure", "dcl-ds s;\n/copy c.rpgleinc\nend-ds;\nx = tax(1);", nil, ""},
		{"qualified structure", "dcl-ds s qualified;\n/copy c.rpgleinc\nend-ds;\nx = tax(1);", nil, "A.rpgle:5 UNKNOWN_SYMBOL"},
		{"prototype", "dcl-pr p;\n/copy c.rpgleinc\nend-pr;\nx = tax(1);", nil, "A.rpgle:5 UNKNOWN_SYMBOL"},
		{"interface of a procedure", "dcl-proc p;\ndcl-pi *n;\n/copy c.rpgleinc\nend-pi;\nx = tax(1);\nend-proc;\nx = tax(1);", nil, "A.rpgle:8 UNKNOWN_SYMBOL"},
		{"duplicate structure", "dcl-ds s;\nend-ds;\ndcl-ds s;\n/copy c.rpgleinc\nend-ds;\nx = tax(1);", nil, "A.rpgle:7 UNKNOWN_SYMBOL"},
		{"prototype hidden by a subfield", "dcl-pr tax extpgm('TAX') end-pr;\ndcl-proc p;\ndcl-ds s;\n/copy c.rpgleinc\nend-ds;\nx = tax(1);\nend-proc;\ntax(1);", nil, "A.rpgle:9 A -> TAX"},
		{"prototype not hidden by a qualified subfield", "dcl-pr tax extpgm('TAX') end-pr;\ndcl-proc p;\ndcl-ds s qualified;\n/copy c.rpgleinc\nend-ds;\ntax(1);\nend-proc;", nil, "A.rpgle:7 A.P -> TAX"},
		// The same name twice in the copybook, only once for others.
		{"prototype next to a qualified subfield", "dcl-ds s qualified;\n/copy c.rpgleinc\nend-ds;\ntax(1);", []string{"c.rpgleinc", array + "\n/copy d.rpgleinc", "d.rpgleinc", "dcl-pr tax extpgm('TAX') end-pr;"}, "A.rpgle:5 A -> TAX"},
	} {
		sources := []Source{source("A.rpgle", tt.text), source("TAX.rpgle", "return;")}
		if tt.files == nil {
			tt.files = []string{"c.rpgleinc", array}
		}
		for i := 0; i < len(tt.files); i += 2 {
			sources = append(sources, source(tt.files[i], tt.files[i+1]))
		}
		files, entities := builtEntities(t, sources)
		calls := ResolveCalls(files, entities, DefaultConfig())
		var got []string
		for _, d := range calls.Diagnostics {
			got = append(got, fmt.Sprintf("%s:%d %s", d.Location.File, d.Location.StartLine, d.Code))
		}
		for _, d := range calls.Dependencies {
			got = append(got, fmt.Sprintf("%s:%d %s -> %s", d.Evidence.File, d.Evidence.StartLine, strings.TrimPrefix(strings.TrimPrefix(d.Source, "program:"), "procedure:"), strings.TrimPrefix(d.Target, "program:")))
		}
		if strings.Join(got, "\n") != tt.want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, strings.Join(got, "\n"), tt.want)
		}
	}
}

// The form of a declaration does not prove a call. If the name is a procedure
// by chance, the file is damaged or included at a wrong place.
func TestCallsWithTheFormOfDeclarations(t *testing.T) {
	files, entities := builtEntities(t, []Source{source("a.rpgle", "dcl-proc char;\nend-proc;\ndcl-s packed ind dim(3);\ncode char(10);\ntotal packed(11:2);\nday date(*iso);\nchar(1);")})
	calls := ResolveCalls(files, entities, DefaultConfig())
	if len(calls.Dependencies) != 1 || calls.Dependencies[0].Evidence.StartLine != 8 {
		t.Errorf("got %+v", calls.Dependencies)
	}
	want := []string{"5 SYNTAX_ERROR The statement has the form of a subfield or parameter, so \"CHAR\" is not taken as a call."}
	var got []string
	for _, d := range calls.Diagnostics {
		got = append(got, fmt.Sprintf("%d %s %s", d.Location.StartLine, d.Code, d.Message))
	}
	if len(got) != 2 || got[0] != want[0] || !strings.HasPrefix(got[1], "7 UNKNOWN_SYMBOL") {
		t.Errorf("got %q", got)
	}
}
