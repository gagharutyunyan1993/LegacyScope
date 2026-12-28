package rpgle

import (
	"strings"
	"testing"
)

// ISSUE-063: IBM documents these words for the program status and the file
// information data structure.
var documentedWords = map[string]string{
	"psds":  "*proc *status *routine *parms",
	"infds": "*file *status *opcode *routine *record *size *inp *out *mode",
}

func TestPredefinedSubfields(t *testing.T) {
	count := 0
	for structure, words := range documentedWords {
		header := "dcl-ds info psds;\n"
		if structure == "infds" {
			header = "dcl-ds info qualified;\n"
		}
		for _, word := range strings.Fields(words) {
			count++
			mixed := "*" + strings.ToUpper(word[1:2]) + word[2:]
			declared := func(first, second string) []string {
				return []string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/VALUE @" + first, "SUBFIELD INFO/REST int(10) @" + second}
			}
			checkParseFree(t, []parseCase{
				{structure + " " + word, header + "  value " + word + ";\n  rest int(10);\nend-ds;", declared("3-3", "4-4"), nil, []string{""}},
				{structure + " " + word + " with dcl-subf", header + "  dcl-subf value " + strings.ToUpper(word) + ";\n  dcl-subf rest int(10);\nend-ds;", declared("3-3", "4-4"), nil, []string{""}},
				{structure + " " + word + " on several lines", header + "  val...\n  ue // int(10)\n\n  " + mixed + " // comment\n  ;\n  rest int(10);\nend-ds;", declared("3-7", "8-8"), nil, []string{""}},
			})
		}
	}
	if count != 13 {
		t.Errorf("got %d words, want 13", count)
	}
}

func TestPredefinedSubfieldsInOtherPlaces(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"names of operation codes and words", "dcl-ds info;\n  status *status;\n  dcl-subf open *opcode;\n  file *file;\nend-ds;",
		[]string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/STATUS @3-3", "SUBFIELD INFO/OPEN @4-4", "SUBFIELD INFO/FILE @5-5"}, nil, []string{""},
	}, {
		"without a structure name", "dcl-ds *n psds;\n  program *proc;\nend-ds;", []string{"SUBFIELD PROGRAM @3-3"}, nil, []string{""},
	}, {
		"in a procedure and nested", "dcl-proc p;\n  dcl-ds a qualified;\n    dcl-ds b;\n      c *status;\n    end-ds;\n  end-ds;\nend-proc;",
		[]string{"PROCEDURE P @2-8", "DATA_STRUCTURE P/A @3-3", "DATA_STRUCTURE P/A/B @4-4", "SUBFIELD P/A/B/C @5-5"}, nil, nil,
	}, {
		"before typed subfields and after them", "dcl-ds info psds;\n  a char(10) pos(81);\n  b *parms;\n  c char(7) pos(46);\nend-ds;\nx = 1;",
		[]string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/A char(10) @3-3", "SUBFIELD INFO/B @4-4", "SUBFIELD INFO/C char(7) @5-5"}, nil, []string{": RPG@7-7 x = 1 ;"},
	}, {
		"after a damaged subfield", "dcl-ds info psds;\n  a char(10;\n  b *status;\n  c ?;\n  d *routine;\nend-ds;",
		[]string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/B @4-4", "SUBFIELD INFO/D @6-6"},
		[]string{"SYNTAX_ERROR@3-3 " + missingParenthesis, "SYNTAX_ERROR@5-5 " + lexicalProblems["UNEXPECTED_CHARACTER"]}, []string{""},
	}, {
		"damaged itself", "dcl-ds info psds;\n  a *status;\n  b *routine\nend-ds;\nx = 1;",
		[]string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/A @3-3"}, []string{"SYNTAX_ERROR@4-4 " + missingSemicolon}, []string{": RPG@6-6 x = 1 ;"},
	}, {
		"next statement after a missing semicolon", "dcl-ds info psds;\n  a *status\n  b *routine;\n  c ind;\nend-ds;",
		[]string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/B @4-4", "SUBFIELD INFO/C ind @5-5"}, []string{"SYNTAX_ERROR@3-3 " + missingSemicolon}, []string{""},
	}, {
		"name of a keyword after a missing semicolon", "dcl-ds info psds;\n  a ind\n  value *routine;\n  b *parms\n  pos *status;\nend-ds;",
		[]string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/VALUE @4-4", "SUBFIELD INFO/POS @6-6"}, []string{"SYNTAX_ERROR@3-3 " + missingSemicolon, "SYNTAX_ERROR@5-5 " + missingSemicolon}, []string{""},
	}, {
		"without a name", "dcl-ds info psds;\n  *n *status;\n  a *parms;\nend-ds;", []string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/A @4-4"}, nil, []string{""},
	}})

	// The structure of a file can be declared in another copybook.
	const copybook = "       dcl-ds info qualified;\n         a *file;\n       end-ds;"
	unit := Parse(sourceFile("a.rpgleinc"), copybook)
	checkUnit(t, copybook, unit)
	if got, want := describeDeclarations(unit.Declarations), "DATA_STRUCTURE INFO @1-1\nSUBFIELD INFO/A @2-2"; got != want || len(unit.Diagnostics) != 0 {
		t.Errorf("got %s\n%s", got, describeDiagnostics(unit.Diagnostics))
	}
}

// Only these words are types, only of subfields, and only as the first word.
func TestNoPredefinedSubfields(t *testing.T) {
	info := []string{"DATA_STRUCTURE INFO @2-2", "SUBFIELD INFO/REST ind @4-4"}
	malformed := []string{"SYNTAX_ERROR@3-3 " + malformedDeclaration}
	var tests []parseCase
	for _, subfield := range []string{
		"value *unknown", "value *on", "value *statusExtra", "value *stat", "value *blanks", "value *n", "value *status(5)", "value *status *file", "value *status char(5)", "value char(5) *status",
		"value inz(0) *status", "value status", "value * 5", "value * status", "value 'status'", "*n *unknown", "*n *status(5)",
	} {
		tests = append(tests, parseCase{subfield, "dcl-ds info;\n  " + subfield + ";\n  rest ind;\nend-ds;", info, malformed, []string{""}})
	}
	tests = append(tests,
		parseCase{"variable", "dcl-s value *status;", nil, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration}, nil},
		parseCase{"structure", "dcl-ds value *status;\nend-ds;", []string{"DATA_STRUCTURE VALUE @2-2"}, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration}, nil},
		parseCase{"parameters", "dcl-pi *n;\n  a *status;\n  dcl-parm b *parms;\nend-pi;\ndcl-pr p;\n  c *file;\nend-pr;", []string{"PROTOTYPE P -> PROCEDURE LITERAL(P) @6-6"},
			[]string{"SYNTAX_ERROR@3-3 " + malformedDeclaration, "SYNTAX_ERROR@4-4 " + malformedDeclaration, "SYNTAX_ERROR@7-7 " + malformedDeclaration}, nil},
		parseCase{"value of a constant", "dcl-c a *status;", []string{"CONSTANT A @2-2"}, nil, nil},
	)
	checkParseFree(t, tests)
}
