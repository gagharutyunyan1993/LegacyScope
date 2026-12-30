package pipeline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// The constants of an enumeration are not analyzed. If they stand in a copybook,
// they must not take the place of a real constant with the same name.
const (
	enumeration = `dcl-enum colors qualified;
  /copy F.rpgleinc
end-enum;`
	callsK = `
/copy G.rpgleinc
dcl-pr runIt extpgm(K);
end-pr;
runIt();`
)

// constantFiles returns a project with two programs that a constant can name.
func constantFiles(files map[string]string) map[string]string {
	all := map[string]string{"G.rpgleinc": "dcl-c K const('REAL');", "REAL.rpgle": "return;", "TARGET.rpgle": "return;"}
	maps.Copy(all, files)
	return all
}

const realK = "@G.rpgleinc:K CONSTANT - G.rpgleinc:2"

// ISSUE-115
func TestEnumerationInCopybook(t *testing.T) {
	const wantAPP = `
program:APP CALLS program:REAL APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
program:APP INCLUDES file:G.rpgleinc APP.rpgle:5
APP.rpgle:2 UNSUPPORTED_SYNTAX`
	var tests []fragmentCase
	for _, tt := range []struct{ name, constants string }{
		{"const", "dcl-c K const('TARGET');"},
		{"without const", "dcl-c K 'TARGET';"},
		{"several", "dcl-c J const('REAL');\ndcl-c K const('TARGET');\ndcl-c L 'OTHER';"},
		{"with and without dcl-c", "small 1;\ndcl-c K const('TARGET');\nlarge 'L';"},
		{"without dcl-c", "K 'TARGET';"},
		{"comments and empty lines", "\n// K\n\ndcl-c K const('TARGET'); // the only one\n\n"},
		{"on several lines", "dcl-c K\n  const('TARGET');"},
	} {
		tests = append(tests, fragmentCase{name: tt.name, files: constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": tt.constants}), want: wantAPP, variables: realK})
	}
	through := func(files string) string {
		return files + strings.TrimSpace(wantAPP)
	}
	inProcedure := "dcl-proc p;\n" + enumeration + callsK + "\nend-proc;"
	tests = append(tests, []fragmentCase{
		{name: "column-limited", files: constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": "       dcl-c K const('TARGET');"}), want: wantAPP, variables: realK},
		{name: "through a copybook", files: constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": "/copy H.rpgleinc", "H.rpgleinc": "dcl-c K const('TARGET');"}),
			want: through("file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:2\n"), variables: realK},
		{name: "through two copybooks", files: constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": "/copy H.rpgleinc", "H.rpgleinc": "dcl-c J 1;\n/copy I.rpgleinc", "I.rpgleinc": "dcl-c K const('TARGET');"}),
			want: through("file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:2\nfile:H.rpgleinc INCLUDES file:I.rpgleinc H.rpgleinc:3\n"), variables: realK},
		{name: "not qualified", files: constantFiles(map[string]string{"APP.rpgle": strings.ReplaceAll(enumeration, " qualified", "") + callsK, "F.rpgleinc": "dcl-c K const('TARGET');"}), want: wantAPP, variables: realK},
		{name: "in a procedure", files: constantFiles(map[string]string{"APP.rpgle": inProcedure, "F.rpgleinc": "dcl-c K const('TARGET');"}), want: `
procedure:APP.P CALLS program:REAL APP.rpgle:9
procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:4
procedure:APP.P INCLUDES file:G.rpgleinc APP.rpgle:6
APP.rpgle:3 UNSUPPORTED_SYNTAX`, variables: realK},
		{name: "the constant is in the program", files: constantFiles(map[string]string{"APP.rpgle": enumeration + strings.ReplaceAll(callsK, "/copy G.rpgleinc", "dcl-c K const('REAL');"), "F.rpgleinc": "dcl-c K const('TARGET');"}), want: `
program:APP CALLS program:REAL APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
APP.rpgle:2 UNSUPPORTED_SYNTAX`, variables: "@G.rpgleinc:K CONSTANT - G.rpgleinc:2\nAPP.K CONSTANT - APP.rpgle:5"},
		{name: "no other constant", files: map[string]string{"APP.rpgle": enumeration + strings.ReplaceAll(callsK, "/copy G.rpgleinc", ""), "F.rpgleinc": "dcl-c K const('TARGET');", "TARGET.rpgle": "return;"}, want: `
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
APP.rpgle:2 UNSUPPORTED_SYNTAX
APP.rpgle:8 UNKNOWN_SYMBOL`, variables: "none"},
		{name: "in an enumeration and outside", files: constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": "dcl-c K const('TARGET');", "OTHER.rpgle": strings.ReplaceAll(callsK[1:], "G.", "F.")}), want: `
program:APP CALLS program:REAL APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
program:APP INCLUDES file:G.rpgleinc APP.rpgle:5
program:OTHER CALLS program:TARGET OTHER.rpgle:5
program:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:2
APP.rpgle:2 UNSUPPORTED_SYNTAX`, variables: "@F.rpgleinc:K CONSTANT - F.rpgleinc:2\n" + realK},
		{name: "in both ways in one program", files: constantFiles(map[string]string{"APP.rpgle": enumeration + strings.ReplaceAll(callsK, "G.", "F."), "F.rpgleinc": "dcl-c K const('TARGET');"}), want: `
program:APP CALLS program:TARGET APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
program:APP INCLUDES file:F.rpgleinc APP.rpgle:5
APP.rpgle:2 UNSUPPORTED_SYNTAX`},
		{name: "in enumerations of two programs", files: constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": "dcl-c K const('TARGET');", "OTHER.rpgle": enumeration + callsK}),
			want: `
program:APP CALLS program:REAL APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
program:APP INCLUDES file:G.rpgleinc APP.rpgle:5
program:OTHER CALLS program:REAL OTHER.rpgle:8
program:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:3
program:OTHER INCLUDES file:G.rpgleinc OTHER.rpgle:5
APP.rpgle:2 UNSUPPORTED_SYNTAX
OTHER.rpgle:2 UNSUPPORTED_SYNTAX`, variables: realK},
		{name: "extproc", files: map[string]string{"APP.rpgle": enumeration + strings.ReplaceAll(callsK, "extpgm", "extproc"), "F.rpgleinc": "dcl-c K const('TARGET');", "G.rpgleinc": "dcl-c K const('REAL');",
			"LIB.rpgle": "dcl-proc real export;\nend-proc;\ndcl-proc target export;\nend-proc;"}, want: `
program:APP CALLS procedure:LIB.REAL APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
program:APP INCLUDES file:G.rpgleinc APP.rpgle:5
APP.rpgle:2 UNSUPPORTED_SYNTAX`},
		{name: "name of a file", files: map[string]string{"APP.rpgle": enumeration + "\n/copy G.rpgleinc\ndcl-f data disk(80) extfile(K);", "F.rpgleinc": "dcl-c K const('TARGET');", "G.rpgleinc": "dcl-c K const('REAL');"}, want: `
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
program:APP INCLUDES file:G.rpgleinc APP.rpgle:5
program:APP REFERENCES table:REAL APP.rpgle:6
APP.rpgle:2 UNSUPPORTED_SYNTAX
APP.rpgle:6 UNSUPPORTED_NATIVE_IO`},
		{name: "not included", files: map[string]string{"F.rpgleinc": "dcl-c K const('TARGET');"}, want: "", variables: "@F.rpgleinc:K CONSTANT - F.rpgleinc:2"},
		{name: "only a structure cannot contain it", files: map[string]string{"APP.rpgle": "dcl-ds s;\n/copy F.rpgleinc\nend-ds;", "F.rpgleinc": "dcl-c K const('TARGET');"},
			want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:3\nAPP.rpgle:3 SYNTAX_ERROR"},
	}...)
	checkFragments(t, tests)
}

// The project in which ISSUE-115 was found.
func TestImpactOfEnumeration(t *testing.T) {
	files := constantFiles(map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": "dcl-c K const('TARGET');"})
	for path, text := range files {
		files[path] = "**FREE\n" + text
	}
	root := writeProject(t, files)
	for target, want := range map[string]string{"program:REAL": "[program:APP 1]", "program:TARGET": "[]"} {
		result, err := Analyze(root, Options{Target: &target})
		noError(t, err)
		var items []string
		for _, item := range result.Impact.Items {
			items = append(items, fmt.Sprintf("%s %d", item.EntityID, item.Distance))
		}
		if got := fmt.Sprint(items); got != want || result.Impact.Complete {
			t.Errorf("%s: got %s, complete %t; want %s", target, got, result.Impact.Complete, want)
		}
		if codes := slices.Collect(func(yield func(string) bool) {
			for _, d := range result.Diagnostics {
				if !yield(string(d.Code)) {
					return
				}
			}
		}); !slices.Equal(codes, []string{"UNSUPPORTED_SYNTAX"}) {
			t.Errorf("got the diagnostics %q", codes)
		}
	}
}
