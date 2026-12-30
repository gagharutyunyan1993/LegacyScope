package pipeline

import (
	"strings"
	"testing"
)

// ISSUE-038: an open parenthesis in a data structure does not hide its end, so
// everything after it has the right owner.
func TestCodeAfterDamagedStructure(t *testing.T) {
	const (
		damaged = "dcl-ds s qualified;\n  x char(\nend-ds;\n"
		order   = "@F.rpgleinc:CODE SUBFIELD char(1) F.rpgleinc:2"
		s       = "APP.S DATA_STRUCTURE - APP.rpgle:2"
	)
	checkFragments(t, []fragmentCase{
		{name: "variable", files: map[string]string{"APP.rpgle": damaged + "dcl-s keep int(10);"}, want: "APP.rpgle:3 SYNTAX_ERROR", variables: "APP.KEEP VARIABLE int(10) APP.rpgle:5\n" + s},
		{name: "in a copybook", files: map[string]string{"APP.rpgle": "/copy F.rpgleinc\nhelper(1);\ndcl-proc helper;\nend-proc;", "F.rpgleinc": damaged + "dcl-s keep int(10);"},
			want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:3\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nF.rpgleinc:3 SYNTAX_ERROR", variables: "@F.rpgleinc:KEEP VARIABLE int(10) F.rpgleinc:5\n@F.rpgleinc:S DATA_STRUCTURE - F.rpgleinc:2"},
		{name: "inside a structure of another file", files: map[string]string{"APP.rpgle": "dcl-ds s qualified;\n/copy F.rpgleinc\nend-ds;", "F.rpgleinc": "dcl-ds inner;\n  x char(\nend-ds;\ncode char(1);"},
			want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:3\nF.rpgleinc:3 SYNTAX_ERROR", variables: "@F.rpgleinc:CODE SUBFIELD char(1) F.rpgleinc:5\n@F.rpgleinc:INNER DATA_STRUCTURE - F.rpgleinc:2\n" + s},
		{name: "directive after it", files: map[string]string{"APP.rpgle": damaged + "/copy F.rpgleinc\nhelper(1);\ndcl-proc helper;\nend-proc;", "F.rpgleinc": "dcl-pr char extpgm('X') end-pr;\nchar(1);"},
			want: "file:F.rpgleinc CALLS program:X F.rpgleinc:3\nprogram:APP CALLS procedure:APP.HELPER APP.rpgle:6\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:5\nAPP.rpgle:3 SYNTAX_ERROR\nF.rpgleinc:3 UNKNOWN_PROGRAM"},
		{name: "directive in the structure around it", files: map[string]string{"APP.rpgle": "dcl-ds s qualified;\ndcl-ds inner;\n  x char(\nend-ds;\n/copy F.rpgleinc\nend-ds;", "F.rpgleinc": "code char(1);"},
			want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:6\nAPP.rpgle:4 SYNTAX_ERROR", variables: order + "\nAPP.S DATA_STRUCTURE - APP.rpgle:2\nAPP.S.INNER DATA_STRUCTURE - APP.rpgle:3"},
		{name: "SQL and a call in a procedure", files: map[string]string{"APP.rpgle": "dcl-proc p;\n" + damaged + "exec sql select CODE into :x from T;\nhelper(1);\nend-proc;\ndcl-proc helper;\nend-proc;"}, want: `
procedure:APP.P CALLS procedure:APP.HELPER APP.rpgle:7
procedure:APP.P READS column:T.CODE APP.rpgle:6
procedure:APP.P READS table:T APP.rpgle:6
APP.rpgle:4 SYNTAX_ERROR`},
	})
}

// ISSUE-119: the same for prototypes, interfaces and enumerations.
func TestCodeAfterDamagedMembers(t *testing.T) {
	const (
		enumeration = "dcl-enum colors qualified;\n  x const(\nend-enum;\n"
		callK       = "dcl-c K 'REAL';\ndcl-pr runIt extpgm(K);\nend-pr;\nrunIt();"
		target      = "dcl-c K 'TARGET';"
	)
	project := func(files map[string]string) map[string]string {
		files["REAL.rpgle"], files["TARGET.rpgle"] = "*inlr = *on;", "*inlr = *on;"
		return files
	}
	checkFragments(t, []fragmentCase{
		{name: "of the review", files: project(map[string]string{"APP.rpgle": "/copy F.rpgleinc\n" + enumeration + callK, "F.rpgleinc": target}), want: `
program:APP CALLS program:REAL APP.rpgle:9
program:APP INCLUDES file:F.rpgleinc APP.rpgle:2
APP.rpgle:3 UNSUPPORTED_SYNTAX
APP.rpgle:4 SYNTAX_ERROR`, variables: "@F.rpgleinc:K CONSTANT - F.rpgleinc:2\nAPP.K CONSTANT - APP.rpgle:6"},
		{name: "in a procedure", files: project(map[string]string{"APP.rpgle": target + "\ndcl-proc p;\n" + enumeration + callK + "\nend-proc;"}), want: `
procedure:APP.P CALLS program:REAL APP.rpgle:10
APP.rpgle:4 UNSUPPORTED_SYNTAX
APP.rpgle:5 SYNTAX_ERROR`, variables: "APP.K CONSTANT - APP.rpgle:2\nAPP.P.K CONSTANT - APP.rpgle:7"},
		{name: "in a copybook", files: project(map[string]string{"APP.rpgle": "/copy F.rpgleinc\nrunIt();", "F.rpgleinc": enumeration + strings.TrimSuffix(callK, "\nrunIt();")}), want: `
program:APP CALLS program:REAL APP.rpgle:3
program:APP INCLUDES file:F.rpgleinc APP.rpgle:2
F.rpgleinc:2 UNSUPPORTED_SYNTAX
F.rpgleinc:3 SYNTAX_ERROR`, variables: "@F.rpgleinc:K CONSTANT - F.rpgleinc:5"},
		{name: "constants of another file", files: project(map[string]string{"APP.rpgle": "dcl-enum colors;\n/copy F.rpgleinc\nend-enum;\n" + callK, "F.rpgleinc": "x const(\ny 1;\ndcl-c K 'TARGET';"}), want: `
program:APP CALLS program:REAL APP.rpgle:8
program:APP INCLUDES file:F.rpgleinc APP.rpgle:3
APP.rpgle:2 UNSUPPORTED_SYNTAX
F.rpgleinc:2 SYNTAX_ERROR`},
		{name: "prototypes", files: project(map[string]string{"APP.rpgle": "dcl-pr one extpgm('REAL');\n  x char(\nend-pr;\ndcl-pr two extpgm('TARGET');\n  x char(1);\nend-pr;\none();\ntwo();"}), want: `
program:APP CALLS program:REAL APP.rpgle:8
program:APP CALLS program:TARGET APP.rpgle:9
APP.rpgle:3 SYNTAX_ERROR`},
		{name: "prototype before a copybook", files: project(map[string]string{"APP.rpgle": "dcl-pr one extpgm('REAL');\n  x char(\nend-pr;\n/copy F.rpgleinc\none(amount(1));", "F.rpgleinc": "amount packed(11:2);\ndcl-pr amount extpgm('TARGET') end-pr;"}), want: `
program:APP CALLS program:REAL APP.rpgle:6
program:APP CALLS program:TARGET APP.rpgle:6
program:APP INCLUDES file:F.rpgleinc APP.rpgle:5
APP.rpgle:3 SYNTAX_ERROR
F.rpgleinc:2 UNKNOWN_SYMBOL`}, // PACKED
		{name: "interface", files: project(map[string]string{"APP.rpgle": "dcl-proc p;\n  dcl-pi *n;\n    x char(\n  end-pi;\n  dcl-pr one extpgm('REAL') end-pr;\n  one();\nend-proc;\ndcl-proc q;\n  p();\nend-proc;"}), want: `
procedure:APP.P CALLS program:REAL APP.rpgle:7
procedure:APP.Q CALLS procedure:APP.P APP.rpgle:10
APP.rpgle:4 SYNTAX_ERROR`, variables: "none"},
	})
}
