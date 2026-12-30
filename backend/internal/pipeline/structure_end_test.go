package pipeline

import "testing"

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
