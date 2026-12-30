package rpgle

import (
	"fmt"
	"strings"
	"testing"
)

// ISSUE-118 and ISSUE-121: a parenthesis that is separated from the name starts
// a value, and one directly after the name a call. Only if the name starts a
// line, the parser doubts: arguments and a call inside show that the statement
// is a call, and otherwise the constant is marked.
func TestValuesInParentheses(t *testing.T) {
	blanks := []string{" ", "\t", "\n", "\n\n  ", " // (a);\n", "\n// b = 1;\n\n  // c\n"}
	names := map[string]string{"K": "K", "k": "K", "lo...\n  ng": "LONG", "lo... // (\n\n Ng": "LONG", "const": "CONST", "end": "END"}
	parse := func(t *testing.T, code string, want, problem string) {
		t.Helper()
		texts := []string{freeLine + code, "\n       " + strings.ReplaceAll(code, "\n", "\n       ")}
		for _, text := range append(texts, strings.ReplaceAll(texts[0], "\n", "\r\n"), strings.ReplaceAll(texts[1], "\n", "\r\n")) {
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			if got := describeDeclarations(unit.Declarations); got != want {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, want)
			}
			if got := describeDiagnostics(unit.Diagnostics); got != problem {
				t.Errorf("%q: got\n%s\nwant\n%s", text, got, problem)
			}
			if len(unit.References) != 0 {
				t.Errorf("%q: got\n%s", text, describeReferences(unit.References))
			}
		}
	}
	for _, before := range blanks {
		for name, declared := range names {
			start := "dcl-c" + before + name
			last := func(code string) int { return 2 + strings.Count(code, "\n") }
			for _, between := range blanks {
				for value, known := range map[string]string{
					"(1)": "", "(-1)": "", "((1))": "", "('ABC')": "", "(1 + 2)": "", "(%size(row))": "", "(1) + (2)": "", "(\n1\n)": "", "(*zeros)": "", "(%size(row : *all))": "", "(1 + %max(1 : (2)))": "", "('1:2')": "", "(a)": "", "(a.b(1))": "",
					"1": "", "-1": "", "'ABC'": " = LITERAL(ABC)", "const(1)": "", "const ('ABC')": " = LITERAL(ABC)", "const(('ABC'))": "", "const(-(1))": "", "%time()": "", "%max(1 : 2)": "",
				} {
					code := start + between + value + ";"
					doubt := ""
					if strings.Contains(before, "\n") && value[0] == '(' {
						doubt = " or a call"
					}
					parse(t, code, fmt.Sprintf("CONSTANT %s%s%s @2-%d", declared, known, doubt, last(code)), "")
				}
				for _, value := range []string{"()", "( )", "(())", "( // a\n)", "const()", "Const()", "const(())", "1 + ()", "(1 + ())"} {
					code := start + between + value + ";"
					parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), malformedDeclaration))
				}
				// A call has no known value, but on one line this is still a constant.
				for _, value := range []string{"(a(1))", "(a())", "(1 + (a ( )))", "(%size(b(1)))", "(a(1 : 2))"} {
					code := start + between + value + ";"
					if strings.Contains(before, "\n") {
						parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), missingName))
					} else {
						parse(t, code, fmt.Sprintf("CONSTANT %s @2-%d", declared, last(code)), "")
					}
				}
				// Colons only separate arguments.
				for _, value := range []string{"(1:2)", "(1 : 2 : 3)", "((1:2))", "(%size(row) : 1)", "(1 + (2 : 3))", "(1) + (2 : 3)", "(%max((1 : 2)))", "('a' : 'b')", "(:)"} {
					code, problem := start+between+value+";", malformedDeclaration
					if strings.Contains(before, "\n") {
						problem = missingName
					}
					parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), problem))
				}
				for _, value := range []string{"const(1:2)", "1 : 2", "const((1:2))"} {
					code := start + between + value + ";"
					parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), malformedDeclaration))
				}
				if strings.Contains(before, "\n") {
					// The name on the next line starts an assignment.
					for _, value := range []string{"(1) = 2", "(1).a = 2", "(1).a(2).b += 2", "= (1)", ".a = 1"} {
						code := start + between + value + ";"
						parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), missingName))
					}
				}
				code := start + between + "(1;"
				parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), missingParenthesis))
			}
			// Without anything between the two, this can be a call.
			problem := malformedDeclaration
			if strings.Contains(before, "\n") {
				problem = missingName
			}
			for _, value := range []string{"()", "(1)", "('ABC')", "( 1 )", "((1))", "(1).a = 2", "(\n1)", "(1) + 2"} {
				code := start + value + ";"
				parse(t, code, "", fmt.Sprintf("SYNTAX_ERROR@2-%d %s", last(code), problem))
			}
		}
	}

	open := []string{"SYNTAX_ERROR@2-3 " + missingName}
	checkParseFree(t, []parseCase{
		// Operation codes are followed by operands in parentheses, too. If one
		// starts the line, a constant with its name would hide the calls after it.
		{"operation on the next line", "dcl-c\nif (isValid(x));\n  a();\nendif;", nil, open, []string{": RPG@4-4 a ( ) ;", ": RPG@5-5 endif ;"}},
		{"return on the next line", "dcl-c\nReturn (total(x));", nil, open, nil},
		{"constant with the name of an operation", "dcl-c read (1);\ndcl-c\nif 1;\ndcl-c\nwrite const(1);", []string{"CONSTANT READ @2-2", "CONSTANT IF @3-4", "CONSTANT WRITE @5-6"}, nil, nil},

		{"missing semicolon", "dcl-c\nK (1)\nrealCall();\ndcl-c K\n(1)\nx = 1;", nil, []string{"SYNTAX_ERROR@2-3 " + missingSemicolon, "SYNTAX_ERROR@5-6 " + missingSemicolon}, []string{": RPG@4-4 realCall ( ) ;", ": RPG@7-7 x = 1 ;"}},
		{"a name at the end", "dcl-c\nK (1) + a\ndcl-s x ind;\ndcl-c\nK (1) + a;\ndcl-c\nK (1) + a\nrealCall();", []string{"VARIABLE X ind @4-4", "CONSTANT K or a call @5-6"}, []string{"SYNTAX_ERROR@2-3 " + missingSemicolon, "SYNTAX_ERROR@7-8 " + missingSemicolon}, []string{": RPG@9-9 realCall ( ) ;"}},
		{"unexpected character", "dcl-c K ? (1);", nil, []string{"SYNTAX_ERROR@2-2 The statement contains characters that are not allowed here."}, nil},
		{"indirect call", "dcl-c\nK (%paddr(a));", []string{"CONSTANT K or a call @2-3"}, []string{"UNSUPPORTED_SYNTAX@2-3 " + indirectCalls}, nil},
		// The rule is only for constants.
		{"other declarations", "dcl-s\nhelper (1);\ndcl-pr\nhelper (1);\nend-pr;\ndcl-f\nhelper (1);", nil,
			[]string{"SYNTAX_ERROR@2-3 " + missingName, "SYNTAX_ERROR@4-5 " + missingName, "SYNTAX_ERROR@7-8 " + missingName}, nil},
	})
}
