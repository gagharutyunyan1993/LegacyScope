package pipeline

import (
	"fmt"
	"strings"
	"testing"
)

// ISSUE-116: only a qualified or nested data structure can contain another one,
// also if that one stands in a copybook.
func TestNestedStructureInCopybook(t *testing.T) {
	const (
		plain, qualified = "dcl-ds outer;\n  /copy F.rpgleinc\nend-ds;", "dcl-ds outer qualified;\n  /copy F.rpgleinc\nend-ds;"
		nested           = "dcl-ds nested;\n  x char(1);\nend-ds;"
		included         = "program:APP INCLUDES file:F.rpgleinc APP.rpgle:3"
		passedOn         = "file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:2\n" + included
		variables        = "@F.rpgleinc:NESTED DATA_STRUCTURE - F.rpgleinc:2\n@F.rpgleinc:NESTED.X SUBFIELD char(1) F.rpgleinc:3\nAPP.OUTER DATA_STRUCTURE - APP.rpgle:2"
	)
	checkFragments(t, []fragmentCase{
		{name: "subfields", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "x char(1);"}, want: included},
		{name: "subfields, qualified", files: map[string]string{"APP.rpgle": qualified, "F.rpgleinc": "x char(1);"}, want: included},
		{name: "structure", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": nested}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR", variables: variables},
		{name: "structure, qualified", files: map[string]string{"APP.rpgle": qualified, "F.rpgleinc": nested}, want: included, variables: variables},
		{name: "structure, nested", files: map[string]string{"APP.rpgle": "dcl-ds a qualified;\n" + plain + "\nend-ds;", "F.rpgleinc": nested}, want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:4"},
		{name: "structure in a copybook of the copybook", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "/copy H.rpgleinc", "H.rpgleinc": nested}, want: passedOn + "\nF.rpgleinc:2 SYNTAX_ERROR"},
		{name: "structure in a copybook of the copybook, qualified", files: map[string]string{"APP.rpgle": qualified, "F.rpgleinc": "/copy H.rpgleinc", "H.rpgleinc": nested}, want: passedOn},
		{name: "several structures", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": nested + "\n" + strings.ReplaceAll(nested, "nested", "other")}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
		{name: "after subfields", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "id int(10);\n" + nested}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
		{name: "of one line", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "dcl-ds nested likeds(t);"}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
		{name: "without a name", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "dcl-ds *n;\n  x char(1);\nend-ds;"}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
		{name: "a structure and a variable", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": nested + "\ndcl-s y ind;"}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
		{name: "damaged structure", files: map[string]string{"APP.rpgle": "dcl-ds ?;\n  /copy F.rpgleinc\nend-ds;", "F.rpgleinc": "x char(1);"}, want: included + "\nAPP.rpgle:2 SYNTAX_ERROR"},
		{name: "damaged structure with a structure", files: map[string]string{"APP.rpgle": "dcl-ds ?;\n  /copy F.rpgleinc\nend-ds;", "F.rpgleinc": nested}, want: included + "\nAPP.rpgle:2 SYNTAX_ERROR"},
		{name: "the structure in the copybook is damaged", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "dcl-ds ?;\n  x char(1);\nend-ds;"}, want: included + "\nF.rpgleinc:2 SYNTAX_ERROR"},
		{name: "outside of structures", files: map[string]string{"APP.rpgle": "\n/copy F.rpgleinc", "F.rpgleinc": nested}, want: included},
		{name: "in a procedure", files: map[string]string{"APP.rpgle": "dcl-proc p;\n/copy F.rpgleinc\nend-proc;", "F.rpgleinc": nested}, want: "procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:3"},
		{name: "directives decide", files: map[string]string{"APP.rpgle": plain, "F.rpgleinc": "/if defined(A)\n" + nested + "\n/endif"}, want: included + "\nF.rpgleinc:2 CONDITIONAL_COMPILATION"},
		{name: "right and wrong", files: map[string]string{"APP.rpgle": plain, "OTHER.rpgle": qualified, "F.rpgleinc": strings.ReplaceAll(nested, "nested;", "nested extname('TAB');")}, want: `
file:F.rpgleinc REFERENCES table:TAB F.rpgleinc:2
` + included + `
program:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:3
APP.rpgle:3 SYNTAX_ERROR`, variables: variables + "\nOTHER.OUTER DATA_STRUCTURE - OTHER.rpgle:2"},
		{name: "wrong twice in one program", files: map[string]string{"APP.rpgle": plain + "\n" + strings.ReplaceAll(plain, "outer", "second"), "F.rpgleinc": nested},
			want: included + "\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:6\nAPP.rpgle:3 SYNTAX_ERROR\nAPP.rpgle:6 SYNTAX_ERROR"},
		// The name of the structure is left out on purpose, so nothing else shows the mistake.
		{name: "a variable in a structure without a name", files: map[string]string{"APP.rpgle": "dcl-ds *n qualified;\n  /copy F.rpgleinc\nend-ds;", "F.rpgleinc": "dcl-s y ind;"}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
		{name: "a structure in one without a name", files: map[string]string{"APP.rpgle": "dcl-ds *n;\n  /copy F.rpgleinc\nend-ds;", "F.rpgleinc": nested}, want: included + "\nAPP.rpgle:3 SYNTAX_ERROR"},
	})
}

// The message names the first statement that cannot stand there, whatever it is.
func TestLineOfMisplacedStatement(t *testing.T) {
	const nested, variable = "dcl-ds nested likeds(t);", "dcl-s y ind;"
	for _, tt := range []struct {
		name, outer, copybook string
		line                  int
	}{
		{"structure first", "dcl-ds outer;", "x char(1);\n" + nested + "\n" + variable, 3},
		{"variable first", "dcl-ds outer;", "x char(1);\n" + variable + "\n" + nested, 3},
		{"the structure is allowed", "dcl-ds outer qualified;", nested + "\n" + variable, 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := resolveFiles(t, map[string]string{"APP.rpgle": "**FREE\n" + tt.outer + "\n/copy F.rpgleinc\nend-ds;", "F.rpgleinc": "**FREE\n" + tt.copybook})
			want := fmt.Sprintf("\"F.rpgleinc\" is included inside another declaration, but the statement in its line %d cannot stand there.", tt.line)
			if len(result.Diagnostics) != 1 || result.Diagnostics[0].Message != want {
				t.Errorf("got %+v, want %s", result.Diagnostics, want)
			}
		})
	}
}
