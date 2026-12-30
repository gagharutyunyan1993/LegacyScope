package pipeline

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

const (
	helperPrototype = "dcl-pr helper extpgm('REAL');\n  a int(10) const;\n  b int(10) const;\nend-pr;\n"
	callsHelper     = "program:APP CALLS program:REAL APP.rpgle:"
)

// ISSUE-121: a damaged dcl-c before a call must not hide the calls after it.
// Every program calls HELPER in its last line.
func TestAmbiguousConstants(t *testing.T) {
	type project struct {
		name, before string
		files        map[string]string
		want         string // without the call and the damaged declaration
	}
	const included = "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\n"
	projects := []project{
		{"in the program", helperPrototype, nil, ""},
		{"in a copybook", "/copy F.rpgleinc\n", map[string]string{"F.rpgleinc": helperPrototype}, included},
		{"in a nested copybook", "/copy F.rpgleinc\n", map[string]string{"F.rpgleinc": "/copy G.rpgleinc", "G.rpgleinc": helperPrototype}, "file:F.rpgleinc INCLUDES file:G.rpgleinc F.rpgleinc:2\n" + included},
	}
	check := func(p project, before, name, between, value, last string) {
		t.Helper()
		code := p.before + "dcl-c" + before + name + between + value + ";\n" + last
		for _, text := range []string{code, strings.ReplaceAll(code, "\n", "\r\n")} {
			files := map[string]string{"APP.rpgle": "**FREE\n" + text, "REAL.rpgle": "**FREE\n*inlr = *on;"}
			for path, text := range p.files {
				files[path] = "**FREE\n" + text
			}
			result := resolveFiles(t, files)
			lines := strings.Split(p.want+callsHelper+fmt.Sprint(strings.Count(code, "\n")+2), "\n")
			slices.Sort(lines)
			want := strings.Join(lines, "\n") + fmt.Sprintf("\nAPP.rpgle:%d SYNTAX_ERROR", strings.Count(p.before, "\n")+2)
			if got := describeResult(result); got != want {
				t.Errorf("%s: %q: got\n%s\nwant\n%s", p.name, code, got, want)
			}
			if len(result.Variables) != 0 {
				t.Errorf("%s: %q: got the variables\n%s", p.name, code, describeVariables(result))
			}
		}
	}
	values := []string{"(1:2)", "(1:2:3)", "(1)", "('ABC')", "(isValid(x))", "(a())", "((1 + 2) * 3)", "(%size(row : *all))", "('1:2')", "(-1)", "(\n  1\n)", "()"}
	for _, p := range projects {
		for _, value := range values {
			check(p, "\n", "helper", " ", value, "helper(3:4);")
		}
		check(p, "\n", "helper", " ", "(1)", "x = 1; helper(3:4);")
	}
	// The tests of the parser combine all of these with each other.
	for _, before := range []string{"\n", "\n\n  ", " // helper (\n"} {
		for _, name := range []string{"HELPER", "hel...\n  per"} {
			for _, between := range []string{" ", "\n", " // a (b)\n"} {
				check(projects[1], before, name, between, "(1)", "helper(3:4);")
			}
		}
	}
}

func TestVisibilityOfAmbiguousConstants(t *testing.T) {
	const (
		damaged    = "dcl-c\nhelper (1);\n"
		procedure  = "dcl-proc helper;\nend-proc;\n"
		constant   = "CONSTANT - APP.rpgle:"
		unknown    = "UNKNOWN_SYMBOL"
		onlySyntax = "SYNTAX_ERROR"

		// The constant is used wherever the copybook is included without the
		// procedure, so it stays, even if there is no such place yet.
		inCopybook = "@C.rpgleinc:HELPER CONSTANT - C.rpgleinc:2"
	)
	real := func(files map[string]string) map[string]string {
		files["REAL.rpgle"] = "*inlr = *on;"
		return files
	}
	checkFragments(t, []fragmentCase{
		{name: "prototype after it", files: real(map[string]string{"APP.rpgle": damaged + "helper(3:4);\n" + helperPrototype}), want: callsHelper + "4\nAPP.rpgle:2 " + onlySyntax, variables: "none"},
		{name: "extproc", files: map[string]string{"APP.rpgle": "dcl-pr helper extproc('work') end-pr;\n" + damaged + "helper(3:4);", "LIB.rpgle": "dcl-proc work export;\n  dcl-pi *n extproc('work') end-pi;\nend-proc;"},
			want: "program:APP CALLS procedure:LIB.WORK APP.rpgle:5\nAPP.rpgle:3 " + onlySyntax, variables: "none"},
		{name: "local procedure", files: map[string]string{"APP.rpgle": damaged + "helper(3:4);\n" + procedure}, want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:4\nAPP.rpgle:2 " + onlySyntax, variables: "none"},
		{name: "in a procedure", files: map[string]string{"APP.rpgle": "dcl-proc p;\n" + damaged + "helper(3:4);\nend-proc;\n" + procedure}, want: "procedure:APP.P CALLS procedure:APP.HELPER APP.rpgle:5\nAPP.rpgle:3 " + onlySyntax, variables: "none"},
		{name: "prototype in a procedure", files: real(map[string]string{"APP.rpgle": damaged + "dcl-proc p;\n" + helperPrototype + "helper(3:4);\nend-proc;"}),
			want: "procedure:APP.P CALLS program:REAL APP.rpgle:9", variables: "APP.HELPER " + constant + "2"},
		{name: "column-limited", files: real(map[string]string{"APP.rpgle": "/copy F.rpgleinc\nhelper(3:4);", "F.rpgleinc": "       dcl-pr helper extpgm('REAL');\n       end-pr;\n       dcl-c\n         helper (1);"}),
			want: callsHelper + "3\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nF.rpgleinc:3 " + onlySyntax, variables: "none"},
		{name: "several", files: real(map[string]string{"APP.rpgle": helperPrototype + damaged + damaged + "helper(3:4);"}), want: callsHelper + "10\nAPP.rpgle:6 " + onlySyntax + "\nAPP.rpgle:8 " + onlySyntax, variables: "none"},

		// The name of a copybook is also visible where the copybook is included.
		{name: "two copybooks", files: real(map[string]string{"APP.rpgle": "/copy C.rpgleinc\n/copy F.rpgleinc\nhelper(3:4);", "C.rpgleinc": damaged, "F.rpgleinc": helperPrototype}),
			want: callsHelper + "4\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:2\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:3\nC.rpgleinc:2 " + onlySyntax, variables: inCopybook},
		{name: "through another copybook", files: real(map[string]string{"APP.rpgle": "/copy B.rpgleinc\n/copy F.rpgleinc\nhelper(3:4);", "B.rpgleinc": "/copy C.rpgleinc", "C.rpgleinc": damaged, "F.rpgleinc": helperPrototype}),
			want: "file:B.rpgleinc INCLUDES file:C.rpgleinc B.rpgleinc:2\n" + callsHelper + "4\nprogram:APP INCLUDES file:B.rpgleinc APP.rpgle:2\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:3\nC.rpgleinc:2 " + onlySyntax, variables: inCopybook},
		{name: "prototype in the program", files: real(map[string]string{"APP.rpgle": "/copy C.rpgleinc\nhelper(3:4);\n" + helperPrototype, "C.rpgleinc": damaged}),
			want: callsHelper + "3\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:2\nC.rpgleinc:2 " + onlySyntax, variables: inCopybook},
		{name: "copybook of a procedure", files: real(map[string]string{"APP.rpgle": helperPrototype + "dcl-proc p;\n/copy C.rpgleinc\nhelper(3:4);\nend-proc;", "C.rpgleinc": damaged}),
			want: "procedure:APP.P CALLS program:REAL APP.rpgle:8\nprocedure:APP.P INCLUDES file:C.rpgleinc APP.rpgle:7\nC.rpgleinc:2 " + onlySyntax, variables: inCopybook},
		{name: "copybooks that include each other", files: real(map[string]string{"APP.rpgle": "/copy C.rpgleinc\nhelper(3:4);", "C.rpgleinc": damaged + "/copy F.rpgleinc", "F.rpgleinc": "/copy C.rpgleinc\n" + helperPrototype}),
			want: "file:C.rpgleinc INCLUDES file:F.rpgleinc C.rpgleinc:4\nfile:F.rpgleinc INCLUDES file:C.rpgleinc F.rpgleinc:2\n" + callsHelper + "3\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:2\nC.rpgleinc:2 " + onlySyntax + "\nC.rpgleinc:4 CIRCULAR_INCLUDE", variables: "none"},

		// Nothing else with the name is visible.
		{name: "no declaration", files: map[string]string{"APP.rpgle": damaged + "helper(3:4);"}, want: "APP.rpgle:4 " + unknown, variables: "APP.HELPER " + constant + "2"},
		{name: "procedure of another program", files: map[string]string{"APP.rpgle": damaged + "x = helper;", "OTHER.rpgle": "helper(3:4);\n" + procedure},
			want: "program:OTHER CALLS procedure:OTHER.HELPER OTHER.rpgle:2", variables: "APP.HELPER " + constant + "2"},
		{name: "copybook of another program", files: real(map[string]string{"APP.rpgle": damaged, "OTHER.rpgle": "/copy F.rpgleinc\nhelper(3:4);", "F.rpgleinc": helperPrototype}),
			want: "program:OTHER CALLS program:REAL OTHER.rpgle:3\nprogram:OTHER INCLUDES file:F.rpgleinc OTHER.rpgle:2", variables: "APP.HELPER " + constant + "2"},
		{name: "local prototype elsewhere", files: real(map[string]string{"APP.rpgle": "dcl-proc p;\n" + helperPrototype + "end-proc;\ndcl-proc q;\n" + damaged + "end-proc;"}),
			want: "", variables: "APP.Q.HELPER " + constant + "9"},

		// The nearest declaration counts, as for every name.
		{name: "array", files: real(map[string]string{"APP.rpgle": "/copy F.rpgleinc\ndcl-s helper int(10) dim(5);\nx = helper(3);\n" + damaged, "F.rpgleinc": helperPrototype}),
			want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nAPP.rpgle:5 DUPLICATE_DECLARATION", variables: "APP.HELPER VARIABLE int(10) APP.rpgle:3"},
		{name: "array after it", files: map[string]string{"APP.rpgle": damaged + "dcl-s helper int(10) dim(5);\nx = helper(3);"}, want: "APP.rpgle:4 DUPLICATE_DECLARATION\nAPP.rpgle:5 " + unknown, variables: "APP.HELPER " + constant + "2"},
		{name: "array and prototype", files: real(map[string]string{"APP.rpgle": "/copy F.rpgleinc\ndcl-s helper int(10) dim(5);\nx = helper(3);", "F.rpgleinc": helperPrototype}), want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2"},

		// A constant whose name stands next to dcl-c is a constant.
		{name: "one line", files: real(map[string]string{"APP.rpgle": "/copy F.rpgleinc\ndcl-c helper (1);", "F.rpgleinc": helperPrototype}), want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2", variables: "APP.HELPER " + constant + "3"},
		{name: "value on the next line", files: real(map[string]string{"APP.rpgle": "/copy F.rpgleinc\ndcl-c helper\n(1);", "F.rpgleinc": helperPrototype}), want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2", variables: "APP.HELPER " + constant + "3"},
		{name: "not in parentheses", files: real(map[string]string{"APP.rpgle": "/copy F.rpgleinc\ndcl-c\nhelper 1;", "F.rpgleinc": helperPrototype}), want: "program:APP INCLUDES file:F.rpgleinc APP.rpgle:2", variables: "APP.HELPER " + constant + "3"},
		{name: "same scope in one line", files: real(map[string]string{"APP.rpgle": helperPrototype + "dcl-c helper (1);\nhelper(3:4);"}), want: callsHelper + "7\nAPP.rpgle:6 DUPLICATE_DECLARATION", variables: "none"},

		// Damaged headers before other statements.
		{name: "call inside", files: map[string]string{"APP.rpgle": "dcl-c\nother (helper(x));\nhelper(3:4);\n" + procedure}, want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:4\nAPP.rpgle:2 " + onlySyntax, variables: "none"},
		{name: "assignment", files: map[string]string{"APP.rpgle": "dcl-c\nhelper (1) = 2;\nhelper(3:4);\n" + procedure}, want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:4\nAPP.rpgle:2 " + onlySyntax, variables: "none"},
		{name: "if and return", files: map[string]string{"APP.rpgle": "dcl-c\nif (helper(1));\nhelper(3:4);\nendif;\ndcl-c\nreturn (helper(1));\n" + procedure}, want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:4\nAPP.rpgle:2 " + onlySyntax + "\nAPP.rpgle:6 " + onlySyntax, variables: "none"},
		{name: "in an enumeration", files: map[string]string{"APP.rpgle": "dcl-enum e;\n" + damaged + "end-enum;\nhelper(3:4);\n" + procedure}, want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:6\nAPP.rpgle:2 UNSUPPORTED_SYNTAX", variables: "none"},
		{name: "in an enumeration and outside", files: map[string]string{"APP.rpgle": "dcl-enum e;\n/copy C.rpgleinc\nend-enum;\nhelper(3:4);\n" + procedure, "C.rpgleinc": damaged}, want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:5\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:3\nAPP.rpgle:2 UNSUPPORTED_SYNTAX", variables: "none"},
		{name: "in two places", files: map[string]string{"APP.rpgle": "/copy C.rpgleinc\ndcl-enum e;\n/copy C.rpgleinc\nend-enum;\nhelper(3:4);\n" + procedure, "C.rpgleinc": damaged},
			want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:6\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:2\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:4\nAPP.rpgle:3 UNSUPPORTED_SYNTAX\nC.rpgleinc:2 " + onlySyntax, variables: inCopybook},
		{name: "one of two programs", files: map[string]string{"APP.rpgle": "/copy C.rpgleinc\nhelper(3:4);\n" + procedure, "OTHER.rpgle": "/copy C.rpgleinc\n", "C.rpgleinc": damaged},
			want: "program:APP CALLS procedure:APP.HELPER APP.rpgle:3\nprogram:APP INCLUDES file:C.rpgleinc APP.rpgle:2\nprogram:OTHER INCLUDES file:C.rpgleinc OTHER.rpgle:2\nC.rpgleinc:2 " + onlySyntax, variables: inCopybook},

		// A constant that is in doubt still has a value that is not known.
		{name: "name of a program", files: map[string]string{"APP.rpgle": "dcl-c\nK ('REAL');\ndcl-pr run extpgm(K) end-pr;\nrun();"}, want: "APP.rpgle:5 DYNAMIC_CALL", variables: "APP.K " + constant + "2"},
	})
}

// The project of the review and its variants.
func TestImpactOfAmbiguousConstants(t *testing.T) {
	for _, value := range []string{"(1:2)", "(1)", "(isValid(x))"} {
		project := writeProject(t, map[string]string{
			"APP.rpgle":   "**FREE\n/copy F.rpgleinc\ndcl-c\nhelper " + value + ";\nhelper(3:4);\n",
			"F.rpgleinc":  "**FREE\n" + helperPrototype,
			"REAL.rpgle":  "**FREE\n*inlr = *on;\n",
			"OTHER.rpgle": "**FREE\ndcl-c\nK (1);\n",
		})
		result, err := Analyze(project, Options{Target: new("program:REAL")})
		noError(t, err)
		if items := result.Impact.Items; len(items) != 1 || items[0].EntityID != "program:APP" || items[0].Distance != 1 || result.Impact.Complete {
			t.Errorf("%s: got %+v", value, result.Impact)
		}
		if len(result.Dependencies) != 2 || result.Dependencies[0].Resolution != model.ResolutionExact || result.Dependencies[0].Evidence.StartLine != 5 {
			t.Errorf("%s: got the dependencies %+v", value, result.Dependencies)
		}
		if len(result.Variables) != 1 || result.Variables[0].Name != "K" {
			t.Errorf("%s: got the variables %+v", value, result.Variables)
		}
		if d := result.Diagnostics; len(d) != 1 || d[0].Code != model.DiagnosticSyntaxError || d[0].Location.StartLine != 3 || d[0].Location.EndLine != 4 {
			t.Errorf("%s: got the diagnostics %+v", value, d)
		}
	}
}
