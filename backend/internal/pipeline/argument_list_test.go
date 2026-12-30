package pipeline

import "testing"

// ISSUE-121: a list of arguments and a call inside show that the line after a
// damaged dcl-c is a call. The calls after it are kept.
func TestArgumentListsAfterDamagedConstants(t *testing.T) {
	const prototype = "dcl-pr helper extpgm('REAL');\n  a int(10) const;\n  b int(10) const;\nend-pr;\n"
	const want = "program:APP CALLS program:REAL APP.rpgle:5\nprogram:APP INCLUDES file:F.rpgleinc APP.rpgle:2\nAPP.rpgle:3 SYNTAX_ERROR"
	var tests []fragmentCase
	for _, value := range []string{"(1:2)", "(1 : 2 : 3)", "((1:2))", "(isValid(x))", "(a())"} {
		tests = append(tests, fragmentCase{name: value, want: want, variables: "none", files: map[string]string{
			"APP.rpgle": "/copy F.rpgleinc\ndcl-c\nhelper " + value + ";\nhelper(3:4);", "F.rpgleinc": prototype, "REAL.rpgle": "*inlr = *on;",
		}})
	}
	checkFragments(t, append(tests,
		fragmentCase{name: "in one line", want: "APP.rpgle:2 SYNTAX_ERROR", variables: "none", files: map[string]string{"APP.rpgle": "dcl-c K (1:2);"}},
		fragmentCase{name: "arguments of a function", variables: "APP.K CONSTANT - APP.rpgle:2\nAPP.L CONSTANT - APP.rpgle:3", files: map[string]string{"APP.rpgle": "dcl-c K (%size(row : *all));\ndcl-c L ('1:2');"}},
	))
}
