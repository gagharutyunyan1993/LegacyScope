package rpgle

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

// ISSUE-035: a declaration without a name does not take its end for the name.
func TestEndsAfterDamagedHeaders(t *testing.T) {
	for _, tt := range []struct{ start, problem string }{
		{"dcl-proc", missingSemicolon}, {"dcl-ds", missingName}, {"dcl-pr", missingName}, {"dcl-pi", missingName}, {"dcl-enum", unsupportedEnumeration},
	} {
		end := "end-" + strings.TrimPrefix(tt.start, "dcl-")
		for name, between := range map[string]string{"blank": " ", "new line": "\n", "blank line": "\n\n", "comment": " // a\n  // b\n", "directive": "\n/copy A\n"} {
			for _, end := range []string{end, strings.ToUpper(end), "End-" + strings.TrimPrefix(end, "end-")} {
				for _, limited := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s/%s/%s/%t", tt.start, name, end, limited), func(t *testing.T) {
						text := freeLine + tt.start + between + end + ";\ndcl-s x int(10);"
						if limited {
							text = "       " + strings.ReplaceAll(strings.TrimPrefix(text, freeLine), "\n", "\n       ")
						} else {
							text += "\na();\nexec sql select T.CODE into :x from T;\n/copy B\ndcl-f F workstn;\ndcl-ds r extname('G') end-ds;"
						}
						unit := Parse(sourceFile("a.rpgle"), text)
						checkUnit(t, text, unit)
						if unit.Declarations[0].Name != "X" {
							t.Errorf("%q: got\n%s", text, describeDeclarations(unit.Declarations))
						}
						for _, d := range unit.Declarations {
							if d.Owner != 0 {
								t.Errorf("%q: got\n%s", text, describeDeclaration(d))
							}
						}

						var got []string
						for _, r := range unit.References {
							got = append(got, strings.Split(describeReference(r), " @")[0])
						}
						want := "CALLS A|READS T.CODE|READS T|INCLUDES B|REFERENCES G"
						if limited {
							want = ""
						}
						if name == "directive" {
							include := "INCLUDES A"
							if tt.start == "dcl-proc" && !limited {
								include = "?: INCLUDES A"
							}
							want = strings.TrimSuffix(include+"|"+want, "|")
						}
						if got := strings.Join(got, "|"); got != want {
							t.Errorf("%q: got %s, want %s", text, got, want)
						}

						code, problem := model.DiagnosticSyntaxError, tt.problem
						if tt.start == "dcl-enum" {
							code = model.DiagnosticUnsupportedSyntax
						}
						if limited && !limitedKeywords[tt.start] {
							// Nothing but the usual diagnostic for unsupported lines.
							code, problem = model.DiagnosticUnsupportedSyntax, unsupportedFreeForm
						} else if len(unit.Diagnostics) != 1 {
							t.Errorf("%q: got\n%s", text, describeDiagnostics(unit.Diagnostics))
						}
						for _, d := range unit.Diagnostics {
							if d.Code != code || d.Message != problem {
								t.Errorf("%q: got\n%s", text, describeDiagnostics(unit.Diagnostics))
							}
						}
					})
				}
			}
		}
	}
}

func TestDeclarationBoundaries(t *testing.T) {
	const (
		missing = missingSemicolon
	)
	checkParseFree(t, []parseCase{
		{"procedure with a name", "dcl-proc foo end-proc;\na();", []string{"PROCEDURE FOO @2-2"}, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{": RPG@3-3 a ( ) ;"}},
		{"other case", "dcl-proc foo End-Proc;\na();", []string{"PROCEDURE FOO @2-2"}, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{": RPG@3-3 a ( ) ;"}},
		{"character before end-proc", "dcl-proc foo;\n? end-proc;\na();", []string{"PROCEDURE FOO @2-3"}, []string{"SYNTAX_ERROR@3-3 The statement contains characters that are not allowed here."}, []string{": RPG@4-4 a ( ) ;"}},
		{"exported procedure", "dcl-proc foo export end-proc foo;\na();", []string{"PROCEDURE FOO -> PROCEDURE LITERAL(FOO) @2-2"}, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{": RPG@3-3 a ( ) ;"}},
		{"procedure with an unreadable name", "dcl-proc na?me end-proc;\na();", nil, []string{"SYNTAX_ERROR@2-2 The statement contains characters that are not allowed here."}, []string{": RPG@3-3 a ( ) ;"}},
		{"procedure END after a damaged one", "dcl-proc\nend-proc;\na();\ndcl-proc end;\n  b();\nend-proc end;\nc();", []string{"PROCEDURE END @5-7"}, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{": RPG@4-4 a ( ) ;", "END: RPG@6-6 b ( ) ;", ": RPG@8-8 c ( ) ;"}},
		{"procedure DCL after a damaged one", "dcl-proc\ndcl-pi *n end-pi;\n  a();\nend-proc;\ndcl-proc dcl;\n  b();\nend-proc;", []string{"PROCEDURE DCL @6-8"}, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{"DCL: RPG@7-7 b ( ) ;"}},
		{"two damaged procedures", "dcl-proc\nend-proc;\ndcl-proc\nend-proc;\na();", nil, []string{"SYNTAX_ERROR@2-2 " + missing, "SYNTAX_ERROR@4-4 " + missing}, []string{": RPG@6-6 a ( ) ;"}},
		{"two headers", "dcl-proc\ndcl-proc\nend-proc;\na();", nil, []string{"SYNTAX_ERROR@2-2 " + missing, "SYNTAX_ERROR@3-3 " + missing}, []string{": RPG@5-5 a ( ) ;"}},
		{"structure in a damaged procedure", "dcl-proc\ndcl-ds *n;\n  b ind;\nend-ds;\nend-proc;\na();", nil, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{": RPG@7-7 a ( ) ;"}},
		{"nested structure without a name", "dcl-ds row qualified;\n  dcl-ds\n  end-ds;\n  b ind;\nend-ds;\na();", []string{"DATA_STRUCTURE ROW @2-2", "SUBFIELD ROW/B ind @5-5"}, []string{"SYNTAX_ERROR@3-4 " + missingName}, []string{": RPG@7-7 a ( ) ;"}},
		{"end with a repeated name", "dcl-proc\nend-proc foo;\na();", nil, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{": RPG@4-4 a ( ) ;"}},
		{"end of the file", "a();\ndcl-proc", nil, []string{"SYNTAX_ERROR@3-3 " + missing}, []string{": RPG@2-2 a ( ) ;"}},
		{"end of the file after the end", "a();\ndcl-proc\nend-proc", nil, []string{"SYNTAX_ERROR@3-3 " + missing, "SYNTAX_ERROR@4-4 " + missing}, []string{": RPG@2-2 a ( ) ;"}},
		{"structure with the wrong end", "dcl-proc p;\n  dcl-ds\nend-proc;\na();", []string{"PROCEDURE P @2-4"}, []string{"SYNTAX_ERROR@3-3 " + missing}, []string{": RPG@5-5 a ( ) ;"}},

		// The same words after an end keyword and on the line of a declaration.
		{"end-ds before end-proc", "dcl-proc p;\ndcl-ds r;\n  b ind;\nend-ds\nend-proc;\na();", []string{"PROCEDURE P @2-6", "DATA_STRUCTURE P/R @3-3", "SUBFIELD P/R/B ind @4-4"}, []string{"SYNTAX_ERROR@5-5 " + missing}, []string{": RPG@7-7 a ( ) ;"}},
		{"end-proc before a structure without a name", "dcl-proc p;\nend-proc\ndcl-ds *n;\n  b ind;\nend-ds;\na();", []string{"PROCEDURE P @2-3", "SUBFIELD B ind @5-5"}, []string{"SYNTAX_ERROR@3-3 " + missing}, []string{": RPG@7-7 a ( ) ;"}},
		{"ends on one line", "dcl-proc p;\ndcl-ds r;\nb ind;\nend-ds end-proc;\na();", []string{"PROCEDURE P @2-5", "DATA_STRUCTURE P/R @3-3", "SUBFIELD P/R/B ind @4-4"}, []string{"SYNTAX_ERROR@5-5 " + missing}, []string{": RPG@6-6 a ( ) ;"}},
		{"variable before end-proc", "dcl-proc p;\ndcl-s b ind end-proc;\na();", []string{"PROCEDURE P @2-3"}, []string{"SYNTAX_ERROR@3-3 " + missing}, []string{": RPG@4-4 a ( ) ;"}},
		{"structure before end-proc", "dcl-proc p;\ndcl-ds r end-proc;\na();", []string{"PROCEDURE P @2-3", "DATA_STRUCTURE P/R @3-3"}, []string{"SYNTAX_ERROR@3-3 " + missing}, []string{": RPG@4-4 a ( ) ;"}},
		{"subfield before end-proc", "dcl-proc p;\ndcl-ds r;\ndcl-subf b ind end-proc;\na();", []string{"PROCEDURE P @2-4", "DATA_STRUCTURE P/R @3-3"}, []string{"SYNTAX_ERROR@3-3 The data structure has no end-ds.", "SYNTAX_ERROR@4-4 " + missing}, []string{": RPG@5-5 a ( ) ;"}},
		{"declaration before a procedure", "dcl-s dcl-proc p;\n  a();\nend-proc;\nb();", []string{"PROCEDURE P @2-4"}, []string{"SYNTAX_ERROR@2-2 " + missing}, []string{"P: RPG@3-3 a ( ) ;", ": RPG@5-5 b ( ) ;"}},
		{"control options", "ctl-opt\ndcl-ds *n;\n  b ind;\nend-ds;", []string{"SUBFIELD B ind @4-4"}, []string{"SYNTAX_ERROR@2-2 " + missing}, nil},
		{"operation code", "monitor;\ndcl-s\non-error;\n  a();\nendmon;\ndcl-c\neval-corr b = c;", nil, []string{"SYNTAX_ERROR@3-3 " + missing, "SYNTAX_ERROR@7-7 " + missing}, []string{": RPG@2-2 monitor ;", ": RPG@4-4 on-error ;", ": RPG@5-5 a ( ) ;", ": RPG@6-6 endmon ;", ": RPG@8-8 eval-corr b = c ;"}},

		// All of this is valid.
		{"names that are a part of a keyword", "dcl-proc end;\nend-proc end;\ndcl-proc dcl;\nend-proc;\ndcl-ds on; end ind; end-ds;\ndcl-s end ind;", []string{"PROCEDURE END @2-3", "PROCEDURE DCL @4-5", "DATA_STRUCTURE ON @6-6", "SUBFIELD ON/END ind @6-6", "VARIABLE END ind @7-7"}, nil, nil},
		{"name on the next line", "dcl-proc\n  calculateTotal;\nend-proc;\ndcl-proc\n  end;\nend-proc;\na();", []string{"PROCEDURE CALCULATETOTAL @2-4", "PROCEDURE END @5-7"}, nil, []string{": RPG@8-8 a ( ) ;"}},
		{"declarations on one line", "dcl-proc p; dcl-pi *n end-pi; end-proc;\ndcl-pr calculate end-pr;\ndcl-ds r likeds(s) end-ds;", []string{"PROCEDURE P @2-2", "PROTOTYPE CALCULATE -> PROCEDURE LITERAL(CALCULATE) @3-3", "DATA_STRUCTURE R @4-4"}, nil, nil},
		{"subtractions", "x = end-proc;\nx = end-ds;\nx = dcl-s;", nil, nil, []string{": RPG@2-2 x = end - proc ;", ": RPG@3-3 x = end - ds ;", ": RPG@4-4 x = dcl - s ;"}},
	})
}

func damagedHeaders(count int) string {
	return freeLine + strings.Repeat("dcl-proc\nend-proc;\n", count)
}

var damagedBlocks = []struct {
	name         string
	build        func(count int) string
	diagnostics  int // for each block
	declarations int
}{
	{"Headers", damagedHeaders, 1, 0},
	{"MissingNames", missingNames, 1, 0},
	{"OpenParentheses", openParentheses, 1, 1},
	{"OneOpenParenthesis", oneOpenParenthesis, 0, 0}, // a valid expression
	{"OpenSubfields", openSubfields, 1, 1},
	{"OneOpenParenthesisOfStructures", oneOpenParenthesisOfStructures, 0, 0}, // the same
	{"OpenParameters", openParameters, 1, 1},
	{"OpenConstants", openConstants, 2, 0}, // enumerations are not supported
}

// damagedBlockCounts are the numbers of blocks for which the time and the memory
// are compared with those for the first number.
var damagedBlockCounts = []int{1000, 2000, 4000, 8000, 16000}

// Every damaged block is reported once, and none becomes a declaration that is
// not in the source.
func TestDamagedBlocks(t *testing.T) {
	for _, text := range damagedBlocks {
		for _, count := range []int{1, 10, 1000} {
			unit := Parse(sourceFile("a.rpgle"), text.build(count))
			if len(unit.Diagnostics) != count*text.diagnostics || len(unit.Declarations) != count*text.declarations || len(unit.References) != 0 {
				t.Errorf("%s: got %d diagnostics, %d declarations and %d references for %d blocks", text.name, len(unit.Diagnostics), len(unit.Declarations), len(unit.References), count)
			}
		}
	}
}

func TestMemoryOfDamagedBlocks(t *testing.T) {
	for _, text := range damagedBlocks {
		parse := func(count int) func() {
			source := text.build(count)
			return func() { Parse(sourceFile("a.rpgle"), source) }
		}
		first := damagedBlockCounts[0]
		for _, count := range damagedBlockCounts[1:] {
			measure.MemoryGrowth(t, text.name, count/first, parse(first), parse(count))
		}
	}
}

// BenchmarkDamagedBlocks must take time and memory in proportion to the
// number of blocks.
func BenchmarkDamagedBlocks(b *testing.B) {
	for _, text := range damagedBlocks {
		for _, count := range damagedBlockCounts {
			b.Run(fmt.Sprintf("%s/%d", text.name, count), func(b *testing.B) { benchmarkParse(b, text.build(count)) })
		}
	}
}

// Everything after the end belongs to the file, and to the next procedure
// inside of it.
func TestReferencesAfterDamagedHeaders(t *testing.T) {
	const code = "\na();\nexec sql select T.CODE into :x from T;\n/copy B\ndcl-f F disk;\ndcl-ds *n extname('G') end-ds;"
	checkReferencesFree(t, []referenceCase{
		{"file", "dcl-proc\nend-proc;" + code, []string{"CALLS A @4-4", "READS T.CODE @5-5", "READS T @5-5", "INCLUDES B @6-6", "REFERENCES F @7-7", "REFERENCES G @8-8"},
			[]string{"SYNTAX_ERROR@2-2 " + missingSemicolon, "UNSUPPORTED_NATIVE_IO@7-7 " + nativeFile}},
		{"procedure END", "dcl-proc end-proc;\ndcl-proc end;" + code + "\nend-proc;", []string{"END: CALLS A @4-4", "END: READS T.CODE @5-5", "END: READS T @5-5", "END: INCLUDES B @6-6", "END: REFERENCES F @7-7", "END: REFERENCES G @8-8"},
			[]string{"SYNTAX_ERROR@2-2 " + missingSemicolon, "UNSUPPORTED_NATIVE_IO@7-7 " + nativeFile}},
	})
}

// ISSUE-036: a name on the next line that is used in an expression belongs to
// another statement. The declaration has no name then.
func TestExpressionsAfterDamagedHeaders(t *testing.T) {
	expressions := []string{
		"helper()", "helper (1)", "helper = 1", "helper += 1", "helper -= 1", "helper *= 1", "helper /= 1", "helper **= 1",
		"helper.a = 1", "helper .a = 1", "helper(1).x = 1", "helper(1", "helper\n  (1)", "helper // a\n\n  = 1",
		"hel...\n  per()", "HELPER ? (1)",
	}
	for _, start := range []string{"dcl-proc", "dcl-ds"} {
		for _, expression := range expressions {
			for _, between := range []string{"\n", "\n\n", " // a;\n  ", "\n// a = 1;\n\n  // b\n"} {
				text := freeLine + start + between + expression + ";\n/copy A\nend-" + start[len("dcl-"):] + ";\na();\n"
				line := strings.Count(text, "\n") + 1
				text += "dcl-proc helper;\n  b();\nend-proc;"
				unit := Parse(sourceFile("a.rpgle"), text)
				checkUnit(t, text, unit)
				if got, want := describeDeclarations(unit.Declarations), fmt.Sprintf("PROCEDURE HELPER @%d-%d", line, line+2); got != want {
					t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
				}
				want := fmt.Sprintf("INCLUDES A @%d-%[1]d\nCALLS A @%d-%[2]d\nHELPER: CALLS B @%d-%[3]d", line-3, line-1, line+1)
				if start == "dcl-proc" {
					want = "?: " + want
				}
				if got := describeReferences(unit.References); got != want {
					t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
				}
				if len(unit.Diagnostics) != 1 || unit.Diagnostics[0].Code != model.DiagnosticSyntaxError || unit.Diagnostics[0].Location.StartLine != 2 {
					t.Errorf("%q: got\n%s", text, describeDiagnostics(unit.Diagnostics))
				}
			}
		}
	}

	noName := []string{"SYNTAX_ERROR@2-3 " + missingName}
	checkParseFree(t, []parseCase{
		{"constant and a call", "dcl-c\n  helper();\na();", nil, noName, []string{": RPG@4-4 a ( ) ;"}},
		{"constant and an assignment", "dcl-c\n  helper = 1;\na();", nil, noName, []string{": RPG@4-4 a ( ) ;"}},
		{"variable", "dcl-s\n  helper = 1;\na();", nil, noName, []string{": RPG@4-4 a ( ) ;"}},
		{"prototype", "dcl-pr\n  helper();\nend-pr;\na();", nil, noName, []string{": RPG@5-5 a ( ) ;"}},
		{"structure in a procedure", "dcl-proc p;\n  dcl-ds\n    helper = 1;\n  end-ds;\n  a();\nend-proc;", []string{"PROCEDURE P @2-7"}, []string{"SYNTAX_ERROR@3-4 " + missingName}, []string{"P: RPG@6-6 a ( ) ;"}},
		{"nested structure", "dcl-ds row qualified;\n  dcl-ds\n    helper(1);\n    b ind;\n  end-ds;\n  c ind;\nend-ds;", []string{"DATA_STRUCTURE ROW @2-2", "SUBFIELD ROW/C ind @7-7"}, []string{"SYNTAX_ERROR@3-4 " + missingName}, nil},
	})
	checkParse(t, []parseCase{{"column-limited source", "       dcl-ds\n         helper = 1;\n       end-ds;\n       dcl-s helper ind;", []string{"VARIABLE HELPER ind @4-4"}, []string{"SYNTAX_ERROR@1-2 " + missingName}, nil}})
}

func TestNamesOnTheNextLine(t *testing.T) {
	exported := "PROCEDURE HELPER -> PROCEDURE LITERAL(HELPER) "
	malformed := func(lines string) []string { return []string{"SYNTAX_ERROR@" + lines + " " + malformedDeclaration} }
	checkParseFree(t, []parseCase{
		{"procedures", "dcl-proc\n  helper;\nend-proc;\ndcl-proc // a\n\n  helper2 export;\nend-proc;\ndcl-proc\n  hel...\n  per3;\nend-proc;",
			[]string{"PROCEDURE HELPER @2-4", "PROCEDURE HELPER2 -> PROCEDURE LITERAL(HELPER2) @5-8", "PROCEDURE HELPER3 @9-12"}, nil, nil},
		{"structures", "dcl-ds\n  customer qualified;\n  id int(10);\nend-ds;\ndcl-ds\n  other likeds(template);\ndcl-ds\n  third\n  dim(5) qualified;\nend-ds;",
			[]string{"DATA_STRUCTURE CUSTOMER @2-3", "SUBFIELD CUSTOMER/ID int(10) @4-4", "DATA_STRUCTURE OTHER @6-7", "DATA_STRUCTURE THIRD @8-10"}, nil, nil},
		{"constants", "dcl-c\n  A 5;\ndcl-c\n  B const(5);\ndcl-c\n  C\n  const('x');\ndcl-c\n  D -5;", []string{"CONSTANT A @2-3", "CONSTANT B @4-5", "CONSTANT C = LITERAL(x) @6-8", "CONSTANT D @9-10"}, nil, nil},
		{"damaged attribute", "dcl-proc\n  helper export wrong;\nend-proc;", []string{exported + "@2-4"}, malformed("2-3"), nil},
		{"damaged attribute with parentheses", "dcl-ds\n  helper wrong(1) = 2;\nend-ds;", []string{"DATA_STRUCTURE HELPER @2-3"}, malformed("2-3"), nil},
		{"unexpected character", "dcl-proc\n  helper ? export;\nend-proc;", []string{exported + "@2-4"}, []string{"SYNTAX_ERROR@2-3 The statement contains characters that are not allowed here."}, nil},
		{"next statement after a missing semicolon", "dcl-proc\n  helper\nx = 1;\nend-proc;", []string{"PROCEDURE HELPER @2-5"}, []string{"SYNTAX_ERROR@2-3 " + missingSemicolon}, []string{"HELPER: RPG@4-4 x = 1 ;"}},
		{"name on the line of the keyword", "dcl-proc helper();\n  a();\nend-proc;\ndcl-ds other = 1;\nend-ds;", []string{"PROCEDURE HELPER @2-4", "DATA_STRUCTURE OTHER @5-5"},
			append(malformed("2-2"), malformed("5-5")...), []string{"HELPER: RPG@3-3 a ( ) ;"}},
	})
}

// ISSUE-037: a statement with an open parenthesis ends before end-proc.
func TestEndOfProcedureAfterOpenParenthesis(t *testing.T) {
	const after = "\ndoWork();\nexec sql select T.CODE into :x from T;\n/copy api.rpgleinc"
	for _, tt := range []struct{ code, declarations string }{
		{"dcl-proc p export(", "PROCEDURE P -> PROCEDURE LITERAL(P) @2-3"},
		{"dcl-proc p;\n  y = fn(", "PROCEDURE P @2-4"},
		{"dcl-proc p;\n  y = 1 + (", "PROCEDURE P @2-4"},
		{"dcl-proc p;\n  dcl-s x char(", "PROCEDURE P @2-4"},
		{"dcl-proc p;\n  dcl-ds row extname(", "PROCEDURE P @2-4\nDATA_STRUCTURE P/ROW @3-3"},
		{"dcl-proc p;\n  y = fn(a :", "PROCEDURE P @2-4"},
		{"dcl-proc (", ""},
	} {
		for _, end := range []string{"end-proc;", "END-PROC p;"} {
			text := freeLine + tt.code + "\n" + end + after
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			if got := describeDeclarations(unit.Declarations); got != tt.declarations {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, tt.declarations)
			}
			line := strings.Count(tt.code, "\n") + 2
			want := fmt.Sprintf("CALLS DOWORK @%d-%[1]d\nREADS T.CODE @%d-%[2]d\nREADS T @%d-%[2]d\nINCLUDES api.rpgleinc @%[4]d-%[4]d", line+2, line+3, line+3, line+4)
			if got := describeReferences(unit.References); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
			if got, want := describeDiagnostics(unit.Diagnostics), fmt.Sprintf("SYNTAX_ERROR@%d-%[1]d %s", line, missingParenthesis); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
		}
	}

	valid := []parseCase{}
	for _, code := range []string{"x = end-proc;", "y = 1 +\n    end-proc;", "y = fn(\n    end-proc);", "y = (\n    end-proc);", "y = fn(1) +\n    end-proc;"} {
		lines := strings.Count(code, "\n")
		valid = append(valid, parseCase{code, "dcl-proc p;\n" + code + "\ndoWork();\nend-proc;", []string{fmt.Sprintf("PROCEDURE P @2-%d", 5+lines)}, nil, nil})
	}
	checkParseFree(t, valid)
}

// ISSUE-038: the same for end-ds.
func TestEndOfStructureAfterOpenParenthesis(t *testing.T) {
	const after = "\ndcl-s keep int(10);\ndoWork();\nexec sql select T.CODE into :x from T;\n/copy api.rpgleinc"
	for _, tt := range []struct {
		code, declarations string
		start              int // line of the damaged statement
		isHeader           bool
	}{
		{"dcl-ds s qualified;\n  x char(", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds s qualified;\n  x packed(11:", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds s qualified;\n  x char(%len(", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds s qualified;\n  x int(10) dim(", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds s qualified;\n  x char(10) inz(", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds s qualified;\n  dcl-subf x char(", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds s;\n  a ind;\n  x char(", "DATA_STRUCTURE S @2-2\nSUBFIELD S/A ind @3-3", 4, false},
		{"dcl-ds s;\n  x char(\n    // comment(\n", "DATA_STRUCTURE S @2-2", 3, false},
		{"dcl-ds *n;\n  a ind;\n  x char(", "SUBFIELD A ind @3-3", 4, false},
		// The header contains its end like that of "dcl-ds s likeds(t) end-ds;".
		{"dcl-ds s qualified dim(", "", 2, true},
		{"dcl-ds *n extname(", "", 2, true},
		{"dcl-ds (", "", 2, true},
	} {
		for _, end := range []string{"end-ds;", "  END-DS s;", "End-ds", "end-Ds // a\n\n  s // b\n"} {
			if !strings.HasSuffix(strings.TrimRight(end, " "), ";") {
				end += "\n;"
			}
			text := freeLine + tt.code + "\n" + end + after
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			line := strings.Count(text, "\n") + 1
			if got, want := describeDeclarations(unit.Declarations), strings.TrimPrefix(tt.declarations+fmt.Sprintf("\nVARIABLE KEEP int(10) @%d-%[1]d", line-3), "\n"); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
			want := fmt.Sprintf("CALLS DOWORK @%[1]d-%[1]d\nREADS T.CODE @%[2]d-%[2]d\nREADS T @%[2]d-%[2]d\nINCLUDES api.rpgleinc @%[3]d-%[3]d", line-2, line-1, line)
			if got := describeReferences(unit.References); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
			last := tt.start
			if tt.isHeader {
				last = line - 4 // the semicolon of end-ds
			}
			if got, want := describeDiagnostics(unit.Diagnostics), fmt.Sprintf("SYNTAX_ERROR@%d-%d %s", tt.start, last, missingParenthesis); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
		}
	}

	open := func(lines string) []string { return []string{"SYNTAX_ERROR@" + lines + " " + missingParenthesis} }
	checkParseFree(t, []parseCase{
		{"nested structure", "dcl-ds a qualified;\n  dcl-ds b;\n    x char(\n  end-ds;\n  y int(10);\nend-ds;\ndcl-s z ind;",
			[]string{"DATA_STRUCTURE A @2-2", "DATA_STRUCTURE A/B @3-3", "SUBFIELD A/Y int(10) @6-6", "VARIABLE Z ind @8-8"}, open("4-4"), nil},
		{"both ends", "dcl-ds a qualified;\n  dcl-ds b;\n    x char(\n  end-ds b;\n  y char(\nend-ds a;\ndcl-s z ind;",
			[]string{"DATA_STRUCTURE A @2-2", "DATA_STRUCTURE A/B @3-3", "VARIABLE Z ind @8-8"}, append(open("4-4"), open("6-6")...), nil},
		{"in a procedure", "dcl-proc p;\n  dcl-ds s;\n    x char(\n  end-ds;\n  dcl-s y ind;\n  a();\nend-proc;\nb();",
			[]string{"PROCEDURE P @2-8", "DATA_STRUCTURE P/S @3-3", "VARIABLE P/Y ind @6-6"}, open("4-4"), []string{"P: RPG@7-7 a ( ) ;", ": RPG@9-9 b ( ) ;"}},
		{"in an unfinished procedure", "dcl-proc p;\n  dcl-ds s;\n    x char(\nend-proc;\nb();",
			[]string{"PROCEDURE P @2-5", "DATA_STRUCTURE P/S @3-3"}, []string{"SYNTAX_ERROR@3-3 The data structure has no end-ds.", "SYNTAX_ERROR@4-4 " + missingParenthesis}, []string{": RPG@6-6 b ( ) ;"}},

		// All of this is still a subtraction.
		{"one line", "x = end-ds;", nil, nil, []string{": RPG@2-2 x = end - ds ;"}},
		{"after an operator", "x = 1 +\n    end-ds;", nil, nil, []string{": RPG@2-3 x = 1 + end - ds ;"}},
		{"only parameter", "x = calculate(\n    end-ds);", nil, nil, []string{": RPG@2-3 x = calculate ( end - ds ) ;"}},
		{"parameter", "x = calculate(\n    end-ds + 1);", nil, nil, []string{": RPG@2-3 x = calculate ( end - ds + 1 ) ;"}},
		{"literal", "x = calculate(\n    'end-ds;');", nil, nil, []string{": RPG@2-3 x = calculate ( 'end-ds;' ) ;"}},
		{"comment", "x = calculate(\n    // end-ds;\n    1);", nil, nil, []string{": RPG@2-4 x = calculate ( 1 ) ;"}},
		{"longer name", "x = calculate(\n    end-ds2);", nil, nil, []string{": RPG@2-3 x = calculate ( end - ds2 ) ;"}},
		{"size", "dcl-ds s;\n  x char(\n    end-ds);\nend-ds;", []string{"DATA_STRUCTURE S @2-2", "SUBFIELD S/X char(end-ds) @3-4"}, nil, nil},
	})
	checkParse(t, []parseCase{{"column-limited source", "       dcl-ds s;\n         x char(\n       end-ds;\n       dcl-s y ind;", []string{"DATA_STRUCTURE S @1-1", "VARIABLE Y ind @4-4"}, open("2-2"), nil}})
}

// ISSUE-119: the same for prototypes, interfaces and enumerations. What follows
// is a statement of its own, and a dcl-c is no constant of the enumeration.
func TestEndOfMembersAfterOpenParenthesis(t *testing.T) {
	const (
		after      = "\ndcl-c K 'REAL';\ndcl-pr runIt extpgm(K);\nend-pr;\ndoWork();"
		procedure  = "dcl-proc p;\n"
		prototype  = "PROTOTYPE Q -> PROGRAM LITERAL(REAL) @2-2\n"
		enumerated = "UNSUPPORTED_SYNTAX@2-2 " + unsupportedEnumeration + "\n"
	)
	for _, tt := range []struct {
		code, end, declarations, diagnostics string
		start                                int // line of the damaged statement
		isHeader                             bool
	}{
		{"dcl-pr q extpgm('REAL');\n  x char(", "pr", prototype, "", 3, false},
		{"dcl-pr q extpgm('REAL');\n  a ind;\n  x packed(11:", "pr", prototype, "", 4, false},
		{"dcl-pr q extpgm('REAL');\n  x char(%len((", "pr", prototype, "", 3, false},
		{"dcl-pr q extpgm('REAL');\n  dcl-parm x char(", "pr", prototype, "", 3, false},
		{"dcl-pr q extpgm('REAL');\n  x char(\n  // end-pr;\n", "pr", prototype, "", 3, false},
		{"dcl-pr q extpgm(", "pr", "", "", 2, true},
		{"dcl-pr (", "pr", "", "", 2, true},
		{"dcl-pi *n;\n  x char(", "pi", "", "", 3, false},
		{"dcl-pi main extpgm('A');\n  a ind;\n  x char(%len(", "pi", "PARAMETER A ind @3-3\n", "", 4, false},
		{"dcl-pi *n extpgm(", "pi", "", "", 2, true},
		{"dcl-enum e qualified;\n  x const(", "enum", "", enumerated, 3, false},
		{"dcl-enum e;\n  a 1;\n  dcl-c x const((1 +", "enum", "", enumerated, 4, false},
		{"dcl-enum e;\n  x (", "enum", "", enumerated, 3, false},
		{"dcl-enum e like(", "enum", "", "", 2, true},
	} {
		word := "end-" + tt.end
		for _, end := range []string{word + ";", "  " + strings.ToUpper(word) + " q;", "End-" + tt.end + "\n;", "\n// a\n" + word + " // a\n\n  q...\n  r // b\n;"} {
			text := freeLine + tt.code + "\n" + end + after
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			line := strings.Count(text, "\n") + 1
			if got, want := describeDeclarations(unit.Declarations), tt.declarations+fmt.Sprintf("CONSTANT K = LITERAL(REAL) @%d-%[1]d\nPROTOTYPE RUNIT -> PROGRAM SYMBOL(K) @%[2]d-%[2]d", line-3, line-2); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
			if got, want := describeReferences(unit.References), fmt.Sprintf("CALLS DOWORK @%d-%[1]d", line); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
			last := tt.start
			if tt.isHeader {
				last = line - 4 // the semicolon of the end
			}
			if got, want := describeDiagnostics(unit.Diagnostics), tt.diagnostics+fmt.Sprintf("SYNTAX_ERROR@%d-%d %s", tt.start, last, missingParenthesis); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
		}
	}

	open := func(lines string) []string { return []string{"SYNTAX_ERROR@" + lines + " " + missingParenthesis} }
	checkParseFree(t, []parseCase{
		{"interface of a procedure", procedure + "  dcl-pi *n;\n    x char(\n  end-pi;\n  dcl-s y ind;\n  a();\nend-proc;\nb();",
			[]string{"PROCEDURE P @2-8", "VARIABLE P/Y ind @6-6"}, open("4-4"), []string{"P: RPG@7-7 a ( ) ;", ": RPG@9-9 b ( ) ;"}},
		{"prototype in a procedure", procedure + "  dcl-pr q extpgm('Q');\n    x char(\n  end-pr;\n  dcl-c K 1;\nend-proc;",
			[]string{"PROCEDURE P @2-7", "PROTOTYPE P/Q -> PROGRAM LITERAL(Q) @3-3", "CONSTANT P/K @6-6"}, open("4-4"), nil},
		{"enumeration in a procedure", procedure + "  dcl-enum e;\n    x const(\n  end-enum e;\n  dcl-c K 1;\nend-proc;",
			[]string{"PROCEDURE P @2-7", "CONSTANT P/K @6-6"}, append([]string{"UNSUPPORTED_SYNTAX@3-3 " + unsupportedEnumeration}, open("4-4")...), nil},
		{"next procedure", "dcl-pr q;\n  x char(\nend-pr;\ndcl-proc p;\n  a();\nend-proc;",
			[]string{"PROTOTYPE Q -> PROCEDURE LITERAL(Q) @2-2", "PROCEDURE P @5-7"}, open("3-3"), []string{"P: RPG@6-6 a ( ) ;"}},
		{"end of another block", "dcl-pr q;\n  x char(\nend-pi;\nend-pr;", []string{"PROTOTYPE Q -> PROCEDURE LITERAL(Q) @2-2"},
			append(open("3-3"), "SYNTAX_ERROR@4-4 The procedure interface has no start."), nil},
		{"after a statement", "x = f(\nend-pr;\na();", nil, append(open("2-2"), "SYNTAX_ERROR@3-3 The prototype has no start."), []string{": RPG@4-4 a ( ) ;"}},

		// All of this is still a subtraction.
		{"one line", "x = end-pr;", nil, nil, []string{": RPG@2-2 x = end - pr ;"}},
		{"after an operator", "x = 1 +\n    end-enum;", nil, nil, []string{": RPG@2-3 x = 1 + end - enum ;"}},
		{"only parameter", "x = calculate(\n    end-pi);", nil, nil, []string{": RPG@2-3 x = calculate ( end - pi ) ;"}},
		{"parameter", "x = calculate(\n    end-pr + 1);", nil, nil, []string{": RPG@2-3 x = calculate ( end - pr + 1 ) ;"}},
		{"literal", "x = calculate(\n    'end-enum;');", nil, nil, []string{": RPG@2-3 x = calculate ( 'end-enum;' ) ;"}},
		{"comment", "x = calculate(\n    // end-pr;\n    1);", nil, nil, []string{": RPG@2-4 x = calculate ( 1 ) ;"}},
		{"longer name", "x = calculate(\n    end-pr2);", nil, nil, []string{": RPG@2-3 x = calculate ( end - pr2 ) ;"}},
	})
	checkParse(t, []parseCase{{"column-limited source", "       dcl-pr q;\n         x char(\n       end-pr;\n       dcl-s y ind;", []string{"PROTOTYPE Q -> PROCEDURE LITERAL(Q) @1-1", "VARIABLE Y ind @4-4"}, open("2-2"), nil}})
}

func openParameters(count int) string {
	return freeLine + strings.Repeat("dcl-pr p;\n  x char(\nend-pr;\n", count)
}

func openConstants(count int) string {
	return freeLine + strings.Repeat("dcl-enum e;\n  x const(\nend-enum;\n", count)
}

func openSubfields(count int) string {
	return freeLine + strings.Repeat("dcl-ds s;\n  x char(\nend-ds;\n", count)
}

// oneOpenParenthesisOfStructures has many places where the rest of the text
// decides whether end-ds ends a data structure.
func oneOpenParenthesisOfStructures(count int) string {
	return freeLine + "y = (\n" + strings.Repeat("end-ds // a\n// b\n +\n", count) + "1);"
}

func openParentheses(count int) string {
	return freeLine + strings.Repeat("dcl-proc p;\n  y = fn(\nend-proc;\n", count)
}

func missingNames(count int) string {
	return freeLine + strings.Repeat("dcl-proc\n  helper();\nend-proc;\n", count)
}

// oneOpenParenthesis has many places where the rest of the text decides
// whether end-proc ends a procedure.
func oneOpenParenthesis(count int) string {
	return freeLine + "y = (\n" + strings.Repeat("end-proc // a\n// b\n +\n", count) + "1);"
}
