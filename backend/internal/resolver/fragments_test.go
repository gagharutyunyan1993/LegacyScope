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
			"a.rpgle: CODE\nc.rpgleinc: CODE STRUCTURE QUALIFIED INTERFACE PROTOTYPE ENUMERATION\na.rpgle:2 UNSUPPORTED_SYNTAX"},
		{"passed on", []Source{source("a.rpgle", qualified), source("c.rpgleinc", "/copy d.rpgleinc"), source("d.rpgleinc", "code char(1);\n/copy e.rpgleinc"), source("e.rpgleinc", "name char(5);")},
			"a.rpgle: CODE\nc.rpgleinc: QUALIFIED\nd.rpgleinc: QUALIFIED\ne.rpgleinc: QUALIFIED"},
		{"not passed on by a procedure", []Source{source("a.rpgle", inStructure), source("c.rpgleinc", "dcl-proc p;\n/copy d.rpgleinc\nend-proc;"), source("d.rpgleinc", "dcl-s x ind;")},
			"a.rpgle: CODE\nc.rpgleinc: STRUCTURE\nd.rpgleinc: CODE\na.rpgle:3 SYNTAX_ERROR"},
		{"cycle", []Source{source("a.rpgle", inStructure), source("c.rpgleinc", "code char(10);\n/copy d.rpgleinc"), source("d.rpgleinc", "/copy c.rpgleinc")},
			"a.rpgle: CODE\nc.rpgleinc: STRUCTURE\nd.rpgleinc: STRUCTURE\nc.rpgleinc:3 CIRCULAR_INCLUDE"},
		{"cycle without a beginning", []Source{source("c.rpgleinc", "dcl-ds s;\n/copy d.rpgleinc\nend-ds;"), source("d.rpgleinc", "/copy c.rpgleinc")},
			"c.rpgleinc: CODE STRUCTURE QUALIFIED\nd.rpgleinc: CODE STRUCTURE QUALIFIED\nc.rpgleinc:3 CIRCULAR_INCLUDE\nd.rpgleinc:2 SYNTAX_ERROR"},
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
		"other file":             func(u *model.ParsedUnit) { u.AsSubfields.Path = "b.rpgleinc" },
		"other diagnostic":       func(u *model.ParsedUnit) { u.AsParameters.Diagnostics[0].FileID = "" },
		"include is missing":     func(u *model.ParsedUnit) { u.AsConstants.References = u.AsConstants.References[:1] },
		"additional include":     func(u *model.ParsedUnit) { u.References = slices.Delete(u.References, 1, 3) },
		"include elsewhere":      func(u *model.ParsedUnit) { u.AsSubfields.References[1].Location.EndLine++ },
		"include of others":      func(u *model.ParsedUnit) { u.AsSubfields.References[1].PathPatterns = nil },
		"statement in no line":   func(u *model.ParsedUnit) { u.Outside = &model.SourceLocation{File: "a.rpgleinc"} },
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
