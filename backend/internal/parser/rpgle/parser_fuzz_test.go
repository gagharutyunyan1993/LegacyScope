package rpgle

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// FuzzDeclarationParser checks the result of any text, and that declarations
// after a complete statement are always found, whatever is before them.
func FuzzDeclarationParser(f *testing.F) {
	for _, text := range readSamples(f) {
		f.Add(text)
	}
	for _, code := range []string{
		"dcl-s a packed(11:2)\nrealCall();", "dcl-ds a qualified;\ndcl-ds b;\nc ind;\nend-ds;", "dcl-proc a export;\ndcl-pi *n extproc(*dclcase) end-pi;", "dcl-pr a extpgm('B/C');\nd ind;",
		"dcl-c a const('b');", "dcl-c a\n'b'\n*inlr = *on;", "dcl-proc;\ndcl-s a ind;\nend-proc\nb();", "dcl-enum a;\nb 1;", "dcl-pr a overload(b);", "dcl-ds a len(5 end-ds;\nend-ds;", "dcl-s a char(b...\n  c\n:d);",
		"dcl-pi *n\nvalue int(10);", "dcl-subf a ind;", "dcl-pr a extproc(*java:'b':'c') end-pr;", "dcl-ds a;\n5 ind;\n*n ind;", "dcl-s", "end-proc)", "dcl-s a ind\n*b", "dcl-c a\n*b\n*c d", "dcl-s a? ind;", "dcl-proc\na();\nend-proc;\ndcl-proc a;", "dcl-ds\na ?= 1;", "dcl-c\na.b = 1;",
		"dcl-ds a psds;\nb *status;\n*n *proc;\nc\n*file;\nend-ds;", "dcl-ds a;\nb ind\nvalue *mode\nc *inp;\nd *unknown;", "dcl-pi *n;\na *parms;", "dcl-s a *size;", "dcl-ds a ext;\nb *out char(1);",
		"dcl-s a pointer(*proc) inz(%paddr(b))\ndcl-c c %paddr('d');", "dcl-ds a;\nb pointer inz(%PADDR(c));\n*n pointer inz(%paddr(c));\nend-ds;", "dcl-f a workstn handler(%paddr(b) : c);\ndcl-f d handler('e');",
		"dcl-pi *n extproc('a') end-pi;\nb ind;", "dcl-proc a export;\nend-proc;\ndcl-pi *n extproc('b');\nc ind;\nend-pi;\nd ind;",
	} {
		f.Add(freeLine + code)
		f.Add("       " + strings.ReplaceAll(code, "\n", "\n       "))
	}
	f.Add("     D a\n       x = 1;\n       dcl-pr b;\n     D c\n       d ind;")
	f.Fuzz(func(t *testing.T, text string) {
		p := parse("a.rpgle", text)
		unit := Parse(sourceFile("a.rpgle"), text)
		checkUnit(t, text, unit)
		if again := Parse(sourceFile("a.rpgle"), text); !reflect.DeepEqual(unit, again) {
			t.Fatalf("%q: two results are different", text)
		}
		source := lexer.Tokenize(text)
		if !reflect.DeepEqual(p.source, source) {
			t.Fatalf("%q: the tokens were changed", text)
		}
		if len(p.blocks) != 0 || len(p.problems) != 0 {
			t.Fatalf("%q: %d blocks and %d problems are left", text, len(p.blocks), len(p.problems))
		}

		statements, _ := split("a.rpgle", source)
		last := len(statements) - 1
		for last >= 0 && statements[last].Kind == statementDirective {
			last--
		}
		if unit.CopybookOnly || strings.LastIndex(text, "**") > 0 || last >= 0 && statements[last].Kind == statementInvalid {
			return // the new text could belong to compile-time data or to a damaged statement
		}
		added := Parse(sourceFile("a.rpgle"), text+"\ndcl-proc newProc;\ndcl-s local ind;\nend-proc;\ndcl-s global ind;\ndcl-ds info;\nword *Status;\ndcl-subf open *file;\nend-ds;"+
			"\ndcl-s target pointer(*proc) inz(%Paddr(a));\ndcl-f display workstn\nhandler('A');")
		more := added.Declarations
		line := strings.Count(text, "\n") + 2
		want := describeDeclarations(unit.Declarations) + fmt.Sprintf("\nPROCEDURE NEWPROC @%d-%d\nVARIABLE NEWPROC/LOCAL ind @%d-%d\nVARIABLE GLOBAL ind @%d-%d", line, line+2, line+1, line+1, line+3, line+3) +
			fmt.Sprintf("\nDATA_STRUCTURE INFO @%d-%[1]d\nSUBFIELD INFO/WORD @%d-%[2]d\nSUBFIELD INFO/OPEN @%d-%[3]d\nVARIABLE TARGET pointer(*proc) @%d-%[4]d\nFILE DISPLAY @%d-%d", line+4, line+5, line+6, line+8, line+9, line+10)
		if got := describeDeclarations(more); got != strings.TrimPrefix(want, "\n") {
			t.Fatalf("%q: after adding declarations got\n%s\nwant\n%s", text, got, want)
		}
		wantWarnings := append(indirectWarnings(unit), fmt.Sprintf("%d-%[1]d", line+8), fmt.Sprintf("%d-%d", line+9, line+10))
		if got := indirectWarnings(added); !slices.Equal(got, wantWarnings) {
			t.Fatalf("%q: after adding declarations got warnings at %q, want %q", text, got, wantWarnings)
		}
	})
}

// FuzzScopeTracking builds programs from whole statements in any order, so
// that blocks are often not closed or closed twice. The owner of a variable or
// a call follows from the last dcl-proc or end-proc alone, because both are
// never inside another declaration.
func FuzzScopeTracking(f *testing.F) {
	statements := []string{
		"dcl-proc p#;", "end-proc;", "dcl-s v#\n ind;", "call#();", "dcl-ds d# qualified;", "end-ds;", "dcl-pi *n;", "end-pi;", "dcl-pr r#;", "end-pr;", "m# int(10);", "exec sql commit;",
		"dcl-ds e# likeds(x);", "dcl-s x# int(10;", "dcl-ds g# len(5;", "dcl-pi *n int(5;", "dcl-pr h# extpgm);", "m# int(10;", "dcl-enum n#;", "end-enum;", "dcl-s x# ind\nother#();", "dcl-ds *n;", "end-proc\nother#();", "/copy a", ";", "end-ds);",
		"?m# int(10);", "5 int(10);", "m#. int(10);", "m# *status;", "m#\n*file;", "m# *unknown;", "dcl-ds e# ext end-ds;",
	}
	const damagedProcedure = "dcl-proc p# export);"
	statements = append(statements, damagedProcedure,
		"dcl-proc\nend-proc;", "dcl-proc p# end-proc;", "dcl-proc\ndcl-pi *n end-pi;", "dcl-ds\nend-ds;", "dcl-pr end-pr;", "end-ds\nend-proc;", "dcl-s x# ind end-proc;", "end-proc\ndcl-ds *n;", "end-proc end#;", "? end-proc;", "dcl-proc\nother#();", "dcl-ds\nq# = 1;",
		"q# = fn(\nend-proc;", "dcl-proc p# export(\nend-proc;", "dcl-s x# char(\n  end-proc;", "q# = fn(\nend-proc);",
		"m# char(\nend-ds;", "q# = fn(\nEND-DS d;", "dcl-ds g# dim(\nend-ds;")
	f.Add([]byte{0, 2, 1, 2, 3})
	f.Add([]byte{0, 3, 0, 3, 1, 3})
	f.Add([]byte{0, 6, 10, 0, 4, 10, 2, 1, 2})
	f.Add([]byte{0, 4, 4, 10, 1, 5, 5, 2})
	f.Add([]byte{29, 14, 10, 3, 22, 3})
	f.Add([]byte{4, 26, 10, 27, 10, 28, 10, 5, 3})
	f.Add(slices.Repeat([]byte{4}, 40))
	f.Add([]byte{8, 10, 11, 1, 18, 10, 2, 9, 19})
	f.Add([]byte{30, 3, 2, 31, 3, 32, 2, 3, 1, 3, 33, 34, 3})
	f.Add([]byte{0, 4, 46, 3, 2, 0, 6, 46, 10, 1, 4, 10, 47, 3, 0, 48, 3, 2, 1, 46, 3})
	f.Add([]byte{0, 4, 10, 35, 3, 0, 36, 3, 0, 37, 10, 5, 3, 0, 38, 2, 0, 39, 3, 0, 40, 3, 23, 1, 3, 0, 41, 3, 1, 0, 42, 3, 43, 3, 0, 44, 3, 0, 45, 3})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 200 {
			return
		}
		var text strings.Builder
		text.WriteString("**FREE")
		var variables, calls, procedures []string
		const unknownOwner = "?" // nothing in a procedure without a name is kept
		owner := ""
		inBlock, members := false, map[string]bool{} // subfields and parameters that must not be taken as code
		line, procedureStart, lastLine := 1, 0, 0
		endProcedure := func() {
			if owner != "" && owner != unknownOwner {
				procedures = append(procedures, fmt.Sprintf("%s@%d-%d", strings.ToUpper(owner), procedureStart, lastLine))
			}
			owner = ""
		}
		for i, b := range program {
			statement := statements[int(b)%len(statements)]
			numbered := strings.ReplaceAll(statement, "#", fmt.Sprint(i))
			text.WriteString("\n" + numbered)
			line++
			switch statement {
			case "dcl-ds d# qualified;", "dcl-ds *n;", "dcl-ds g# len(5;", "dcl-pi *n;", "dcl-pi *n int(5;", "dcl-pr r#;", "dcl-pr h# extpgm);":
				inBlock = true
			case "m# int(10);", "m# *status;", "m#\n*file;", "m# *unknown;":
				members[fmt.Sprintf("m%d", i)] = inBlock
			case "m# int(10;", "?m# int(10);", "5 int(10);", "m#. int(10);", "/copy a", ";":
			default:
				inBlock = false
			}
			switch {
			case strings.HasPrefix(statement, "dcl-proc"):
				endProcedure()
				if strings.HasPrefix(statement, "dcl-proc p#") {
					owner, procedureStart = fmt.Sprintf("p%d", i), line
				} else {
					owner = unknownOwner
				}
				if strings.HasSuffix(statement, "end-proc;") {
					lastLine = line + strings.Count(numbered, "\n")
					endProcedure()
				}
			case strings.HasPrefix(statement, "end-proc"):
				lastLine = line
				endProcedure()
				inBlock = strings.HasSuffix(statement, "dcl-ds *n;")
			case strings.HasSuffix(statement, "end-proc;"):
				lastLine = line + strings.Count(numbered, "\n")
				endProcedure()
			case owner == unknownOwner:
			case strings.HasPrefix(statement, "dcl-s v"):
				variables = append(variables, strings.ToUpper(fmt.Sprintf("%s/v%d", owner, i)))
			}
			if strings.Contains(statement, "#()") && owner != unknownOwner {
				calls = append(calls, strings.ToUpper(owner)+":"+numbered[strings.LastIndex(numbered, "\n")+1:])
			}
			line += strings.Count(numbered, "\n")
			if statement != "/copy a" {
				lastLine = line
			}
		}
		endProcedure()

		p := parse("a.rpgle", text.String())
		unit := Parse(sourceFile("a.rpgle"), text.String())
		checkUnit(t, text.String(), unit)
		var gotVariables, gotCalls, gotProcedures []string
		for _, d := range unit.Declarations {
			switch {
			case d.Kind == model.DeclarationProcedure:
				gotProcedures = append(gotProcedures, fmt.Sprintf("%s@%d-%d", d.Name, d.Location.StartLine, d.Location.EndLine))
			case d.Kind == model.DeclarationVariable && *d.VariableKind == model.VariableKindVariable:
				gotVariables = append(gotVariables, strings.Join(d.Scope, "/")+"/"+d.Name)
			}
		}
		for _, c := range p.code {
			name := c.Tokens[0].Lexeme
			if members[name] {
				t.Fatalf("%s\n%s is taken as code", text.String(), name)
			}
			if strings.HasPrefix(name, "call") || strings.HasPrefix(name, "other") {
				gotCalls = append(gotCalls, strings.Join(c.Scope, "/")+":"+name+"();")
			}
		}
		for _, check := range []struct{ got, want []string }{{gotVariables, variables}, {gotCalls, calls}, {gotProcedures, procedures}} {
			if !reflect.DeepEqual(check.got, check.want) {
				t.Fatalf("%s\ngot  %v\nwant %v", text.String(), check.got, check.want)
			}
		}
	})
}
