package pipeline

import (
	"fmt"
	"strings"
	"testing"
)

// structures returns count nested structures with a text in the innermost one.
func structures(prefix string, count int, text string) string {
	var b strings.Builder
	for i := range count {
		fmt.Fprintf(&b, "dcl-ds %s%d qualified;\n", prefix, i+1)
	}
	b.WriteString(text + "\n")
	b.WriteString(strings.Repeat("end-ds;\n", count))
	return b.String()
}

// ISSUE-117: the limit for nested structures does not begin again in a copybook.
func TestNestingAcrossFiles(t *testing.T) {
	const table = "\nfile:%s.rpgleinc REFERENCES table:%s %[1]s.rpgleinc:%[3]d"
	var tests []fragmentCase
	// The last structure of the copybook refers to a table. All others exist.
	for _, tt := range []struct {
		before, inside int
		isTooDeep      bool
	}{
		{0, 30, false}, {0, 31, true}, {1, 29, false}, {1, 30, true}, {15, 15, false}, {15, 16, true}, {29, 1, false}, {29, 2, true}, {30, 1, true}, {30, 5, true},
	} {
		inside := structures("f", tt.inside-1, "dcl-ds last extname('TAB');\n  x char(1);\nend-ds;\nafter char(1);")
		if tt.inside == 1 {
			inside = strings.TrimSuffix(inside, "\n")
		}
		want := fmt.Sprintf("program:APP INCLUDES file:F.rpgleinc APP.rpgle:%d", tt.before+2)
		if tt.isTooDeep {
			want += fmt.Sprintf("\nF.rpgleinc:%d UNSUPPORTED_SYNTAX", 32-tt.before)
		} else {
			want = fmt.Sprintf(table, "F", "TAB", tt.inside+1) + "\n" + want
		}
		if tt.before == 0 { // a subfield cannot stand outside
			inside = strings.ReplaceAll(inside, "\nafter char(1);", "")
		}
		tests = append(tests, fragmentCase{name: fmt.Sprintf("%d and %d", tt.before, tt.inside), files: map[string]string{"APP.rpgle": structures("a", tt.before, "/copy F.rpgleinc"), "F.rpgleinc": inside}, want: want})
	}
	const inclusion = "program:APP INCLUDES file:F.rpgleinc APP.rpgle:%d"
	last := func(name string) string { return "dcl-ds last extname('" + name + "');\n  x char(1);\nend-ds;" }
	tests = append(tests, []fragmentCase{
		{name: "only subfields", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "x char(1);"}, want: fmt.Sprintf(inclusion, 32)},
		{name: "through a second copybook", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc"), "F.rpgleinc": structures("f", 1, "/copy H.rpgleinc"), "H.rpgleinc": last("TAB")},
			want: "file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:3\n" + fmt.Sprintf(inclusion, 31) + "\nH.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "through a second copybook, still allowed", files: map[string]string{"APP.rpgle": structures("a", 28, "/copy F.rpgleinc"), "F.rpgleinc": structures("f", 1, "/copy H.rpgleinc"), "H.rpgleinc": last("TAB")},
			want: "file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:3\nfile:H.rpgleinc REFERENCES table:TAB H.rpgleinc:2\n" + fmt.Sprintf(inclusion, 30)},
		{name: "passed on by a copybook", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "/copy H.rpgleinc", "H.rpgleinc": last("TAB")},
			want: "file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:2\n" + fmt.Sprintf(inclusion, 32) + "\nH.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "ext", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds tab ext;\nend-ds;"}, want: fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "of one line", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds last likerec(tab);"}, want: fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "without a name", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds *n extname('TAB');\n  x char(1);\nend-ds;"},
			want: fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "without a name inside", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds s;\n  dcl-ds *n extname('TAB');\n    x char(1);\n  end-ds;\n  y char(1);\nend-ds;"},
			want: fmt.Sprintf(inclusion, 31) + "\nF.rpgleinc:3 UNSUPPORTED_SYNTAX"},
		// What is skipped gets no diagnostics of its own, as in one file.
		{name: "content that is not supported", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds last extname(%x(1));\n  p pointer(*proc) inz(%paddr(a));\n  dcl-ds more extname('MORE');\n  end-ds;\nend-ds;"},
			want: fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "declarations after it", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc\nown char(1);") + "dcl-ds free extname('FREE') end-ds;", "F.rpgleinc": last("TAB") + "\nafter char(1);\ndcl-ds second extname('SECOND');\nend-ds;"},
			want: fmt.Sprintf(inclusion, 32) + "\nprogram:APP REFERENCES table:FREE APP.rpgle:64\nF.rpgleinc:2 UNSUPPORTED_SYNTAX\nF.rpgleinc:6 UNSUPPORTED_SYNTAX"},
		{name: "directive in a skipped structure of the program", files: map[string]string{"APP.rpgle": structures("a", 31, "/copy F.rpgleinc"), "F.rpgleinc": "code char(1);\n" + last("TAB")},
			want: fmt.Sprintf(inclusion, 33) + "\nAPP.rpgle:32 UNSUPPORTED_SYNTAX"},
		{name: "directive in a skipped structure of a copybook", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": structures("f", 1, "/copy H.rpgleinc"), "H.rpgleinc": "code char(1);\n" + last("TAB")},
			want: "file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:3\n" + fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "in a procedure", files: map[string]string{"APP.rpgle": "dcl-proc p;\n" + structures("a", 30, "/copy F.rpgleinc") + "end-proc;", "F.rpgleinc": last("TAB")},
			want: "procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:33\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		// A procedure cannot stand there, so what it contains is not nested.
		{name: "a procedure in the copybook", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-proc p;\n" + last("TAB") + "\n/copy H.rpgleinc\nend-proc;", "H.rpgleinc": last("OTHER")},
			want: "file:H.rpgleinc REFERENCES table:OTHER H.rpgleinc:2\nprocedure:@F.rpgleinc:P INCLUDES file:H.rpgleinc F.rpgleinc:6\nprocedure:@F.rpgleinc:P REFERENCES table:TAB F.rpgleinc:3\n" + fmt.Sprintf(inclusion, 32) + "\nAPP.rpgle:32 SYNTAX_ERROR"},
		{name: "at two depths", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "OTHER.rpgle": structures("a", 3, "/copy F.rpgleinc"), "F.rpgleinc": last("TAB")}, want: `
file:F.rpgleinc REFERENCES table:TAB F.rpgleinc:2
program:APP INCLUDES file:F.rpgleinc APP.rpgle:32
program:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:5
F.rpgleinc:2 UNSUPPORTED_SYNTAX`},
		{name: "at two depths of one program and as code", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc") + structures("b", 28, "/copy F.rpgleinc") + "/copy F.rpgleinc", "F.rpgleinc": structures("f", 1, last("TAB"))}, want: `
file:F.rpgleinc REFERENCES table:TAB F.rpgleinc:3
program:APP INCLUDES file:F.rpgleinc APP.rpgle:31
program:APP INCLUDES file:F.rpgleinc APP.rpgle:89
program:APP INCLUDES file:F.rpgleinc APP.rpgle:118
F.rpgleinc:3 UNSUPPORTED_SYNTAX`},
		{name: "a cycle in one structure", files: map[string]string{"APP.rpgle": structures("a", 2, "/copy F.rpgleinc"), "F.rpgleinc": "x char(1);\n/copy H.rpgleinc", "H.rpgleinc": last("TAB") + "\n/copy F.rpgleinc"},
			want: "file:F.rpgleinc INCLUDES file:H.rpgleinc F.rpgleinc:3\nfile:H.rpgleinc INCLUDES file:F.rpgleinc H.rpgleinc:5\nfile:H.rpgleinc REFERENCES table:TAB H.rpgleinc:2\n" + fmt.Sprintf(inclusion, 4) + "\nF.rpgleinc:3 CIRCULAR_INCLUDE"},
		// Several structures in one line have the same place.
		{name: "the second one in a line", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds s qualified; dcl-ds last extname('TAB'); end-ds; end-ds;"},
			want: fmt.Sprintf(inclusion, 31) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "two in a line", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds s end-ds; dcl-ds last extname('TAB') end-ds;"},
			want: fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "other content that is not supported in the line", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds s qualified extname(%x(1)); dcl-ds last; end-ds; end-ds;"},
			want: fmt.Sprintf(inclusion, 31) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "the same without a name", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds *n qualified extname(%x(1)); dcl-ds last; end-ds; end-ds;"},
			want: fmt.Sprintf(inclusion, 31) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX\nF.rpgleinc:2 UNSUPPORTED_SYNTAX"},
		{name: "damaged structure that is too deep", files: map[string]string{"APP.rpgle": structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds last extname('TAB' dim(;\n  x char(1);\nend-ds;"},
			want: fmt.Sprintf(inclusion, 32) + "\nF.rpgleinc:2 SYNTAX_ERROR"},
		{name: "a subfield that is not supported in the line", files: map[string]string{"APP.rpgle": structures("a", 29, "/copy F.rpgleinc"), "F.rpgleinc": "dcl-ds s qualified;\n  p pointer inz(%paddr(q)); dcl-ds last; end-ds;\nend-ds;"},
			want: fmt.Sprintf(inclusion, 31) + "\nF.rpgleinc:3 UNSUPPORTED_SYNTAX\nF.rpgleinc:3 UNSUPPORTED_SYNTAX"},
		// Without an end, the structures of a cycle become too deep.
		{name: "a cycle that goes deeper", files: map[string]string{"APP.rpgle": "\n/copy F.rpgleinc", "F.rpgleinc": "dcl-ds s qualified extname('TAB');\n/copy F.rpgleinc\nend-ds;"},
			want: "file:F.rpgleinc INCLUDES file:F.rpgleinc F.rpgleinc:3\nfile:F.rpgleinc REFERENCES table:TAB F.rpgleinc:2\n" + fmt.Sprintf(inclusion, 3) + "\nF.rpgleinc:2 UNSUPPORTED_SYNTAX\nF.rpgleinc:3 CIRCULAR_INCLUDE"},
	}...)
	checkFragments(t, tests)
}

// Nothing of a structure that is too deep exists, but everything around it.
func TestVariablesOfNestingAcrossFiles(t *testing.T) {
	files := map[string]string{"APP.rpgle": "**FREE\n" + structures("a", 30, "/copy F.rpgleinc"), "F.rpgleinc": "**FREE\nbefore char(1);\ndcl-ds last;\n  x char(1);\n  dcl-ds more;\n    y char(1);\n  end-ds;\nend-ds;\nafter char(1);"}
	const want = "@F.rpgleinc:AFTER SUBFIELD char(1) F.rpgleinc:9\n@F.rpgleinc:BEFORE SUBFIELD char(1) F.rpgleinc:2"
	var got []string
	for line := range strings.SplitSeq(describeVariables(resolveFiles(t, files)), "\n") {
		if strings.HasPrefix(line, "@") {
			got = append(got, line)
		}
	}
	if strings.Join(got, "\n") != want {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), want)
	}
}
