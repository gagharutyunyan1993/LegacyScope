package rpgle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// describePlaces writes each include as "FILE PLACE", with the name of the data
// structure that it belongs to.
func describePlaces(unit model.ParsedUnit) string {
	var lines []string
	for _, r := range unit.References {
		if r.Type != model.DependencyIncludes {
			continue
		}
		line := r.Name.Text + " " + string(r.Place)
		if r.Declaration > 0 {
			line += " " + unit.Declarations[r.Declaration-1].Name
		}
		if r.UnknownStructure {
			line += " ?"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func TestPlacesOfIncludes(t *testing.T) {
	for _, tt := range []struct{ name, source, want string }{
		{"file and procedure", "/copy A\ndcl-proc p;\n/copy B\nend-proc;\n/copy C", "A CODE\nB CODE\nC CODE"},
		{"structures", "dcl-ds a;\n/copy A\nend-ds;\ndcl-ds b qualified;\n/copy B\nend-ds;\ndcl-ds c template;\n/copy C\nend-ds;", "A STRUCTURE A\nB QUALIFIED B\nC STRUCTURE C"},
		{"with extname", "dcl-ds a extname('A');\n/copy A\nend-ds;\ndcl-ds b ext qualified;\n/copy B\nend-ds;", "A STRUCTURE A\nB QUALIFIED B"},
		{"structure in a procedure", "dcl-proc p;\ndcl-ds a;\n/copy A\nend-ds;\n/copy B\nend-proc;", "A STRUCTURE A\nB CODE"},
		{"without a name", "dcl-ds *n;\n/copy A\nend-ds;\ndcl-ds *n qualified;\n/copy B\nend-ds;", "A STRUCTURE\nB QUALIFIED"},
		{"nested", "dcl-ds a qualified;\ndcl-ds b;\n/copy B\nend-ds;\n/copy A\nend-ds;", "B QUALIFIED B\nA QUALIFIED A"},
		{"SQL ends a structure", "dcl-ds a;\nexec sql include A;\nend-ds;\nexec sql include B;", "A CODE\nB CODE"},
		{"parameters and constants", "dcl-pr a;\n/copy A\nend-pr;\ndcl-proc b;\ndcl-pi *n;\n/copy B\nend-pi;\nend-proc;\ndcl-enum c;\n/copy C\nend-enum;", "A PROTOTYPE\nB INTERFACE\nC ENUMERATION"},
		{"structures without a body", "dcl-ds a likeds(b);\n/copy A\ndcl-ds c end-ds;\n/copy C", "A CODE\nC CODE"},
		{"unreadable name", "dcl-ds ?;\n/copy A\nend-ds;\n/copy B", "A QUALIFIED ?\nB CODE"},
		{"inside one with an unreadable name", "dcl-ds ?;\ndcl-ds b qualified;\n/copy A\nend-ds;\ndcl-ds ? qualified;\ndcl-ds c;\n/copy B\nend-ds;\n/copy C\nend-ds;", "A QUALIFIED B\nB QUALIFIED\nC QUALIFIED ?"},
		{"unreadable name without an end", "dcl-ds ?;\n/copy A\nid int(10);\n/copy B\ndcl-s x ind;", "A QUALIFIED ?\nB CODE"},
		{"unreadable name after another end", "dcl-ds ? qualified;\ndcl-ds b;\n/copy A\ndcl-s x ind;", "A CODE"},
		{"in the statement that starts the structure", "dcl-ds a\n/copy A\nqualified;\n/copy B\nend-ds;", "A QUALIFIED A\nB QUALIFIED A"},

		// Only what is in front of a member is surely in the structure.
		{"no end-ds", "dcl-ds a;\n/copy A\nid int(10);\n/copy B\n/copy C\ndcl-s x ind;\n/copy D", "A STRUCTURE A\nB CODE\nC CODE\nD CODE"},
		{"no end-ds at the end of the file", "dcl-ds a;\n/copy A", "A CODE"},
		{"no end-ds of two structures", "dcl-ds a qualified;\ndcl-ds b;\n/copy B\nid int(10);\n/copy A\ndcl-s x ind;", "B QUALIFIED B\nA CODE"},
		{"no end-ds around a nested structure", "dcl-ds a qualified;\ndcl-ds b;\n/copy B\nend-ds b;\n/copy A\ndcl-s x ind;", "B QUALIFIED B\nA CODE"},
		{"no end-proc", "dcl-proc p;\n/copy A\ndcl-proc q;\n/copy B\nend-proc;", "A CODE\nB CODE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			unit := Parse(sourceFile("a.rpgle"), freeLine+tt.source)
			checkUnit(t, freeLine+tt.source, unit)
			if got := describePlaces(unit); got != tt.want {
				t.Errorf("source\n%s\ngot\n%s\nwant\n%s", tt.source, got, tt.want)
			}
		})
	}
}

// Copybooks are read in every way in which another file can include them.
func TestMeanings(t *testing.T) {
	const fields = "code char(10);\ntotal packed(11:2) dim(3);"
	for _, tt := range []struct {
		name, source           string
		subfields, diagnostics string // at a place in a data structure
		outside                int    // line
	}{
		{"subfields", fields, "CODE SUBFIELD char(10)\nTOTAL SUBFIELD packed(11:2)", "", 0},
		{"with a structure", "code char(10);\ndcl-ds inner;\n  id int(10);\nend-ds;", "CODE SUBFIELD char(10)\nINNER DATA_STRUCTURE -\nID SUBFIELD int(10)", "", 0},
		{"only a structure", "dcl-ds inner;\n  id int(10);\nend-ds;", "INNER DATA_STRUCTURE -\nID SUBFIELD int(10)", "", 0},
		{"only directives", "/copy A\n/copy B", "same", "", 0},
		{"structure and procedure", "dcl-ds inner;\nend-ds;\ndcl-proc p;\nend-proc;", "same", "", 4},
		{"declarations", "dcl-s x ind;\ndcl-ds inner;\nend-ds;", "same", "", 2},
		{"assignment", "x = 1;", "same", "", 2},
		{"subfields and a call", "code char(10);\nhelper(1);\nname char(5);", "CODE SUBFIELD char(10)\nNAME SUBFIELD char(5)", "", 3},
		{"with conditions", "/if defined(A)\n" + fields + "\n/else\nhelper(1);\n/endif", "CODE SUBFIELD char(10)\nTOTAL SUBFIELD packed(11:2)", "CONDITIONAL_COMPILATION@2-2", 0},
		{"damaged subfield", "code char(10;\nname char(5);", "NAME SUBFIELD char(5)", "SYNTAX_ERROR@2-2", 0},
		{"end of a structure that it does not start", "code char(10);\nend-ds;\nname char(5);", "CODE SUBFIELD char(10)\nNAME SUBFIELD char(5)", "SYNTAX_ERROR@3-3", 0},
		{"structure without an end", "dcl-ds inner;\n  id int(10);", "INNER DATA_STRUCTURE -\nID SUBFIELD int(10)", "SYNTAX_ERROR@2-2", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			unit := Parse(sourceFile("a.rpgleinc"), freeLine+tt.source)
			checkUnit(t, freeLine+tt.source, unit)
			line := 0
			if unit.Outside != nil {
				line = unit.Outside.StartLine
			}
			if line != tt.outside {
				t.Errorf("line %d cannot stand in a declaration, want %d", line, tt.outside)
			}
			if tt.subfields == "same" {
				if unit.AsSubfields != nil || unit.At(model.PlaceStructure).AsSubfields != nil {
					t.Errorf("got another meaning %+v", unit.AsSubfields)
				}
				return
			}
			inside := unit.At(model.PlaceStructure)
			var got, diagnostics []string
			for _, d := range inside.Declarations {
				dataType := "-"
				if d.DataType != nil {
					dataType = *d.DataType
				}
				got = append(got, fmt.Sprintf("%s %s %s", d.Name, *d.VariableKind, dataType))
			}
			for _, d := range inside.Diagnostics {
				diagnostics = append(diagnostics, fmt.Sprintf("%s@%d-%d", d.Code, d.Location.StartLine, d.Location.EndLine))
			}
			if strings.Join(got, "\n") != tt.subfields || strings.Join(diagnostics, "\n") != tt.diagnostics {
				t.Errorf("got\n%s\n%s\nwant\n%s\n%s", strings.Join(got, "\n"), diagnostics, tt.subfields, tt.diagnostics)
			}
		})
	}

	unit := Parse(sourceFile("a.rpgleinc"), freeLine+fields)
	for _, tt := range []struct {
		place model.Place
		unit  *model.ParsedUnit
		kind  model.VariableKind
	}{
		{model.PlaceCode, &unit, ""}, {model.PlaceEnumeration, unit.AsConstants, ""},
		{model.PlaceStructure, unit.AsSubfields, model.VariableKindSubfield}, {model.PlaceQualified, unit.AsSubfields, model.VariableKindSubfield},
		{model.PlaceInterface, unit.AsParameters, model.VariableKindParameter}, {model.PlacePrototype, unit.AsParameters, model.VariableKindParameter},
	} {
		got := unit.At(tt.place)
		if got != tt.unit || (len(got.Declarations) == 0) != (tt.kind == "") || tt.kind != "" && *got.Declarations[0].VariableKind != tt.kind {
			t.Errorf("%s: got %+v", tt.place, got)
		}
		if calls := describeReferences(got.References); (calls == "") == (tt.place == model.PlaceCode) {
			t.Errorf("%s: got the references %q", tt.place, calls)
		}
	}
}

// The resolver continues to count the data structures of another file.
func TestDepths(t *testing.T) {
	const text = freeLine + `code char(1);
dcl-ds a extname('A') qualified;
  dcl-ds *n extname('B');
    x char(1);
    /copy X
    dcl-ds c likeds(d);
  end-ds;
  /copy Y
end-ds;
/copy Z
dcl-proc p;
  dcl-ds e ext qualified;
    dcl-ds f;
      /copy V
    end-ds;
  end-ds;
end-proc;
dcl-ds ?;
  y char(1);
end-ds;`
	unit := Parse(sourceFile("a.rpgleinc"), text)
	checkUnit(t, text, unit)
	var got []string
	for _, d := range unit.At(model.PlaceStructure).Declarations {
		got = append(got, fmt.Sprint(d.Name, d.Depth))
	}
	for _, r := range unit.At(model.PlaceStructure).References {
		got = append(got, fmt.Sprint(r.Name.Text, r.Depth))
	}
	for _, s := range unit.At(model.PlaceStructure).Structures {
		got = append(got, fmt.Sprint(s.Location.StartLine, ":", s.Depth))
	}
	if got, want := strings.Join(got, " "), "CODE0 A1 X2 C3 P0 E1 F2 A1 B2 X2 Y1 Z0 E1 V2 3:1 4:2 7:3"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	// Everything in a structure that is too deep has the same depth.
	deep := freeLine + strings.Repeat("dcl-ds s qualified;\n", 32) + "dcl-ds t likeds(u);\n/copy X\nend-ds;\n/copy Y\nend-ds;\n/copy Z\nend-ds;\n" + strings.Repeat("end-ds;\n", 29)
	unit = Parse(sourceFile("a.rpgleinc"), deep)
	checkUnit(t, deep, unit)
	if n := len(unit.Structures); n != 31 || unit.Structures[30].Depth != 31 || unit.Structures[30].Location.StartLine != 32 {
		t.Errorf("got %d structures %+v", n, unit.Structures)
	}
	for i, want := range []int{31, 31, 30} {
		if r := unit.References[i]; r.Depth != want || r.Place != model.PlaceQualified || r.UnknownStructure {
			t.Errorf("directive %d: got %+v", i+1, r)
		}
	}
}

// Only some data structures can contain another one, so its place matters.
func TestFirstStructure(t *testing.T) {
	for _, tt := range []struct {
		name, source string
		line         int
	}{
		{"none", "id int(10);", 0},
		{"first of two", "id int(10);\ndcl-ds a;\nend-ds;\ndcl-ds b;\nend-ds;", 3},
		{"of one line", "dcl-ds a likeds(b);", 2},
		{"without a name", "dcl-ds *n;\nid int(10);\nend-ds;", 2},
		{"damaged", "dcl-ds ?;\nend-ds;\ndcl-ds b;\nend-ds;", 4},
		{"in a procedure", "dcl-proc p;\ndcl-ds a;\nend-ds;\nend-proc;", 0},
		{"with conditions", "/if defined(A)\ndcl-ds a;\nend-ds;\n/endif", 0},
	} {
		text := freeLine + tt.source
		unit := Parse(sourceFile("a.rpgleinc"), text)
		checkUnit(t, text, unit)
		for _, place := range []model.Place{model.PlaceCode, model.PlaceStructure} {
			line := 0
			if nested := unit.At(place).Nested; nested != nil {
				line = nested.StartLine
			}
			if line != tt.line {
				t.Errorf("%s, %s: got line %d, want %d", tt.name, place, line, tt.line)
			}
		}
	}
}

// Only an enumeration can contain dcl-c. Everywhere else it is a constant.
func TestMeaningsOfConstants(t *testing.T) {
	for _, tt := range []struct {
		name, source string
		constants    string // that remain in an enumeration
		isSame       bool   // there is only one meaning
	}{
		{"alone", "dcl-c K const('A');", "", false},
		{"without const", "dcl-c K 'A';", "", false},
		{"before other code", "dcl-c K 1;\ndcl-s x ind;", "", false},
		{"after other code", "dcl-s x ind;\ndcl-c K 1;", "", false},
		{"in a procedure", "dcl-proc p;\ndcl-c K 1;\nend-proc;", "K", true},
		{"after a procedure", "dcl-proc p;\ndcl-c J 1;\nend-proc;\ndcl-c K 1;", "J", false},
		{"after an enumeration", "dcl-enum e;\ndcl-c J 1;\nend-enum;\ndcl-c K 1;", "", false},
		{"only in an enumeration", "dcl-enum e;\ndcl-c J 1;\nend-enum;", "", true},
		{"damaged", "dcl-c K const('A';", "", true},
	} {
		text := freeLine + tt.source
		unit := Parse(sourceFile("a.rpgleinc"), text)
		checkUnit(t, text, unit)
		inside := unit.At(model.PlaceEnumeration)
		var got []string
		for _, d := range inside.Declarations {
			if d.VariableKind != nil && *d.VariableKind == model.VariableKindConstant {
				got = append(got, d.Name)
			}
		}
		if strings.Join(got, " ") != tt.constants || (inside == &unit) != tt.isSame || unit.AsSubfields != nil {
			t.Errorf("%s: got the constants %q, one meaning: %t", tt.name, got, inside == &unit)
		}
	}
}

// Only a name with keywords of declarations has the form of a member. An
// operation code in front of a call does not.
func TestFormOfMember(t *testing.T) {
	isDeclaration := func(statement string) bool {
		t.Helper()
		unit := Parse(sourceFile("a.rpgle"), freeLine+statement)
		if len(unit.References) == 0 || unit.References[0].Name.Text != "CHAR" {
			t.Fatalf("%q: got the references %q", statement, describeReferences(unit.References))
		}
		return unit.References[0].IsDeclaration
	}
	for _, statement := range []string{"code char(10);", "code char(10) dim(5);"} {
		if !isDeclaration(statement) {
			t.Errorf("%q has the form of a declaration", statement)
		}
	}
	for _, statement := range []string{
		"char(10);", "x = char(10);", "x = char(10) + packed(1);", "code char(10) + 1;", "callp char(10);", "callp(e) char(10);",
		"if char(1);", "elseif char(1);", "when char(1);", "dow char(1);", "dou char(1);", "return char(1);", "dsply char(1);", "clear char(1);", "reset char(1);", "on-error char(1);", "eval x = char(1);", "for char(1) = 1 to 2;", "sorta char(1);",
	} {
		if isDeclaration(statement) {
			t.Errorf("%q is taken for a declaration", statement)
		}
	}
	for word := range operationCodes {
		if isDeclaration(word + " char(10);") {
			t.Errorf("%q is taken for a declaration", word)
		}
	}
}

// An interface outside of procedures belongs to the program. If the file is
// read as a part of another declaration, that one is no procedure either.
func TestInterfaceOutsideOfProcedures(t *testing.T) {
	tests := []struct {
		name, text string
		procedures []string // name and external name
	}{
		{"without declarations", "**FREE\namount packed(11:2);\ndcl-pi *n extproc('OTHER');\nend-pi;", nil},
		{"after a procedure", "**FREE\ndcl-proc first export;\nend-proc;\ndcl-pi *n extproc('OTHER');\nend-pi;\namount packed(11:2);", []string{"FIRST FIRST"}},
		{"in one", "**FREE\namount packed(11:2);\ndcl-proc first export;\n  dcl-pi *n extproc('OTHER');\n  end-pi;\nend-proc;", []string{"FIRST OTHER"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit := Parse(sourceFile("a.rpgleinc"), test.text)
			if unit.AsSubfields == nil || unit.AsParameters == nil || unit.AsConstants == nil {
				t.Fatal("the text means the same everywhere")
			}
			for i, reading := range []*model.ParsedUnit{&unit, unit.AsSubfields, unit.AsParameters, unit.AsConstants} {
				var procedures []string
				for _, d := range reading.Declarations {
					if d.Kind == model.DeclarationProcedure {
						procedures = append(procedures, d.Name+" "+d.LinkageName.Text)
					}
				}
				if !slices.Equal(procedures, test.procedures) {
					t.Errorf("reading %d has the procedures %q instead of %q", i, procedures, test.procedures)
				}
			}
		})
	}
}
