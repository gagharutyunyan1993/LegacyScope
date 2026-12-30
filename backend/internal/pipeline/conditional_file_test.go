package pipeline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// file returns a dcl-f whose comment says whether it counts: "used" or
// "duplicate".
func file(table int, comment string) string {
	return fmt.Sprintf("dcl-f X disk(80) extfile('T%d'); // %s\n", table, comment)
}

// ISSUE-120: conditions are not evaluated, so a file is only a duplicate if an
// earlier one is there whenever it is there itself. The comments in the code
// tell what is expected.
func TestFilesInConditionalBranches(t *testing.T) {
	const (
		one, two, three, four, five, six = 1, 2, 3, 4, 5, 6
		used, duplicate                  = "used", "duplicate"
		when, elseWhen, otherwise, end   = "/if defined(A)\n", "/elseif defined(B)\n", "/else\n", "/endif\n"
	)
	for _, tt := range []struct{ name, code string }{
		{"two branches", when + file(one, used) + otherwise + file(two, used) + end},
		{"three branches", when + file(one, used) + elseWhen + file(two, used) + otherwise + file(three, used) + end},
		{"many branches", when + file(one, used) + elseWhen + file(two, used) + elseWhen + file(three, used) + elseWhen + file(four, used) + end},
		{"the same table", when + file(one, used) + otherwise + file(one, used) + end},
		{"duplicate in the first branch", when + file(one, used) + file(two, duplicate) + otherwise + file(three, used) + end},
		{"duplicate in the last branch", when + file(one, used) + otherwise + file(two, used) + file(three, duplicate) + end},
		{"duplicates in every branch", when + file(one, used) + file(two, duplicate) + elseWhen + file(three, used) + file(four, duplicate) + otherwise + file(five, used) + file(six, duplicate) + end},
		{"nested in a branch with a file", when + file(one, used) + when + file(two, duplicate) + otherwise + file(three, duplicate) + end + file(four, duplicate) + otherwise + file(five, used) + when + file(six, duplicate) + end + end},
		{"nested before a file", when + when + file(one, used) + otherwise + file(two, used) + end + file(three, duplicate) + file(four, duplicate) + end + file(five, used)},
		{"nested in both branches", when + when + file(one, used) + end + otherwise + when + file(two, used) + otherwise + file(three, used) + end + end},
		{"two blocks", when + file(one, used) + end + when + file(two, used) + file(three, duplicate) + end},
		{"two blocks in a branch", when + when + file(one, used) + end + when + file(two, used) + end + otherwise + file(three, used) + end},
		{"before the block", file(one, used) + when + file(two, duplicate) + otherwise + file(three, duplicate) + end + file(four, duplicate)},
		{"after the block", when + file(one, used) + end + file(two, used) + file(three, duplicate)},
		{"after both branches", when + file(one, used) + otherwise + file(two, used) + end + file(three, duplicate) + when + file(four, duplicate) + end},
		{"only one branch", when + file(one, used) + end},
		{"empty branches", when + otherwise + end + file(one, used) + when + end + file(two, duplicate)},
		{"other spelling", "/IF NOT DEFINED(A) // a\n" + file(one, used) + "  /ElseIf Defined(B)\n" + file(two, used) + " /ELSE // b\n" + file(three, used) + "/EndIf\n" + file(four, duplicate)},
		{"directives without branches", "/define A\n" + file(one, used) + "/undefine A\n" + file(two, duplicate) + "/eof\n" + file(three, duplicate)},
		{"end of the file in a branch", when + file(one, used) + "/eof\n" + end + file(two, used)},
		{"directives in a statement", "dcl-f Y workstn;\nx = 1 +\n" + when + "  2;\n" + file(one, used) + otherwise + "  3;\n" + file(two, used) + end},

		// If the directives do not fit together, nobody knows which branch a
		// declaration is in. Only those without a directive between them are
		// compared.
		{"no start", file(one, used) + file(two, duplicate) + otherwise + file(three, used) + file(four, duplicate) + end + file(five, used)},
		{"only an end", file(one, used) + end + file(two, used)},
		{"no start before another branch", file(one, used) + elseWhen + file(two, used) + end},
		{"no end", file(one, used) + when + file(two, used) + file(three, duplicate) + otherwise + file(four, used)},
		{"no end of the inner block", when + file(one, used) + when + file(two, used) + end + file(three, used)},
		{"two ends", when + file(one, used) + end + file(two, used) + end + file(three, used)},
		{"two last branches", when + file(one, used) + otherwise + file(two, used) + otherwise + file(three, used) + end},
		{"a branch after the last one", when + file(one, used) + otherwise + file(two, used) + elseWhen + file(three, used) + end},
	} {
		for _, place := range []struct{ name, path, before, after, source string }{
			{"program", "APP.rpgle", "", "", "program:APP"},
			{"procedure", "APP.rpgle", "dcl-proc p;\n", "\nend-proc;", "procedure:APP.P"},
			{"copybook", "F.rpgleinc", "", "", "file:F.rpgleinc"},
		} {
			t.Run(tt.name+" in a "+place.name, func(t *testing.T) {
				text := "**FREE\n" + place.before + tt.code + place.after
				files := map[string]string{"APP.rpgle": "**FREE\n/copy F.rpgleinc", place.path: text}
				var dependencies, diagnostics []string
				if place.name == "copybook" {
					dependencies = append(dependencies, "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2")
				}
				report := func(line int, codes ...string) {
					for _, code := range codes {
						diagnostics = append(diagnostics, fmt.Sprintf("%s:%d %s", place.path, line, code))
					}
				}
				isConditional := false
				for i, line := range strings.Split(text, "\n") {
					at := i + 1
					if strings.HasPrefix(strings.TrimSpace(line), "/") && !isConditional {
						isConditional = true
						report(at, "CONDITIONAL_COMPILATION")
					}
					if strings.HasSuffix(line, "// "+used) {
						dependencies = append(dependencies, fmt.Sprintf("%s REFERENCES table:%s %s:%d", place.source, strings.Split(line, "'")[1], place.path, at))
						report(at, "UNSUPPORTED_NATIVE_IO")
					} else if strings.HasSuffix(line, "// "+duplicate) {
						report(at, "DUPLICATE_DECLARATION", "UNSUPPORTED_NATIVE_IO")
					}
				}
				slices.Sort(dependencies)
				got := describeResult(resolveFiles(t, files))
				if want := strings.Join(append(dependencies, diagnostics...), "\n"); got != want {
					t.Errorf("%s\ngot\n%s\nwant\n%s", text, got, want)
				}
			})
		}
	}
}

func TestKindsOfFilesInConditionalBranches(t *testing.T) {
	const (
		native = "UNSUPPORTED_NATIVE_IO"
		app    = "program:APP REFERENCES table:"
	)
	branches := func(first, second string) map[string]string {
		return map[string]string{"APP.rpgle": "/if defined(A)\n" + first + "\n/else\n" + second + "\n/endif"}
	}
	expect := func(dependencies string, diagnostics ...string) string {
		lines := []string{dependencies, "APP.rpgle:2 CONDITIONAL_COMPILATION"}
		for _, d := range diagnostics {
			lines = append(lines, "APP.rpgle:"+d)
		}
		return strings.TrimSpace(strings.Join(lines, "\n"))
	}
	withConstants := branches("dcl-f X disk(80) extfile(ONE);", "dcl-f X disk(80) extfile(TWO);")
	withConstants["APP.rpgle"] += "\n/copy C.rpgleinc"
	withConstants["C.rpgleinc"] = "dcl-c ONE 'T1';\ndcl-c TWO 'T2';"
	withQuery := branches("dcl-f X disk(80) extfile('ONE/T');", "dcl-f X disk(80) extfile('TWO/T');")
	withQuery["OTHER.sqlrpgle"] = "exec sql select * from TWO.T;\nexec sql select * from T;"
	checkFragments(t, []fragmentCase{
		{name: "extdesc", files: branches("dcl-f X extdesc('T1') extfile(*extdesc);", "dcl-f X extdesc('T2') extfile(*extdesc);"), want: expect(app+"T1 APP.rpgle:3\n"+app+"T2 APP.rpgle:5", "3 "+native, "5 "+native)},
		{name: "extfile", files: branches("dcl-f X extfile('T1');", "dcl-f X extfile('T2');"),
			want: expect(app+"T1 APP.rpgle:3\n"+app+"T2 APP.rpgle:5\n"+app+"X APP.rpgle:3\n"+app+"X APP.rpgle:5", "3 "+native, "5 "+native)},
		{name: "constants", files: withConstants, want: expect("program:APP INCLUDES file:C.rpgleinc APP.rpgle:7\n"+app+"T1 APP.rpgle:3\n"+app+"T2 APP.rpgle:5", "3 "+native, "5 "+native)},
		{name: "name known at run time", files: branches("dcl-f X disk(80) extfile(name);", "dcl-f X disk(80) extfile('T2');\ndcl-s name char(10);"), want: expect(app+"T2 APP.rpgle:5", "3 DYNAMIC_FILE", "3 "+native, "5 "+native)},
		{name: "display and table", files: branches("dcl-f X workstn;", "dcl-f X;"), want: expect(app+"X APP.rpgle:5", "5 "+native)},
		{name: "table and printer", files: branches("dcl-f X disk;", "dcl-f X printer;\ndcl-f X disk;"), want: expect(app+"X APP.rpgle:3", "3 "+native, "6 DUPLICATE_DECLARATION", "6 "+native)},
		{name: "template and table", files: branches("dcl-f X disk template;", "dcl-f X;"), want: expect(app+"X APP.rpgle:5", "3 UNSUPPORTED_SYNTAX", "5 "+native)},
		{name: "schemas", files: withQuery, want: expect(`program:APP REFERENCES table:ONE.T APP.rpgle:3
program:APP REFERENCES table:TWO.T APP.rpgle:5
program:OTHER READS table:ONE.T OTHER.sqlrpgle:3 ?
program:OTHER READS table:T OTHER.sqlrpgle:3 ?
program:OTHER READS table:TWO.T OTHER.sqlrpgle:2
program:OTHER READS table:TWO.T OTHER.sqlrpgle:3 ?`, "3 "+native, "5 "+native) + "\nOTHER.sqlrpgle:3 AMBIGUOUS_REFERENCE"},
		{name: "damaged file in the first branch", files: branches("dcl-f X wrong;", "dcl-f X;\ndcl-f X;"), want: expect(app+"X APP.rpgle:5", "3 SYNTAX_ERROR", "5 "+native, "6 DUPLICATE_DECLARATION", "6 "+native)},
		// Nothing changes for all other declarations.
		{name: "variables", files: branches("dcl-s X char(1);", "dcl-s X char(2);"), want: expect("", "5 DUPLICATE_DECLARATION"), variables: "APP.X VARIABLE char(1) APP.rpgle:3"},
		{name: "procedures", files: branches("dcl-proc p;\ndcl-f X;\nend-proc;", "dcl-proc p;\ndcl-f X;\nend-proc;"),
			want: expect("procedure:APP.P REFERENCES table:X APP.rpgle:4", "4 "+native, "7 DUPLICATE_DECLARATION", "8 "+native)},
	})
}

// The project of the review.
func TestImpactOfConditionalFiles(t *testing.T) {
	files := map[string]string{
		"APP.rpgle":  "**FREE\n/if defined(OLD)\ndcl-f X disk(80) extfile('T1');\n/else\ndcl-f X disk(80) extfile('T2');\n/endif\n",
		"X.sqlrpgle": "**FREE\nexec sql SELECT * FROM T2;\n",
	}
	project := writeProject(t, files)
	for target, want := range map[string]string{"table:T1": "[program:APP 1]", "table:T2": "[program:APP 1 program:X 1]"} {
		result, err := Analyze(project, Options{Target: &target})
		noError(t, err)
		var items []string
		for _, item := range result.Impact.Items {
			items = append(items, fmt.Sprintf("%s %d", item.EntityID, item.Distance))
		}
		if got := fmt.Sprint(items); got != want || result.Impact.Complete {
			t.Errorf("%s: got %s, complete %t; want %s", target, got, result.Impact.Complete, want)
		}
		counts := map[string]int{"tables": len(result.Tables)}
		for _, d := range result.Dependencies {
			counts[string(d.Type)]++
		}
		for _, d := range result.Diagnostics {
			counts[string(d.Code)]++
		}
		if want := map[string]int{"tables": 2, "REFERENCES": 2, "READS": 1, "CONDITIONAL_COMPILATION": 1, "UNSUPPORTED_NATIVE_IO": 2}; !maps.Equal(counts, want) {
			t.Errorf("got %v, want %v", counts, want)
		}
	}
}
