package pipeline

import (
	"maps"
	"strings"
	"testing"
)

// ISSUE-118: the lines in which a constant stands do not change what it means
// where it gives the name of a program, a procedure or a table. The value of an
// expression, also of a literal in parentheses, is not known.
func TestUseOfConstants(t *testing.T) {
	const uses = `;
dcl-pr first extpgm(PGM) end-pr;
dcl-pr second extproc(PGM) end-pr;
dcl-ds row extname(PGM) end-ds;
dcl-f A disk(80) extfile(PGM);
dcl-f B extdesc(PGM) extfile(*extdesc);
first();
second();`
	for _, tt := range []struct{ name, constant, want string }{
		{"known", "dcl-c\nPGM\nconst('X')", `
program:APP CALLS procedure:X APP.rpgle:11
program:APP CALLS program:X APP.rpgle:10
program:APP REFERENCES table:X APP.rpgle:7
program:APP REFERENCES table:X APP.rpgle:8
program:APP REFERENCES table:X APP.rpgle:9
APP.rpgle:8 UNSUPPORTED_NATIVE_IO
APP.rpgle:9 UNSUPPORTED_NATIVE_IO
APP.rpgle:10 UNKNOWN_PROGRAM
APP.rpgle:11 UNKNOWN_PROCEDURE`},
		{"one line", "\n\ndcl-c PGM ('X')", unknownConstant},
		{"name on the next line", "\ndcl-c\nPGM ('X')", unknownConstant},
		{"value on the next line", "\ndcl-c PGM\n('X')", unknownConstant},
		{"both", "dcl-c // a\nPGM // b\n('X')", unknownConstant},
		{"in const", "\ndcl-c\nPGM const(('X'))", unknownConstant},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := describeResult(resolveFiles(t, map[string]string{"APP.rpgle": "**FREE\n" + tt.constant + uses}))
			if got != strings.TrimPrefix(tt.want, "\n") {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

const unknownConstant = `
APP.rpgle:7 DYNAMIC_FILE
APP.rpgle:8 DYNAMIC_FILE
APP.rpgle:8 UNSUPPORTED_NATIVE_IO
APP.rpgle:9 DYNAMIC_FILE
APP.rpgle:9 UNSUPPORTED_NATIVE_IO
APP.rpgle:10 DYNAMIC_CALL
APP.rpgle:11 DYNAMIC_CALL`

// What looks like a call never takes the name of a real constant.
func TestCallIsNoConstant(t *testing.T) {
	for _, call := range []string{"dcl-c\nK();", "dcl-c\nK('TARGET');", "dcl-c K('TARGET');\n", "dcl-c K ();\n", "dcl-c\nK = 'TARGET';", "dcl-c\nK.x = 1;"} {
		files := map[string]string{"APP.rpgle": "**FREE\n" + call + "\n/copy G.rpgleinc\ndcl-pr runIt extpgm(K) end-pr;\nrunIt();"}
		for name, text := range constantFiles(nil) {
			files[name] = "**FREE\n" + text
		}
		const want = "program:APP CALLS program:REAL APP.rpgle:6\nprogram:APP INCLUDES file:G.rpgleinc APP.rpgle:4\nAPP.rpgle:2 SYNTAX_ERROR"
		if got := describeResult(resolveFiles(t, files)); got != want {
			t.Errorf("%q: got\n%s\nwant\n%s", call, got, want)
		}
	}
}

// ISSUE-115 with values in parentheses: constants of an enumeration are not
// used, whatever their layout, and those outside of it are.
func TestConstantsInParenthesesOfEnumerations(t *testing.T) {
	const want = "program:APP CALLS program:REAL APP.rpgle:8\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:3\nprogram:APP INCLUDES file:G.rpgleinc APP.rpgle:5\nAPP.rpgle:2 UNSUPPORTED_SYNTAX"
	var tests []fragmentCase
	for _, constant := range []string{"dcl-c K (1);", "dcl-c\nK (1);", "dcl-c\nK\n(1);", "dcl-c\nK const('TARGET');", "dcl-c\nK\n('TARGET');"} {
		files := constantFiles(nil)
		maps.Copy(files, map[string]string{"APP.rpgle": enumeration + callsK, "F.rpgleinc": constant})
		tests = append(tests, fragmentCase{name: constant, files: files, want: want, variables: realK})
	}
	checkFragments(t, tests)
}
