package rpgle

import (
	"fmt"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"

	"legacyscope/internal/lexer"
)

// FuzzReferenceExtraction checks the references of any text, and that code
// after a complete statement is always searched, whatever is before it.
func FuzzReferenceExtraction(f *testing.F) {
	for _, text := range readSamples(f) {
		f.Add(text)
	}
	for _, code := range []string{
		"a(b(c)) = d(1).e(2);", "x = a()\nb();", "read F\n*in(5) = *on;", "if (a) and (b);", "callp(e) a...\n  b(c);", "ctl-opt main(a)\nb();", "dcl-proc;\na();", "dcl-proc\n/copy a\nend-proc;\nb();", "dcl-proc a end-proc;\nb();", "dcl-ds\nend-ds;\na();", "dcl-proc a;\nx = b(\nend-proc a;\nc();", "dcl-proc\na();\nend-proc;", "dcl-proc a\nb()\nend-proc c();",
		"for i = a() to (b) by\nc(1);", "return\nendif", "eval(h)\nx = a()\n/copy b\nc();", "x = a(\n/if defined(b)\n1);\n/endif\n", "*", "a.", "a.b(", "else\n*", "a\n%b(1)", "a\n*in", "select\n;", "on-error\na()", "x = a()\n/copy b\n + c();", "if a() an...\n  d (b());", "fo...\nr i = 1 t...\no *hival;", "dcl-f A ext...\n// b\n\nfile('C');", "dcl-f A extdesc('B/C') extfile(d)\nb();", "dcl-f A disk(8) extfile(*extdesc);", "dcl-ds a extname('*LIBL/B' : c) end-ds;", "/copy", "/copy a,b\n/include 'c d' e", "dcl-ds a;\n/copy b/c\nend-ds;", "x = a()\n/copy b\nc();",
		"exec sql select a.*, \"b\" into :c from d/e a where f = 'g;';\nh();", "dcl-proc p;\nexec sql update a set b = c(d);\nend-proc;", "dcl-proc ?;\nexec sql include a;\nexec sql delete from b;\nend-proc;", "exec sql insert into a select * from b;", "exec sql merge into a;exec sql prepare b from :c;",
		"dcl-ds a ext end-ds;", "dcl-ds a ext extname('');\nend-ds;", "dcl-ds *n ext\nend-ds;\na();", "dcl-ds a qualified;\ndcl-ds b ext(c) end-ds;", "dcl-ds ext\next;",
		"a(%paddr(b) : c());", "xml-sax(e) %handler(a : b)\n%xml(c());", "data-into a %data(b()) %parser(%paddr(c))\nd();", "data-gen a\n/copy b\n%data(c)\n%gen('D' : e());", "a = %paddr(b)\nc(%paddr(d));", "dcl-proc;\na(%gen(b));",
	} {
		f.Add(freeLine + code)
		f.Add("       " + strings.ReplaceAll(code, "\n", "\n       "))
	}
	f.Fuzz(func(t *testing.T, text string) {
		unit := Parse(sourceFile("src/a.rpgle"), text)
		checkUnit(t, text, unit)
		checkOrder(t, text)
		if again := Parse(sourceFile("src/a.rpgle"), text); !reflect.DeepEqual(unit, again) {
			t.Fatalf("%q: two results are different", text)
		}

		statements, _ := split("a.rpgle", lexer.Tokenize(text))
		last := len(statements) - 1
		for last >= 0 && statements[last].Kind == statementDirective {
			last--
		}
		if unit.CopybookOnly || strings.LastIndex(text, "**") > 0 || last >= 0 && statements[last].Kind == statementInvalid {
			return // the new text could belong to compile-time data or to a damaged statement
		}
		more := Parse(sourceFile("src/a.rpgle"), text+"\ndcl-proc newProc;\nlastCall(%PADDR(a) :\n%paddr(b));\ndcl-ds newTable ext end-ds;\nend-proc;")
		line := strings.Count(text, "\n") + 3
		want := describeReferences(unit.References) + fmt.Sprintf("\nNEWPROC: CALLS LASTCALL @%d-%d\nNEWPROC: REFERENCES NEWTABLE @%d-%[3]d", line, line+1, line+2)
		if got := describeReferences(more.References); got != strings.TrimPrefix(want, "\n") {
			t.Fatalf("%q: after adding a call and a structure got\n%s\nwant\n%s", text, got, want)
		}
		if got, want := indirectWarnings(more), append(indirectWarnings(unit), fmt.Sprintf("%d-%d", line, line+1)); !slices.Equal(got, want) {
			t.Fatalf("%q: after adding a call got warnings at %q, want %q", text, got, want)
		}

		// The owner of a directive is only unknown inside of such a procedure.
		more = Parse(sourceFile("src/a.rpgle"), text+"\ndcl-proc ?;\n/copy a\nexec sql include b;\nend-proc;\n/copy c\nexec sql include d;")
		want = describeReferences(unit.References) + fmt.Sprintf("\n?: INCLUDES a @%d-%[1]d\n?: INCLUDES B @%d-%[2]d\nINCLUDES c @%d-%[3]d\nINCLUDES D @%d-%[4]d", line, line+1, line+3, line+4)
		if got := describeReferences(more.References); got != strings.TrimPrefix(want, "\n") {
			t.Fatalf("%q: after adding directives got\n%s\nwant\n%s", text, got, want)
		}
	})
}

// FuzzIncludePatterns checks the patterns of any argument in any directory.
func FuzzIncludePatterns(f *testing.F) {
	for _, argument := range []string{
		"QRPGLESRC,MEMBER", "LIB/SRC,MEMBER comment", "MEMBER", "a/b.rpgleinc", "'a b/c.rpgle' // d", "\"it's\"", "../../../a", "/a/../../b.rpgle", "..", "./a//b/", "a\\b.rpgle", "Ä/ß.rpgle", "'a", "*LIBL/A,B", "'a.rpgle'.old", "\"a //b.rpgle\"", "' a/b '", "' '", "'it''s'", "a'b // c", "a*", "a,b,c", ",", "//", "a/../b/./c",
	} {
		f.Add("src/orders", argument)
	}
	f.Fuzz(func(t *testing.T, directory, argument string) {
		directory = path.Clean("/" + directory)[1:]
		if strings.ContainsAny(directory+argument, "\n\r") || strings.ContainsAny(directory, `*\`) { // valid on Linux, but checkPatterns does not know where they come from
			return
		}
		file := path.Join(directory, "a.rpgle")
		text := freeLine + "/copy " + argument + "\nrealCall();"
		unit := Parse(sourceFile(file), text)
		checkUnit(t, text, unit)
		if again := Parse(sourceFile(file), text); !reflect.DeepEqual(unit, again) {
			t.Fatalf("%q: two results are different", text)
		}
		if len(unit.References)+len(unit.Diagnostics) != 2 || unit.References[len(unit.References)-1].Name.Text != "REALCALL" {
			t.Fatalf("%q: the directive must have either a reference or a diagnostic, got\n%s\n%s", text, describeReferences(unit.References), describeDiagnostics(unit.Diagnostics))
		}
		if len(unit.References) == 2 && !strings.Contains(argument, unit.References[0].Name.Text) {
			t.Fatalf("%q: got the name %q", text, unit.References[0].Name.Text)
		}
		// The name is everything between the quotes, and a blank must follow.
		if argument = strings.TrimSpace(argument); len(unit.References) == 2 && (argument[0] == '\'' || argument[0] == '"') {
			rest, isWhole := strings.CutPrefix(argument, argument[:1]+unit.References[0].Name.Text+argument[:1])
			if !isWhole || rest != "" && strings.TrimSpace(rest[:1]) != "" && !unicode.IsSpace([]rune(rest)[0]) {
				t.Fatalf("%q: got the name %q", text, unit.References[0].Name.Text)
			}
		}
	})
}

// FuzzCallExtraction builds statements from parts whose calls are known. Every
// name that starts with "fake" is not a call. Statements that pass procedures
// on are counted, because each of them needs one warning.
func FuzzCallExtraction(f *testing.F) {
	f.Add([]byte{0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9})
	f.Add([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{2, 1, 0, 3, 1, 0, 3, 255, 4, 5, 1, 6, 255, 5, 0, 2, 255, 6, 2, 2})
	f.Add([]byte{0, 8, 3, 5, 255})
	f.Add([]byte{0, 9, 0, 20, 4, 0, 0, 255, 4, 31, 10, 2, 42, 8, 255, 11, 9, 5, 255, 1, 10, 255, 12, 9, 4, 7, 255})
	f.Add([]byte{0, 8, 6, 8, 7, 2, 8, 7, 7, 6, 3, 1, 4, 7, 255, 12, 8, 6, 8, 255})
	f.Add([]byte{7, 255, 8, 255, 9, 255, 10, 0, 255, 11, 0, 3, 5})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 2000 {
			return
		}
		var text strings.Builder
		text.WriteString("**FREE")
		var want []string
		warnings := 0
		call := func() string {
			name := fmt.Sprintf("F%d", len(want))
			want = append(want, name)
			return strings.ToLower(name) + "("
		}
		for len(program) > 0 {
			start := program[0]
			program = program[1:]
			switch start % 13 {
			case 0, 1:
				text.WriteString("\nx = ")
			case 2:
				text.WriteString("\nif ")
			case 3:
				text.WriteString("\nreturn ")
			case 4:
				text.WriteString("\ncallp(e) " + call() + "1) + ")
			case 5:
				text.WriteString("\n" + call() + "1) = ")
			case 6:
				text.WriteString("\nfor i = 1 to (2) by ")
			case 7:
				text.WriteString("\neval-corr x = ")
			case 8:
				text.WriteString("\nexec sql select fakeSQL(1) into :a from fakeTable(2);")
				continue
			case 9:
				text.WriteString("\nx = fakeDamaged(1;")
				continue
			case 10:
				text.WriteString("\nx = fakeMissing(1)\nchain (1) ")
			case 11:
				text.WriteString("\ny = 1 ? fakeInvalid(2);\ndow ")
			case 12:
				text.WriteString("\nCA...\n\n  // fakeComment(6)\n  llp(e) ")
			}
			depth, needsOperand, isIndirect := 0, true, 0
			for len(program) > 0 && program[0] != 255 {
				part := program[0]
				program = program[1:]
				if needsOperand {
					switch part % 11 {
					case 0, 1:
						text.WriteString(call())
						depth++
					case 2:
						text.WriteString("%trim(")
						depth++
					case 3:
						text.WriteString("(")
						depth++
					case 4:
						text.WriteString("'fakeText(1)'")
						needsOperand = false
					case 5:
						text.WriteString("a.fakeField(2)")
						needsOperand = false
					case 6:
						text.WriteString("%fakeBuiltin(3)")
						needsOperand = false
					case 7:
						text.WriteString("// fakeComment(4)\n")
					case 8:
						text.WriteString(call() + ")")
						needsOperand = false
					case 9:
						text.WriteString([]string{"%paddr(", "%Handler(", "%PARSER(", "%gen ("}[part/11%4])
						depth++
						isIndirect = 1
					case 10:
						text.WriteString("'%paddr(' + // %gen(\n %paddrs(1)")
						needsOperand = false
					}
					continue
				}
				switch part % 8 {
				case 0, 1:
					if depth > 0 {
						text.WriteString(")")
						depth--
					}
				case 2:
					text.WriteString(" + ")
					needsOperand = true
				case 3:
					text.WriteString("\n  and ")
					needsOperand = true
				case 4:
					if depth > 0 {
						text.WriteString(" : ")
						needsOperand = true
					}
				case 5:
					text.WriteString(" // fakeComment(5);\n")
				case 6:
					text.WriteString("\n o... // fakeComment(7)\n  R ")
					needsOperand = true
				case 7:
					name := fmt.Sprintf("I%d", len(want))
					want = append(want, name)
					text.WriteString("\n/copy " + name + "\n")
				}
			}
			if len(program) > 0 {
				program = program[1:]
			}
			if needsOperand {
				text.WriteString("1")
			}
			text.WriteString(strings.Repeat(")", depth) + ";")
			warnings += isIndirect
		}
		unit := Parse(sourceFile("a.rpgle"), text.String())
		checkUnit(t, text.String(), unit)
		var got []string
		for _, r := range unit.References {
			got = append(got, r.Name.Text)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s\ngot  %v\nwant %v", text.String(), got, want)
		}
		if got := indirectWarnings(unit); len(got) != warnings {
			t.Fatalf("%s\ngot warnings at %q, want %d", text.String(), got, warnings)
		}
	})
}
