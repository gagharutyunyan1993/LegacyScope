package pipeline

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/resolver"
)

// fragmentCase is a project in which files are included inside declarations. In
// every case "/copy" is also replaced with "/include".
type fragmentCase struct {
	name  string
	files map[string]string // without the line **FREE, so the first line has the number 2
	want  string            // the dependencies, then the diagnostics; see describeResult
	// variables is not compared if it is empty; "none" means that there are none.
	variables string
}

// describeResult writes a dependency as
//
//	SOURCE TYPE TARGET FILE:LINE
//
// with "?" at the end if it is ambiguous, and a diagnostic as
//
//	FILE:LINE CODE
func describeResult(result *resolver.ResolvedProject) string {
	var lines []string
	for _, d := range result.Dependencies {
		mark := map[model.Resolution]string{model.ResolutionAmbiguous: " ?"}[d.Resolution]
		lines = append(lines, fmt.Sprintf("%s %s %s %s:%d%s", d.Source, d.Type, d.Target, d.Evidence.File, d.Evidence.StartLine, mark))
	}
	for _, d := range result.Diagnostics {
		lines = append(lines, fmt.Sprintf("%s:%d %s", d.Location.File, d.Location.StartLine, d.Code))
	}
	return strings.Join(lines, "\n")
}

func describeVariables(result *resolver.ResolvedProject) string {
	var lines []string
	for _, v := range result.Variables {
		dataType := "-"
		if v.DataType != nil {
			dataType = *v.DataType
		}
		lines = append(lines, fmt.Sprintf("%s %s %s %s:%d", strings.TrimPrefix(v.ID, "variable:"), v.Kind, dataType, v.Location.File, v.Location.StartLine))
	}
	return strings.Join(lines, "\n")
}

// resolveFiles analyzes a project up to the resolver. The order in which the
// files are given must not matter.
func resolveFiles(t testing.TB, files map[string]string) *resolver.ResolvedProject {
	t.Helper()
	sources, err := collectSources(writeProject(t, files), registry(t), nil)
	noError(t, err)
	result, err := resolver.Resolve(sources, resolver.DefaultConfig())
	noError(t, err)
	want := describeAll(result)
	for i := range 2 * len(sources) {
		if i == len(sources) {
			slices.Reverse(sources)
		}
		sources = append(sources[1:], sources[0])
		again, err := resolver.Resolve(sources, resolver.DefaultConfig())
		noError(t, err)
		if got := describeAll(again); got != want {
			t.Fatalf("the order of the files matters:\n%s\nand\n%s", got, want)
		}
	}
	return result
}

func describeAll(result *resolver.ResolvedProject) string {
	text, err := json.Marshal([]any{result.Files, result.Programs, result.Procedures, result.Variables, result.Dependencies, result.Diagnostics})
	if err != nil {
		panic(err)
	}
	return string(text)
}

func checkFragments(t *testing.T, tests []fragmentCase) {
	t.Helper()
	for _, tt := range tests {
		for _, directive := range []string{"/copy", "/include"} {
			t.Run(tt.name+" "+directive[1:], func(t *testing.T) {
				files := map[string]string{}
				for path, text := range tt.files {
					if !strings.HasPrefix(text, " ") { // column-limited
						text = "**FREE\n" + text
					}
					files[path] = strings.ReplaceAll(text, "/copy", directive)
				}
				result := resolveFiles(t, files)
				if got, want := describeResult(result), strings.TrimSpace(tt.want); got != want {
					t.Errorf("got\n%s\nwant\n%s", got, want)
				}
				if got, want := describeVariables(result), strings.TrimSpace(tt.variables); want != "" && cmp.Or(got, "none") != want {
					t.Errorf("got the variables\n%s\nwant\n%s", got, want)
				}
			})
		}
	}
}

// inOrder is a program that includes FIELDS inside a data structure.
const inOrder = `dcl-ds order qualified;
  /copy FIELDS.rpgleinc
  id int(10);
end-ds;
order.id = 1;
*inlr = *on;`

const includesFields = "program:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:3"

// ISSUE-066: a copybook with subfields contains no calls.
func TestSubfieldsInCopybook(t *testing.T) {
	var tests []fragmentCase
	for _, tt := range []struct{ name, fields, variables string }{
		{"of the audit", "changedBy char(10);\nchangedAt timestamp;\namount packed(11:2);", `
@FIELDS.rpgleinc:AMOUNT SUBFIELD packed(11:2) FIELDS.rpgleinc:4
@FIELDS.rpgleinc:CHANGEDAT SUBFIELD timestamp FIELDS.rpgleinc:3
@FIELDS.rpgleinc:CHANGEDBY SUBFIELD char(10) FIELDS.rpgleinc:2`},
		{"char", "changedBy char(10);", "@FIELDS.rpgleinc:CHANGEDBY SUBFIELD char(10) FIELDS.rpgleinc:2"},
		{"packed", "amount packed(11:2);", "@FIELDS.rpgleinc:AMOUNT SUBFIELD packed(11:2) FIELDS.rpgleinc:2"},
		{"other types with a length", "a varchar(50);\nb zoned(7:2);\nc int(10);\nd uns(5);\ne float(8);\nf bindec(9);\ng ucs2(4);\nh graph(4);\ni vargraph(4);", `
@FIELDS.rpgleinc:A SUBFIELD varchar(50) FIELDS.rpgleinc:2
@FIELDS.rpgleinc:B SUBFIELD zoned(7:2) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:C SUBFIELD int(10) FIELDS.rpgleinc:4
@FIELDS.rpgleinc:D SUBFIELD uns(5) FIELDS.rpgleinc:5
@FIELDS.rpgleinc:E SUBFIELD float(8) FIELDS.rpgleinc:6
@FIELDS.rpgleinc:F SUBFIELD bindec(9) FIELDS.rpgleinc:7
@FIELDS.rpgleinc:G SUBFIELD ucs2(4) FIELDS.rpgleinc:8
@FIELDS.rpgleinc:H SUBFIELD graph(4) FIELDS.rpgleinc:9
@FIELDS.rpgleinc:I SUBFIELD vargraph(4) FIELDS.rpgleinc:10`},
		{"date, time and indicator", "a date;\nb time(*iso);\nc timestamp(6);\nd ind;\ne pointer(*proc);\nf date(*iso);", `
@FIELDS.rpgleinc:A SUBFIELD date FIELDS.rpgleinc:2
@FIELDS.rpgleinc:B SUBFIELD time(*iso) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:C SUBFIELD timestamp(6) FIELDS.rpgleinc:4
@FIELDS.rpgleinc:D SUBFIELD ind FIELDS.rpgleinc:5
@FIELDS.rpgleinc:E SUBFIELD pointer(*proc) FIELDS.rpgleinc:6
@FIELDS.rpgleinc:F SUBFIELD date(*iso) FIELDS.rpgleinc:7`},
		{"with dim", "amounts packed(11:2) dim(10);", ""},
		{"with inz", "code char(2) inz('AB');\nday date inz(*sys);\ntext char(10) inz(%char(5));", ""},
		{"with like", "total like(amount);\nlines like(amount) dim(5);", ""},
		{"with likeds and likerec", "address likeds(address_t);\nrow likerec(customer : *all);", ""},
		{"with pos and overlay", "first char(2) pos(1);\nsecond char(1) overlay(first : 2);", ""},
		{"predefined", "program *proc;\nstatus *status;\nroutine *routine;\nlibrary char(10) pos(81);", `
@FIELDS.rpgleinc:LIBRARY SUBFIELD char(10) FIELDS.rpgleinc:5
@FIELDS.rpgleinc:PROGRAM SUBFIELD - FIELDS.rpgleinc:2
@FIELDS.rpgleinc:ROUTINE SUBFIELD - FIELDS.rpgleinc:4
@FIELDS.rpgleinc:STATUS SUBFIELD - FIELDS.rpgleinc:3`},
		{"with dcl-subf", "dcl-subf select char(10);\ndcl-subf count int(10);", ""},
		{"on several lines", "amount\n  packed(11\n    :2)\n  inz(0);\n// comment\nlongName...\nOfField char(5);", `
@FIELDS.rpgleinc:AMOUNT SUBFIELD packed(11:2) FIELDS.rpgleinc:2
@FIELDS.rpgleinc:LONGNAMEOFFIELD SUBFIELD char(5) FIELDS.rpgleinc:7`},
		{"empty", "", ""},
		{"only comments", "// char(10)\n\n// packed(11:2);", ""},
		{"a structure", "dcl-ds address;\n  street char(30);\n  dcl-ds place;\n    code char(5);\n  end-ds;\nend-ds;\nname char(5);", `
@FIELDS.rpgleinc:ADDRESS DATA_STRUCTURE - FIELDS.rpgleinc:2
@FIELDS.rpgleinc:ADDRESS.PLACE DATA_STRUCTURE - FIELDS.rpgleinc:4
@FIELDS.rpgleinc:ADDRESS.PLACE.CODE SUBFIELD char(5) FIELDS.rpgleinc:5
@FIELDS.rpgleinc:ADDRESS.STREET SUBFIELD char(30) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:NAME SUBFIELD char(5) FIELDS.rpgleinc:8`},
		{"a structure of one line", "dcl-ds address likeds(address_t);", ""},
		{"column-limited", "       changedBy char(10);\n         amount packed(11:2);", `
@FIELDS.rpgleinc:AMOUNT SUBFIELD packed(11:2) FIELDS.rpgleinc:2
@FIELDS.rpgleinc:CHANGEDBY SUBFIELD char(10) FIELDS.rpgleinc:1`},
	} {
		variables := tt.variables
		if variables != "" {
			variables += "\nAPP.ORDER DATA_STRUCTURE - APP.rpgle:2\nAPP.ORDER.ID SUBFIELD int(10) APP.rpgle:4"
		}
		tests = append(tests, fragmentCase{name: tt.name, files: map[string]string{"APP.rpgle": inOrder, "FIELDS.rpgleinc": tt.fields}, want: includesFields, variables: variables})
	}
	checkFragments(t, tests)
}

const fields = "code char(10);\namounts packed(11:2) dim(10);"

func TestPlacesOfCopybook(t *testing.T) {
	checkFragments(t, []fragmentCase{
		{name: "not qualified: the subfields can be used", files: map[string]string{
			"APP.rpgle": "dcl-ds order;\n  /copy FIELDS.rpgleinc\nend-ds;\ndcl-s total packed(11:2);\ntotal = amounts(1);", "FIELDS.rpgleinc": fields,
		}, want: includesFields},
		{name: "qualified: a name without the structure is another one", files: map[string]string{
			"APP.rpgle": "dcl-ds order qualified;\n  /copy FIELDS.rpgleinc\nend-ds;\ndcl-s total packed(11:2);\ntotal = order.amounts(1);\ntotal = amounts(1);", "FIELDS.rpgleinc": fields,
		}, want: includesFields + "\nAPP.rpgle:7 UNKNOWN_SYMBOL"},
		{name: "qualified: a procedure can have the name of a subfield", files: map[string]string{
			"APP.rpgle": "dcl-ds order qualified;\n  /copy FIELDS.rpgleinc\nend-ds;\ndcl-s total packed(11:2);\ntotal = amounts(1);\n/copy API.rpgleinc", "FIELDS.rpgleinc": fields,
			"API.rpgleinc": "dcl-proc amounts;\n  dcl-pi *n packed(11:2);\n    number int(10) const;\n  end-pi;\n  return 0;\nend-proc;",
		}, want: `
program:APP CALLS procedure:@API.rpgleinc:AMOUNTS APP.rpgle:6
program:APP INCLUDES file:API.rpgleinc APP.rpgle:7
` + includesFields},
		{name: "without a name", files: map[string]string{
			"APP.rpgle": "dcl-ds *n;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: includesFields, variables: `
@FIELDS.rpgleinc:AMOUNTS SUBFIELD packed(11:2) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:CODE SUBFIELD char(10) FIELDS.rpgleinc:2`},
		{name: "in a procedure", files: map[string]string{
			"APP.rpgle": "dcl-proc total;\n  dcl-ds order;\n    /copy FIELDS.rpgleinc\n  end-ds;\n  amounts(1) = 0;\nend-proc;\namounts(2) = 0;", "FIELDS.rpgleinc": fields,
		}, want: "procedure:APP.TOTAL INCLUDES file:FIELDS.rpgleinc APP.rpgle:4\nAPP.rpgle:8 UNKNOWN_SYMBOL"},
		{name: "in a nested structure", files: map[string]string{
			"APP.rpgle": "dcl-ds order qualified;\n  dcl-ds audit;\n    /copy FIELDS.rpgleinc\n  end-ds;\n  id int(10);\nend-ds;\nid(1) = 0;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: "program:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:4\nAPP.rpgle:8 UNKNOWN_SYMBOL\nAPP.rpgle:9 UNKNOWN_SYMBOL"},
		{name: "in two structures", files: map[string]string{
			"APP.rpgle": "dcl-ds first qualified;\n  /copy FIELDS.rpgleinc\nend-ds;\ndcl-ds second;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: includesFields + "\nprogram:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:6", variables: `
@FIELDS.rpgleinc:AMOUNTS SUBFIELD packed(11:2) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:CODE SUBFIELD char(10) FIELDS.rpgleinc:2
APP.FIRST DATA_STRUCTURE - APP.rpgle:2
APP.SECOND DATA_STRUCTURE - APP.rpgle:5`},
		{name: "in two programs", files: map[string]string{
			"APP.rpgle": "dcl-ds order qualified;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
			"OTHER.rpgle": "dcl-ds order;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;",
		}, want: includesFields + "\nprogram:OTHER INCLUDES file:FIELDS.rpgleinc OTHER.rpgle:3\nAPP.rpgle:5 UNKNOWN_SYMBOL"},
		{name: "the same names in two structures", files: map[string]string{
			"APP.rpgle": "dcl-ds first qualified;\n  /copy FIELDS.rpgleinc\n  code2 char(1);\nend-ds;\ndcl-ds second qualified;\n  /copy MORE.rpgleinc\n  code2 char(1);\nend-ds;", "FIELDS.rpgleinc": fields, "MORE.rpgleinc": fields,
		}, want: includesFields + "\nprogram:APP INCLUDES file:MORE.rpgleinc APP.rpgle:7"},
		{name: "in a procedure interface", files: map[string]string{
			"APP.rpgle": "dcl-proc total;\n  dcl-pi *n packed(11:2);\n    /copy FIELDS.rpgleinc\n    dcl-parm last char(1);\n  end-pi;\n  return amounts(1);\nend-proc;", "FIELDS.rpgleinc": fields + "\nname char(5) const;",
		}, want: "procedure:APP.TOTAL INCLUDES file:FIELDS.rpgleinc APP.rpgle:4", variables: `
@FIELDS.rpgleinc:AMOUNTS PARAMETER packed(11:2) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:CODE PARAMETER char(10) FIELDS.rpgleinc:2
@FIELDS.rpgleinc:NAME PARAMETER char(5) FIELDS.rpgleinc:4
APP.TOTAL.LAST PARAMETER char(1) APP.rpgle:5`},
		{name: "in the interface of the program", files: map[string]string{
			"APP.rpgle": "dcl-pi *n;\n  /copy FIELDS.rpgleinc\nend-pi;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: includesFields},
		{name: "in a prototype", files: map[string]string{
			"APP.rpgle": "dcl-pr total extpgm('TOTAL');\n  /copy FIELDS.rpgleinc\nend-pr;\ntotal(code : amounts);\namounts(1) = 0;", "FIELDS.rpgleinc": fields, "TOTAL.rpgle": "return;",
		}, want: "program:APP CALLS program:TOTAL APP.rpgle:5\n" + includesFields + "\nAPP.rpgle:6 UNKNOWN_SYMBOL", variables: "none"},
		{name: "in an enumeration", files: map[string]string{
			"APP.rpgle": "dcl-enum sizes qualified;\n  /copy FIELDS.rpgleinc\nend-enum;", "FIELDS.rpgleinc": "small 'S';\nlarge const('L');\ndcl-c huge const(5);",
		}, want: includesFields + "\nAPP.rpgle:2 UNSUPPORTED_SYNTAX", variables: "none"},
	})
}

func TestCopybooksInFragments(t *testing.T) {
	deep := map[string]string{"APP.rpgle": strings.ReplaceAll(inOrder, "FIELDS", "F0")}
	want := []string{}
	for i := range 40 {
		deep[fmt.Sprintf("F%d.rpgleinc", i)] = fmt.Sprintf("code%d char(10);\n/copy F%d.rpgleinc", i, i+1)
		want = append(want, fmt.Sprintf("file:F%d.rpgleinc INCLUDES file:F%d.rpgleinc F%d.rpgleinc:3", i, i+1, i))
	}
	deep["F40.rpgleinc"] = fields
	slices.Sort(want)
	checkFragments(t, []fragmentCase{
		{name: "two levels", files: map[string]string{
			"APP.rpgle": "dcl-ds order;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": "name char(5);\n/copy AUDIT.rpgleinc", "AUDIT.rpgleinc": fields,
		}, want: "file:FIELDS.rpgleinc INCLUDES file:AUDIT.rpgleinc FIELDS.rpgleinc:3\n" + includesFields},
		{name: "many levels", files: deep, want: strings.Join(want, "\n") + "\nprogram:APP INCLUDES file:F0.rpgleinc APP.rpgle:3"},
		{name: "a file that only passes on", files: map[string]string{
			"APP.rpgle": inOrder, "FIELDS.rpgleinc": "/copy AUDIT.rpgleinc", "AUDIT.rpgleinc": fields,
		}, want: "file:FIELDS.rpgleinc INCLUDES file:AUDIT.rpgleinc FIELDS.rpgleinc:2\n" + includesFields},
		{name: "inside a structure of a copybook", files: map[string]string{
			"APP.rpgle": "/copy TYPES.rpgleinc\namounts(1) = 0;", "TYPES.rpgleinc": "dcl-ds order_t;\n  /copy FIELDS.rpgleinc\nend-ds;", "FIELDS.rpgleinc": fields,
		}, want: "file:TYPES.rpgleinc INCLUDES file:FIELDS.rpgleinc TYPES.rpgleinc:3\nprogram:APP INCLUDES file:TYPES.rpgleinc APP.rpgle:2"},
		{name: "a cycle", files: map[string]string{
			"APP.rpgle": inOrder, "FIELDS.rpgleinc": "name char(5);\n/copy AUDIT.rpgleinc", "AUDIT.rpgleinc": fields + "\n/copy FIELDS.rpgleinc",
		}, want: "file:AUDIT.rpgleinc INCLUDES file:FIELDS.rpgleinc AUDIT.rpgleinc:4\nfile:FIELDS.rpgleinc INCLUDES file:AUDIT.rpgleinc FIELDS.rpgleinc:3\n" + includesFields + "\nAUDIT.rpgleinc:4 CIRCULAR_INCLUDE"},
		{name: "a cycle that nothing includes is read as code", files: map[string]string{
			"A.rpgleinc": "a char(5);\n/copy B.rpgleinc", "B.rpgleinc": "/copy A.rpgleinc",
		}, want: "file:A.rpgleinc INCLUDES file:B.rpgleinc A.rpgleinc:3\nfile:B.rpgleinc INCLUDES file:A.rpgleinc B.rpgleinc:2\nA.rpgleinc:2 UNKNOWN_SYMBOL\nA.rpgleinc:3 CIRCULAR_INCLUDE"},
		{name: "a missing copybook", files: map[string]string{"APP.rpgle": inOrder}, want: "APP.rpgle:3 UNRESOLVED_INCLUDE"},
		{name: "several files for one directive", files: map[string]string{
			"APP.rpgle": strings.ReplaceAll(inOrder, "FIELDS.rpgleinc", "FIELDS"), "a/QRPGLESRC/FIELDS.rpgleinc": fields, "b/QRPGLESRC/FIELDS.rpgleinc": fields,
		}, want: "program:APP INCLUDES file:a/QRPGLESRC/FIELDS.rpgleinc APP.rpgle:3 ?\nprogram:APP INCLUDES file:b/QRPGLESRC/FIELDS.rpgleinc APP.rpgle:3 ?\nAPP.rpgle:3 AMBIGUOUS_REFERENCE"},
	})
}

func TestDamagedFragments(t *testing.T) {
	checkFragments(t, []fragmentCase{
		{name: "a damaged subfield", files: map[string]string{
			"APP.rpgle": "dcl-ds order;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": "a packed(11:2;\nb 5;\n?c int(10);\n" + fields,
		}, want: includesFields + "\nFIELDS.rpgleinc:2 SYNTAX_ERROR\nFIELDS.rpgleinc:3 SYNTAX_ERROR\nFIELDS.rpgleinc:4 SYNTAX_ERROR", variables: `
@FIELDS.rpgleinc:AMOUNTS SUBFIELD packed(11:2) FIELDS.rpgleinc:6
@FIELDS.rpgleinc:CODE SUBFIELD char(10) FIELDS.rpgleinc:5
APP.ORDER DATA_STRUCTURE - APP.rpgle:2`},
		{name: "a predefined word is no parameter", files: map[string]string{
			"APP.rpgle": "dcl-pi *n;\n  /copy FIELDS.rpgleinc\nend-pi;", "FIELDS.rpgleinc": "code *status;",
		}, want: includesFields + "\nFIELDS.rpgleinc:2 SYNTAX_ERROR"},
		// The end-ds can be missing before the directive or after it.
		{name: "no end-ds behind the directive", files: map[string]string{
			"APP.rpgle": "dcl-ds order qualified;\n  id int(10);\n/copy API.rpgleinc\nhelper();", "API.rpgleinc": "dcl-pr helper extpgm('HELPER');\nend-pr;", "HELPER.rpgle": "return;",
		}, want: "program:APP CALLS program:HELPER APP.rpgle:5\nprogram:APP INCLUDES file:API.rpgleinc APP.rpgle:4\nAPP.rpgle:2 SYNTAX_ERROR"},
		{name: "no end-ds, but a subfield follows", files: map[string]string{
			"APP.rpgle": "dcl-ds order qualified;\n  /copy FIELDS.rpgleinc\n  id int(10);\ndcl-s other char(1);\nmissing(1);", "FIELDS.rpgleinc": fields,
		}, want: includesFields + "\nAPP.rpgle:2 SYNTAX_ERROR\nAPP.rpgle:6 UNKNOWN_SYMBOL"},
		{name: "no name of the structure", files: map[string]string{
			"APP.rpgle": "dcl-ds ?;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: includesFields + "\nAPP.rpgle:2 SYNTAX_ERROR\nAPP.rpgle:5 UNKNOWN_SYMBOL"},
		{name: "a structure that is declared twice", files: map[string]string{
			"APP.rpgle": "dcl-ds order;\nend-ds;\ndcl-ds order;\n  /copy FIELDS.rpgleinc\nend-ds;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: "program:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:5\nAPP.rpgle:4 DUPLICATE_DECLARATION\nAPP.rpgle:7 UNKNOWN_SYMBOL"},
		{name: "a procedure that is declared twice", files: map[string]string{
			"APP.rpgle": "dcl-proc total;\nend-proc;\ndcl-proc total;\n  dcl-ds order;\n    /copy FIELDS.rpgleinc\n  end-ds;\nend-proc;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: "program:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:6\nAPP.rpgle:4 DUPLICATE_DECLARATION\nAPP.rpgle:9 UNKNOWN_SYMBOL"},
		{name: "a procedure without a name", files: map[string]string{
			"APP.rpgle": "dcl-proc ?;\n  dcl-ds order;\n    /copy FIELDS.rpgleinc\n  end-ds;\nend-proc;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: "program:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:4\nAPP.rpgle:2 SYNTAX_ERROR\nAPP.rpgle:7 UNKNOWN_SYMBOL"},
		{name: "a subfield twice in one copybook", files: map[string]string{"APP.rpgle": inOrder, "FIELDS.rpgleinc": "code char(1);\ncode char(2);"},
			want: includesFields + "\nFIELDS.rpgleinc:3 DUPLICATE_DECLARATION"},
		// The structure ends in the other file, so this one cannot end it.
		{name: "an end-ds of its own", files: map[string]string{"APP.rpgle": inOrder, "FIELDS.rpgleinc": "code char(1);\nend-ds;\nname char(1);"},
			want: includesFields + "\nFIELDS.rpgleinc:3 SYNTAX_ERROR"},
	})
}

// A real call stays a call, whatever its name is.
func TestCallsNextToFragments(t *testing.T) {
	procedure := func(name string) string {
		return fmt.Sprintf("\ndcl-proc %s;\n  dcl-pi *n int(10);\n    value int(10) const;\n  end-pi;\n  return value;\nend-proc;", name)
	}
	checkFragments(t, []fragmentCase{
		{name: "CHAR", files: map[string]string{
			"APP.rpgle": strings.ReplaceAll(inOrder, "order.id = 1;", "order.id = char(1);\ncallp char(2);\nchar(3);") + procedure("char"), "FIELDS.rpgleinc": fields,
		}, want: "program:APP CALLS procedure:APP.CHAR APP.rpgle:6\nprogram:APP CALLS procedure:APP.CHAR APP.rpgle:7\nprogram:APP CALLS procedure:APP.CHAR APP.rpgle:8\n" + includesFields},
		{name: "PACKED", files: map[string]string{
			"APP.rpgle": strings.ReplaceAll(inOrder, "order.id = 1;", "if packed(1) = packed(2);\nendif;") + procedure("packed"), "FIELDS.rpgleinc": fields,
		}, want: "program:APP CALLS procedure:APP.PACKED APP.rpgle:6\n" + includesFields},
		{name: "exported and visible for the copybook", files: map[string]string{
			"APP.rpgle": inOrder, "FIELDS.rpgleinc": "/copy API.rpgleinc\n" + fields, "API.rpgleinc": "dcl-pr char int(10);\n  value int(10) const;\nend-pr;", "TOOLS.rpgle": strings.ReplaceAll(procedure("char")[1:], "char;", "char export;"),
		}, want: "file:FIELDS.rpgleinc INCLUDES file:API.rpgleinc FIELDS.rpgleinc:2\n" + includesFields + "\nFIELDS.rpgleinc:2 SYNTAX_ERROR"},
		{name: "a procedure that is not declared", files: map[string]string{
			"APP.rpgle": strings.ReplaceAll(inOrder, "= 1;", "= missing(1);"), "FIELDS.rpgleinc": fields,
		}, want: includesFields + "\nAPP.rpgle:6 UNKNOWN_SYMBOL"},
		{name: "in an ordinary copybook", files: map[string]string{
			"APP.rpgle": inOrder + "\n/copy API.rpgleinc", "FIELDS.rpgleinc": fields, "API.rpgleinc": strings.ReplaceAll(procedure("char")[1:]+procedure("twice"), "twice;", "twice;\n  char(1);"),
		}, want: "procedure:@API.rpgleinc:TWICE CALLS procedure:@API.rpgleinc:CHAR API.rpgleinc:9\nprogram:APP INCLUDES file:API.rpgleinc APP.rpgle:8\n" + includesFields},
		{name: "in a fragment, where it cannot stand", files: map[string]string{
			"APP.rpgle": inOrder + "\n/copy API.rpgleinc", "FIELDS.rpgleinc": "/copy API.rpgleinc\ncode char(10);\nhelper(1);\nname char(5);", "API.rpgleinc": procedure("helper")[1:],
		}, want: "file:FIELDS.rpgleinc CALLS procedure:@API.rpgleinc:HELPER FIELDS.rpgleinc:4\nfile:FIELDS.rpgleinc INCLUDES file:API.rpgleinc FIELDS.rpgleinc:2\nprogram:APP INCLUDES file:API.rpgleinc APP.rpgle:8\n" + includesFields + "\nAPP.rpgle:3 SYNTAX_ERROR\nFIELDS.rpgleinc:2 SYNTAX_ERROR"},
	})
}

// A file counts with everything that it means at the places where it is included.
func TestFileAtDifferentPlaces(t *testing.T) {
	shared := map[string]string{
		"APP.rpgle": inOrder, "OTHER.rpgle": "/copy FIELDS.rpgleinc", "FIELDS.rpgleinc": fields,
	}
	withProcedure := maps.Clone(shared)
	withProcedure["FIELDS.rpgleinc"] = "dcl-proc char;\n  tax(1);\nend-proc;\ndcl-proc tax;\nend-proc;\ncode char(10);"
	checkFragments(t, []fragmentCase{
		{name: "no copybook includes it", files: map[string]string{"FIELDS.rpgleinc": fields},
			want: "FIELDS.rpgleinc:2 UNKNOWN_SYMBOL\nFIELDS.rpgleinc:3 UNKNOWN_SYMBOL\nFIELDS.rpgleinc:3 UNKNOWN_SYMBOL", variables: "none"},
		{name: "in a structure and outside", files: shared,
			want: includesFields + "\nprogram:OTHER INCLUDES file:FIELDS.rpgleinc OTHER.rpgle:2\nFIELDS.rpgleinc:2 UNKNOWN_SYMBOL\nFIELDS.rpgleinc:3 UNKNOWN_SYMBOL\nFIELDS.rpgleinc:3 UNKNOWN_SYMBOL", variables: `
@FIELDS.rpgleinc:AMOUNTS SUBFIELD packed(11:2) FIELDS.rpgleinc:3
@FIELDS.rpgleinc:CODE SUBFIELD char(10) FIELDS.rpgleinc:2
APP.ORDER DATA_STRUCTURE - APP.rpgle:2
APP.ORDER.ID SUBFIELD int(10) APP.rpgle:4`},
		// The form of a subfield never proves a call of CHAR.
		{name: "with procedures", files: withProcedure, want: `
procedure:@FIELDS.rpgleinc:CHAR CALLS procedure:@FIELDS.rpgleinc:TAX FIELDS.rpgleinc:3
` + includesFields + `
program:OTHER INCLUDES file:FIELDS.rpgleinc OTHER.rpgle:2
APP.rpgle:3 SYNTAX_ERROR
FIELDS.rpgleinc:7 SYNTAX_ERROR`},
		{name: "in a structure and in an interface", files: map[string]string{
			"APP.rpgle": inOrder, "OTHER.rpgle": "dcl-pi *n;\n  /copy FIELDS.rpgleinc\nend-pi;\namounts(1) = 0;", "FIELDS.rpgleinc": fields,
		}, want: includesFields + "\nprogram:OTHER INCLUDES file:FIELDS.rpgleinc OTHER.rpgle:3"},
		{name: "directives decide", files: map[string]string{
			"APP.rpgle": inOrder + "\n/copy FIELDS.rpgleinc", "FIELDS.rpgleinc": "/if defined(FIELDS)\ncode char(10);\n/else\ndcl-pr helper extpgm('HELPER');\nend-pr;\n/endif",
		}, want: includesFields + "\nprogram:APP INCLUDES file:FIELDS.rpgleinc APP.rpgle:8\nFIELDS.rpgleinc:2 CONDITIONAL_COMPILATION\nFIELDS.rpgleinc:3 UNKNOWN_SYMBOL"},
		{name: "ordinary declarations in a structure", files: map[string]string{
			"APP.rpgle": inOrder, "FIELDS.rpgleinc": "dcl-s total packed(11:2);",
		}, want: includesFields + "\nAPP.rpgle:3 SYNTAX_ERROR"},
	})
}

// The impact of the copybook in ISSUE-066.
func TestImpactOfFragment(t *testing.T) {
	root := writeProject(t, map[string]string{"APP.rpgle": "**FREE\n" + inOrder, "FIELDS.rpgleinc": "**FREE\n" + fields})
	result, err := Analyze(root, Options{Target: new("file:FIELDS.rpgleinc")})
	noError(t, err)
	if got := fmt.Sprintf("%+v", *result.Impact); got != "{Target:file:FIELDS.rpgleinc Complete:true Items:[{EntityID:program:APP Distance:1 Path:[dep:1]}]}" {
		t.Errorf("got %s", got)
	}
}
