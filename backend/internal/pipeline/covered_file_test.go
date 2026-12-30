package pipeline

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// inEveryBranch is the text for a file that is declared in all branches of a
// block. An other line cannot be named, because none of them always counts.
const inEveryBranch = `File "X" is already declared in every branch of the preceding conditional block. This declaration is ignored.`

// ISSUE-123: whichever branch of a block with an /else counts, a file that all
// of them declare exists after the block. The comments tell what is expected:
// "used", "line N" for a duplicate of the declaration in this line, or "every
// branch" for one of several declarations.
func TestFilesInEveryBranch(t *testing.T) {
	declare := func(comment string) string { return "dcl-f X disk(80) extfile('T');  // " + comment + "\n" }
	const (
		when, elseWhen, otherwise, end = "/if defined(A)\n", "/elseif defined(B)\n", "/else\n", "/endif\n"
		every                          = "every branch"
	)
	used := declare("used")
	for _, tt := range []struct{ name, code string }{
		{"1 no else", when + used + end + used},
		{"2 empty else", when + used + otherwise + end + used},
		{"3 both branches", when + used + otherwise + used + end + declare(every)},
		{"4 three branches", when + used + elseWhen + used + otherwise + used + end + declare(every)},
		{"5 first of three branches without it", when + elseWhen + used + otherwise + used + end + used},
		{"5 second of three branches without it", when + used + elseWhen + otherwise + used + end + used},
		{"5 last of three branches without it", when + used + elseWhen + used + otherwise + end + used},
		{"5 three branches without else", when + used + elseWhen + used + elseWhen + used + end + used},
		{"6 other names", when + used + otherwise + "dcl-f Y printer;\n" + end + used + "dcl-f Y printer; // used\n"},
		{"7 nested", when + when + used + otherwise + used + end + otherwise + used + end + declare(every)},
		{"7 nested in all branches", when + when + used + otherwise + used + end + elseWhen + when + used + otherwise + used + end + otherwise + when + used + otherwise + used + end + end + declare(every)},
		{"7 after the inner block", when + when + used + otherwise + used + end + declare(every) + otherwise + used + end + declare(every)},
		{"7 only the inner block", when + when + used + otherwise + used + end + declare(every) + end + used},
		{"8 nested without else", when + when + used + end + otherwise + used + end + used},
		{"8 nested with an empty branch", when + when + used + otherwise + end + otherwise + used + end + used},
		{"8 nested and next to it", when + when + used + end + used + otherwise + used + end + declare(every)},
		{"9 before the block", used + when + declare("line 2") + otherwise + end + declare("line 2")},
		{"10 repeated in each branch", when + used + declare("line 3") + otherwise + used + declare("line 6") + end + declare(every)},
		{"10 repeated afterwards", when + used + otherwise + used + end + declare(every) + declare(every)},
		{"11 other case", when + strings.Replace(used, "X", "x", 1) + otherwise + used + end + strings.Replace(declare(every), "X", "x", 1)},
		{"12 other devices", when + "dcl-f X workstn; // used\n" + otherwise + "dcl-f X printer; // used\n" + end + declare(every)},
		{"12 display file afterwards", when + "dcl-f X workstn; // used\n" + otherwise + "dcl-f X printer; // used\n" + end + "dcl-f X workstn; // every branch\n"},
		{"13 damaged declaration", when + used + otherwise + "dcl-f X wrong;\n" + end + used},
		{"14 no end", when + used + otherwise + used + declare("line 5") + when + used},
		{"14 no end of the inner block", when + when + used + otherwise + used + end + used},
		{"14 two else", when + used + otherwise + used + otherwise + used + end + used},
		{"14 no start", used + otherwise + used + end + used},
		{"17 blocks after each other", when + used + end + when + used + end + used},
		{"17 opposite conditions", when + used + end + "/if not defined(A)\n" + used + end + used},
		{"17 else in the second block", when + used + end + when + otherwise + used + end + used},
		{"17 in a later block", when + used + otherwise + used + end + when + declare(every) + otherwise + declare(every) + end + declare(every)},
		{"17 covered by the second block", when + used + end + when + used + otherwise + used + end + declare(every)},
	} {
		for _, place := range []struct{ name, path, before, after string }{
			{"program", "APP.rpgle", "", ""},
			{"15 procedure", "APP.rpgle", "dcl-proc p;\n", "end-proc;"},
			{"16 copybook", "F.rpgleinc", "", ""},
		} {
			t.Run(tt.name+", "+place.name, func(t *testing.T) {
				text := "**FREE\n" + place.before + tt.code + place.after
				result := resolveFiles(t, map[string]string{"APP.rpgle": "**FREE\n/copy F.rpgleinc", place.path: text})
				var want, got []string
				references := 0
				for i, line := range strings.Split(text, "\n") {
					_, comment, _ := strings.Cut(line, "// ")
					if comment == "used" && strings.Contains(line, "extfile") {
						references++
					}
					if number, isOne := strings.CutPrefix(comment, "line "); isOne {
						first, err := strconv.Atoi(number) // in the code without the procedure
						noError(t, err)
						want = append(want, fmt.Sprintf(`%d "X" is already declared in line %d. Only the first declaration is used.`, i+1, first+strings.Count(place.before, "\n")))
					} else if comment == every {
						want = append(want, fmt.Sprintf("%d %s", i+1, inEveryBranch))
					}
				}
				for _, d := range result.Diagnostics {
					if d.Code == model.DiagnosticDuplicateDeclaration {
						got = append(got, fmt.Sprintf("%d %s", d.Location.StartLine, d.Message))
						if !d.MayHideDependencies {
							t.Error("the result is taken for complete")
						}
					}
				}
				if !slices.Equal(got, want) {
					t.Errorf("%s\ngot\n%s\nwant\n%s", text, strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
				for _, d := range result.Dependencies {
					if d.Type == model.DependencyReferences {
						references--
					}
				}
				if references != 0 {
					t.Errorf("%s\n%d references are missing", text, references)
				}
			})
		}
	}
}

// A file in a procedure has nothing to do with one outside.
func TestScopesOfFilesInEveryBranch(t *testing.T) {
	const both = "/if defined(A)\ndcl-f X workstn;\n/else\ndcl-f X printer;\n/endif\n"
	const native, conditional = " UNSUPPORTED_NATIVE_IO", ":2 CONDITIONAL_COMPILATION"
	checkFragments(t, []fragmentCase{
		{name: "15 procedure after it", files: map[string]string{"APP.rpgle": both + "dcl-proc p;\ndcl-f X;\nend-proc;"},
			want: "procedure:APP.P REFERENCES table:X APP.rpgle:8\nAPP.rpgle" + conditional + "\nAPP.rpgle:8" + native},
		{name: "15 procedure before it", files: map[string]string{"APP.rpgle": "dcl-proc p;\n" + both + "end-proc;\ndcl-proc q;\ndcl-f X;\nend-proc;"},
			want: "procedure:APP.Q REFERENCES table:X APP.rpgle:10\nAPP.rpgle:3 CONDITIONAL_COMPILATION\nAPP.rpgle:10" + native},
		{name: "15 one procedure in each branch", files: map[string]string{"APP.rpgle": "/if defined(A)\ndcl-proc p;\ndcl-f X;\nend-proc;\n/else\ndcl-proc q;\ndcl-f X;\nend-proc;\n/endif\ndcl-f X;"},
			want: "procedure:APP.P REFERENCES table:X APP.rpgle:4\nprocedure:APP.Q REFERENCES table:X APP.rpgle:8\nprogram:APP REFERENCES table:X APP.rpgle:11\nAPP.rpgle" + conditional +
				"\nAPP.rpgle:4" + native + "\nAPP.rpgle:8" + native + "\nAPP.rpgle:11" + native},
		{name: "16 copybook and program", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc\ndcl-f X;", "F.rpgleinc": both},
			want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nprogram:APP REFERENCES table:X APP.rpgle:3\nAPP.rpgle:3" + native + "\nF.rpgleinc" + conditional},
	})
}

// The projects of the review.
func TestImpactOfFilesInEveryBranch(t *testing.T) {
	const both = "**FREE\n/if defined(OLD)\ndcl-f X workstn;\n/else\ndcl-f X printer;\n/endif\n"
	target := "table:ORDERS"
	result, err := Analyze(writeProject(t, map[string]string{"APP.sqlrpgle": both + "dcl-f X disk(80) extfile('ARCHIVE/ORDERS');\nexec sql delete from ORDERS where A = 1;\n"}), Options{Target: &target})
	noError(t, err)
	var got []string
	for _, e := range result.Tables {
		got = append(got, e.ID)
	}
	for _, e := range result.Columns {
		got = append(got, e.ID)
	}
	for _, d := range result.Dependencies {
		got = append(got, fmt.Sprintf("%s %s %s %d", d.Type, d.Target, d.Resolution, d.Evidence.StartLine))
	}
	for _, d := range result.Diagnostics {
		got = append(got, fmt.Sprintf("%s %d", d.Code, d.Location.StartLine))
	}
	for _, item := range result.Impact.Items {
		got = append(got, fmt.Sprintf("affected %s", item.EntityID))
	}
	want := []string{"table:ORDERS", "column:ORDERS.A", "REFERENCES column:ORDERS.A EXACT 8", "DELETES table:ORDERS EXACT 8",
		"CONDITIONAL_COMPILATION 2", "DUPLICATE_DECLARATION 7", "UNSUPPORTED_NATIVE_IO 7", "affected program:APP"}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || result.Impact.Complete {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	target = "program:APP"
	result, err = Analyze(writeProject(t, map[string]string{"APP.rpgle": both + "dcl-f X workstn;\n"}), Options{Target: &target})
	noError(t, err)
	if d := result.Diagnostics; len(d) != 2 || d[1].Code != model.DiagnosticDuplicateDeclaration || d[1].Message != inEveryBranch || result.Impact.Complete {
		t.Errorf("got %+v, complete %t", d, result.Impact.Complete)
	}
}
