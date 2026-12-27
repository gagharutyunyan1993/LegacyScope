package rpgle

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// checkPatterns checks what must be true for the patterns of any directive.
func checkPatterns(t testing.TB, text string, patterns []string) {
	t.Helper()
	for i, pattern := range patterns {
		name := strings.TrimSuffix(strings.TrimPrefix(pattern, "**/"), ".*")
		if name == "" || path.IsAbs(name) || path.Clean(name) != name || name == "." || name == ".." || strings.HasPrefix(name, "../") || strings.ContainsAny(name, "*\\") {
			t.Fatalf("%q: wrong pattern %q", text, pattern)
		}
		isSQL := len(patterns) == 1 && strings.HasSuffix(pattern, strings.ToUpper(path.Base(pattern))) // EXEC SQL INCLUDE
		if strings.HasPrefix(pattern, "**/") != strings.HasSuffix(pattern, ".*") && !isSQL {
			t.Fatalf("%q: the pattern %q is mixed", text, pattern)
		}
		if slices.Contains(patterns[:i], pattern) {
			t.Fatalf("%q: the pattern %q is repeated", text, pattern)
		}
	}
}

func TestIncludePatterns(t *testing.T) {
	const file = "src/orders/ORDER.rpgle"
	tests := []struct {
		file, directive, name string
		want                  []string
	}{
		{file, "/copy LIB/SRCFILE,MEMBER", "LIB/SRCFILE,MEMBER", []string{"**/LIB/SRCFILE/MEMBER.*", "**/SRCFILE/MEMBER.*"}},
		{file, "/copy SRCFILE,MEMBER", "SRCFILE,MEMBER", []string{"**/SRCFILE/MEMBER.*"}},
		{file, "/copy MEMBER", "MEMBER", []string{"**/QRPGLESRC/MEMBER.*"}},
		{file, "/COPY Lib/QrpgleSrc,Common", "Lib/QrpgleSrc,Common", []string{"**/Lib/QrpgleSrc/Common.*", "**/QrpgleSrc/Common.*"}},
		{file, "/Include a.rpgle", "a.rpgle", []string{"a.rpgle", "src/orders/a.rpgle"}},
		{file, "/copy *LIBL/SRCFILE,MEMBER", "*LIBL/SRCFILE,MEMBER", []string{"**/SRCFILE/MEMBER.*"}},
		{file, "/copy *curlib/SRCFILE,MEMBER", "*curlib/SRCFILE,MEMBER", []string{"**/SRCFILE/MEMBER.*"}},
		{file, "/copy copybooks/customer.rpgleinc", "copybooks/customer.rpgleinc", []string{"copybooks/customer.rpgleinc", "src/orders/copybooks/customer.rpgleinc"}},
		{file, "/copy Copy/Customer", "Copy/Customer", []string{"Copy/Customer", "Copy/Customer.rpgle", "Copy/Customer.rpgleinc", "src/orders/Copy/Customer", "src/orders/Copy/Customer.rpgle", "src/orders/Copy/Customer.rpgleinc"}},
		{file, "/copy v1.2/customer", "v1.2/customer", []string{"v1.2/customer", "v1.2/customer.rpgle", "v1.2/customer.rpgleinc", "src/orders/v1.2/customer", "src/orders/v1.2/customer.rpgle", "src/orders/v1.2/customer.rpgleinc"}},
		// Relative paths stay inside the project.
		{file, "/copy ./a.rpgle", "./a.rpgle", []string{"a.rpgle", "src/orders/a.rpgle"}},
		{file, "/copy ../common/a.rpgle", "../common/a.rpgle", []string{"src/common/a.rpgle"}},
		{file, "/copy x//y/../a.rpgle", "x//y/../a.rpgle", []string{"x/a.rpgle", "src/orders/x/a.rpgle"}},
		{file, "/copy ../../a.rpgle", "../../a.rpgle", []string{"a.rpgle"}},
		{file, "/copy ../../../a.rpgle", "../../../a.rpgle", []string{}},
		{file, "/copy ../../src/orders/a.rpgle", "../../src/orders/a.rpgle", []string{"src/orders/a.rpgle"}},
		{"ORDER.rpgle", "/copy ../a.rpgle", "../a.rpgle", []string{}},
		{"ORDER.rpgle", "/copy copybooks/a.rpgle", "copybooks/a.rpgle", []string{"copybooks/a.rpgle"}},
		{file, "/copy /project/a.rpgle", "/project/a.rpgle", []string{"project/a.rpgle"}},
		{file, "/copy /../a.rpgle", "/../a.rpgle", []string{"a.rpgle"}},
		{file, "/copy common\\a.rpgle", "common\\a.rpgle", []string{"common/a.rpgle", "src/orders/common/a.rpgle"}},
		// In quotes it is always a path.
		{file, "/copy 'my files/a.rpgle'", "my files/a.rpgle", []string{"my files/a.rpgle", "src/orders/my files/a.rpgle"}},
		{file, `/copy "it's a.rpgle" comment`, "it's a.rpgle", []string{"it's a.rpgle", "src/orders/it's a.rpgle"}},
		{file, "/copy 'a,b.rpgle'", "a,b.rpgle", []string{"a,b.rpgle", "src/orders/a,b.rpgle"}},
		{"ORDER.rpgle", "/copy 'MEMBER'", "MEMBER", []string{"MEMBER", "MEMBER.rpgle", "MEMBER.rpgleinc"}},
		{file, "/copy \"team //docs/a.rpgleinc\"", "team //docs/a.rpgleinc", []string{"team /docs/a.rpgleinc", "src/orders/team /docs/a.rpgleinc"}},
		{file, "/copy 'team //docs/a.rpgleinc' // it's", "team //docs/a.rpgleinc", []string{"team /docs/a.rpgleinc", "src/orders/team /docs/a.rpgleinc"}},
		{file, "/copy \"a.rpgle\" // 5\"", "a.rpgle", []string{"a.rpgle", "src/orders/a.rpgle"}},
		{file, "/copy 'a.rpgle' comment", "a.rpgle", []string{"a.rpgle", "src/orders/a.rpgle"}},
		{file, "/copy ' Sales/a.rpgleinc'", " Sales/a.rpgleinc", []string{" Sales/a.rpgleinc", "src/orders/ Sales/a.rpgleinc"}},
		{"ORDER.rpgle", "/copy \"a.rpgle \"", "a.rpgle ", []string{"a.rpgle "}},
		// Everything after a blank is a comment.
		{file, "/copy SRCFILE,MEMBER // prices, a/b", "SRCFILE,MEMBER", []string{"**/SRCFILE/MEMBER.*"}},
		{file, "/copy \t MEMBER\tprices, a/b", "MEMBER", []string{"**/QRPGLESRC/MEMBER.*"}},
		{file, "/copy\u00a0MEMBER\u00a0prices", "MEMBER", []string{"**/QRPGLESRC/MEMBER.*"}},
		{file, "/copy 'a.rpgle' // it's", "a.rpgle", []string{"a.rpgle", "src/orders/a.rpgle"}},
		{file, "/copy Größe/Maß.rpgle", "Größe/Maß.rpgle", []string{"Größe/Maß.rpgle", "src/orders/Größe/Maß.rpgle"}},
	}
	for _, tt := range tests {
		// Every copybook can include others, whatever its format is.
		for _, text := range []string{freeLine + tt.directive, "\n      " + tt.directive} {
			unit := Parse(sourceFile(tt.file), text)
			checkUnit(t, text, unit)
			if len(unit.References) != 1 || len(unit.Diagnostics) != 0 {
				t.Errorf("%q: got\n%s\n%s", text, describeReferences(unit.References), describeDiagnostics(unit.Diagnostics))
				continue
			}
			r := unit.References[0]
			if r.Type != model.DependencyIncludes || r.Name.Text != tt.name || !slices.Equal(r.PathPatterns, tt.want) || r.Location.StartLine != 2 || len(r.Scope) != 0 {
				t.Errorf("%q: got %+v, want %q with %q", text, r, tt.name, tt.want)
			}
		}
	}
}

func TestIncludes(t *testing.T) {
	const (
		noFile            = "The directive does not name a file."
		invalidCharacters = "The statement contains characters that are not allowed here."
	)
	checkReferencesFree(t, []referenceCase{
		{"wherever they are", "/copy A\ndcl-proc p;\n  dcl-ds row;\n  /include B\n    id int(10);\n  end-ds;\nend-proc;\n/copy A",
			[]string{"INCLUDES A @2-2", "P: INCLUDES B @5-5", "INCLUDES A @9-9"}, nil},
		{"order", "a();\n/copy B\nc();", []string{"CALLS A @2-2", "INCLUDES B @3-3", "CALLS C @4-4"}, nil},
		{"inside a statement", "x = a()\n/copy B\nc();", []string{"INCLUDES B @3-3", "CALLS C @4-4"}, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"procedure without a name", "dcl-proc;\n/copy A\nend-proc;\n/copy B\ndcl-proc p;\n/copy C\nend-proc;", []string{"?: INCLUDES A @3-3", "INCLUDES B @5-5", "P: INCLUDES C @7-7"}, []string{"SYNTAX_ERROR@2-2 " + missingName}},
		{"procedure without a name and without an end", "dcl-proc;\n/copy A\ndcl-proc p;\n/include B\nend-proc;\n/copy C", []string{"?: INCLUDES A @3-3", "P: INCLUDES B @5-5", "INCLUDES C @7-7"}, []string{"SYNTAX_ERROR@2-2 " + missingName}},
		{"procedure without a readable name", "dcl-proc na?me;\n/include A\nend-proc;\n/include B", []string{"?: INCLUDES A @3-3", "INCLUDES B @5-5"}, []string{"SYNTAX_ERROR@2-2 " + invalidCharacters}},
		{"in the statement with the unreadable name", "dcl-proc na?me\n/copy A\nexport;\nend-proc;\n/copy B", []string{"?: INCLUDES A @3-3", "INCLUDES B @6-6"}, []string{"SYNTAX_ERROR@2-4 " + invalidCharacters}},
		{"structures in a procedure without a name", "dcl-proc;\ndcl-ds a;\n/copy A\nend-ds;\ndcl-ds;\n/copy B\nend-ds;\n/copy C\nend-proc;", []string{"?: INCLUDES A @4-4", "?: INCLUDES B @7-7", "?: INCLUDES C @9-9"}, []string{"SYNTAX_ERROR@2-2 " + missingName, "SYNTAX_ERROR@6-6 " + missingName}},
		{"structure without a name", "dcl-ds;\n/copy A\nend-ds;\ndcl-proc p;\ndcl-ds;\n/copy B\nend-ds;\nend-proc;", []string{"INCLUDES A @3-3", "P: INCLUDES B @7-7"}, []string{"SYNTAX_ERROR@2-2 " + missingName, "SYNTAX_ERROR@6-6 " + missingName}},
		{"other directives", "/free\n/title copy A\n/end-free", nil, nil},
		{"in compile-time data", "x = 1;\n**CTDATA A\n/copy B", nil, nil},
		{"no file", "/copy\n/include // A\n/copy ,A\n/copy A,\n/copy A/,B\n/copy /A,B\n/copy A/B/C,D\n/copy A,B,C\n/copy A,B/C\n/copy ''\n/copy ' '\n/copy 'A\n/copy A/\n/copy .\n/copy ..\n/copy A/..\n/copy /\n/copy A/*.rpgle\n/copy A,*\n/copy *LIBL,A\n/copy ../A,B\n/copy A,..\n/copy 'a.rpgle'.old\n/copy \"a.rpgle\"other\n/copy 'it''s.rpgle'\n/copy 'a.rpgle'// b\n/copy \"a.rpgle'\n/copy 'A/ '\nreal();",
			[]string{"CALLS REAL @30-30"}, func() (diagnostics []string) {
				for line := 2; line <= 29; line++ {
					diagnostics = append(diagnostics, strings.ReplaceAll("SYNTAX_ERROR@#-# ", "#", strconv.Itoa(line))+noFile)
				}
				return diagnostics
			}()},
	})
}
