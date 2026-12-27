package rpgle

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

// BenchmarkDamagedHeaders must take time and memory in proportion to the
// number of blocks.
func BenchmarkDamagedHeaders(b *testing.B) {
	for _, count := range []int{1000, 2000, 4000, 8000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) { benchmarkParse(b, damagedHeaders(count)) })
	}
}

func TestDamagedHeadersGrow(t *testing.T) {
	const factor = 8
	measure := func(count int) (time.Duration, int64) {
		text := damagedHeaders(count)
		result := testing.Benchmark(func(b *testing.B) { benchmarkParse(b, text) })
		return time.Duration(result.NsPerOp()), result.AllocedBytesPerOp()
	}
	if unit := Parse(sourceFile("a.rpgle"), damagedHeaders(1000)); len(unit.Diagnostics) != 1000 || len(unit.Declarations) != 0 {
		t.Fatalf("got %d diagnostics and %d declarations", len(unit.Diagnostics), len(unit.Declarations))
	}
	smallTime, smallMemory := measure(1000)
	largeTime, largeMemory := measure(1000 * factor)
	if largeMemory > 2*factor*smallMemory || largeTime > 100*time.Millisecond && largeTime > 3*factor*smallTime {
		t.Errorf("%v and %d bytes, but %v and %d bytes for %d times the size", smallTime, smallMemory, largeTime, largeMemory, factor)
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
