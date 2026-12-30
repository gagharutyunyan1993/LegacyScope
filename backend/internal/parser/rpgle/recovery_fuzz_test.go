package rpgle

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// layouts are what can stand between two words.
var layouts = []string{" ", "\n", "\n\n  ", " // end-ds;\n", "\n// ) end-proc;\n\n  // b\n", "\t"}

// FuzzDamagedStructures writes data structures that are nested in each other,
// in the file and in procedures. Some subfields have an open parenthesis, and
// the end of the structure may follow. A simple version knows which
// declarations and problems must be found: a damaged subfield is left out, and
// nothing else changes. Prototypes, interfaces and enumerations with a damaged
// member stand between them.
func FuzzDamagedStructures(f *testing.F) {
	f.Add([]byte{0, 0, 0, 1, 2, 1, 0, 0, 3, 0, 0, 1})
	f.Add([]byte{4, 0, 0, 0, 0, 0, 1, 2, 1, 0, 0, 3, 1, 0, 1, 2, 3, 0, 0, 5, 0, 1, 4, 0})
	f.Add([]byte("nested structures, damaged subfields and procedures"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650 0101020305081321"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 300 {
			return
		}
		take := func(count int) int {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return int(b) % count
		}
		var text strings.Builder
		text.WriteString("**FREE\n")
		var declarations, problems []string
		scope := []string{}  // names of the open declarations
		procedures := 0      // 1 if the first of them is a procedure
		procedureIndex := -1 // of its line in declarations
		line := func() int { return strings.Count(text.String(), "\n") + 1 }
		declare := func(kind, name, suffix string, start int) {
			declarations = append(declarations, fmt.Sprintf("%s %s%s @%d-%d", kind, strings.Join(append(slices.Clone(scope), name), "/"), suffix, start, line()))
		}
		structures := func() int { return len(scope) - procedures }
		closeStructure := func() {
			name := ""
			if take(2) == 0 {
				name = layouts[take(len(layouts))] + strings.ToLower(scope[len(scope)-1])
			}
			text.WriteString([]string{"end-ds", "END-DS", "End-Ds"}[take(3)] + name + []string{"", " ", " // a\n"}[take(3)] + ";\n")
			scope = scope[:len(scope)-1]
		}
		for i := 0; len(program) > 0; i++ {
			name := fmt.Sprintf("N%d", i)
			start := line()
			switch kind := take(6); {
			case kind == 0 && structures() < 5:
				text.WriteString("dcl-ds " + name + " qualified;")
				declare("DATA_STRUCTURE", name, "", start)
				text.WriteString("\n")
				scope = append(scope, name)
			case kind == 1 && structures() > 0:
				closeStructure()
			case kind == 2 && structures() > 0: // a damaged subfield before the end
				damaged := []string{"%s char(", "%s packed(11:", "%s char(%%len(", "%s int(10) dim(", "%s char(10) inz(", "dcl-subf %s char(", "%s char(5 +", "%s like(a("}[take(8)]
				fmt.Fprintf(&text, damaged, name)
				problems = append(problems, fmt.Sprintf("SYNTAX_ERROR@%d-%d %s", start, start, missingParenthesis))
				between := layouts[take(len(layouts))]
				if !strings.Contains(between, "\n") {
					between += "\n"
				}
				text.WriteString(between)
				closeStructure()
			case kind == 3 && structures() > 0: // a subtraction with the same words
				text.WriteString(name + " char(\n  end-ds);")
				declare("SUBFIELD", name, " char(end-ds)", start)
				text.WriteString("\n")
			case kind == 5 && structures() == 0: // another block with a damaged member
				block := []string{"pr", "pi", "enum"}[take(3)]
				switch header := "dcl-" + block + " "; block {
				case "pr":
					text.WriteString(header + name + " extpgm('T');")
					declare("PROTOTYPE", name, " -> PROGRAM LITERAL(T)", start)
				case "pi":
					text.WriteString(header + "*n;")
				case "enum":
					text.WriteString(header + name + ";")
					problems = append(problems, fmt.Sprintf("UNSUPPORTED_SYNTAX@%d-%[1]d %s", start, unsupportedEnumeration))
				}
				if take(2) == 0 { // an undamaged member
					text.WriteString("\n")
					member := line()
					text.WriteString(map[string]string{"pr": "m ind;", "pi": "m" + name + " ind;", "enum": "m 1;"}[block])
					if block == "pi" {
						declare("PARAMETER", "M"+name, " ind", member)
					}
				}
				text.WriteString("\n")
				problems = append(problems, fmt.Sprintf("SYNTAX_ERROR@%d-%[1]d %s", line(), missingParenthesis))
				text.WriteString(name + []string{" char(", " packed(11:", " const((1 +", " (", " int(10) dim(%size("}[take(5)])
				between := layouts[take(len(layouts))]
				if !strings.Contains(between, "\n") {
					between += "\n"
				}
				text.WriteString(between + []string{"end-", "END-", "End-"}[take(3)] + block + []string{"", " " + name, "\n" + name}[take(3)] + ";\n")
			case kind == 4 && structures() == 0:
				if procedures > 0 {
					declarations[procedureIndex] += fmt.Sprint(line())
					text.WriteString("end-proc;\n")
					scope, procedures = []string{}, 0
					continue
				}
				text.WriteString("dcl-proc " + name + ";\n")
				procedureIndex = len(declarations)
				declarations = append(declarations, fmt.Sprintf("PROCEDURE %s @%d-", name, start))
				scope, procedures = []string{name}, 1
			case structures() > 0:
				text.WriteString(name + " ind;")
				declare("SUBFIELD", name, " ind", start)
				text.WriteString("\n")
			default:
				text.WriteString("dcl-s " + name + " ind;")
				declare("VARIABLE", name, " ind", start)
				text.WriteString("\n")
			}
		}
		for structures() > 0 {
			closeStructure()
		}
		if procedures > 0 {
			declarations[procedureIndex] += fmt.Sprint(line())
			text.WriteString("end-proc;")
		}

		unit := Parse(sourceFile("a.rpgle"), text.String())
		checkUnit(t, text.String(), unit)
		if got, want := describeDeclarations(unit.Declarations), strings.Join(declarations, "\n"); got != want {
			t.Fatalf("%s\ngot\n%s\nwant\n%s", text.String(), got, want)
		}
		if got, want := describeDiagnostics(unit.Diagnostics), strings.Join(problems, "\n"); got != want {
			t.Fatalf("%s\ngot\n%s\nwant\n%s", text.String(), got, want)
		}
	})
}

// FuzzConstants writes constants whose name and value stand in the same or in
// different lines. What is between the words must not matter, except that a
// parenthesis directly after the name is that of a call. A name that starts a
// line can also belong to a call: with arguments or a call inside, it does.
func FuzzConstants(f *testing.F) {
	for i := range byte(60) {
		f.Add([]byte{i % 6, i / 6, i, i / 2, i % 5, i % 3, i % 7, i})
	}
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 200 {
			return
		}
		take := func(count int) int {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return int(b) % count
		}
		names := []string{"K", "total", "lo...\n  ng", "const", "Read", "if"}
		numbers := []string{"1", "-1", "1 + 2", "%size(row)", "a", "*zeros", "%size(row : *all)"}
		const others = 5 // how many of these can stand only in parentheses
		inside := append(slices.Clone(numbers), "'T'", "'1:2'", "", "1 : 2", "a(1 : 2)")
		text := "**FREE"
		var declarations, problems, calls []string
		for i := 0; len(program) > 0; i++ {
			text += "\n"
			start := strings.Count(text, "\n") + 1
			before, name := layouts[take(len(layouts))], names[take(len(names))]
			between := append(slices.Clone(layouts), "")[take(len(layouts)+1)]
			// value is what stands after the name.
			value, isKnown, isEmpty, hasColon, hasCall := "", false, false, false, false
			switch take(6) {
			case 0:
				value = numbers[take(len(numbers))]
			case 1:
				value, isKnown = "'T'", true
			case 2:
				value, isKnown = "const('T')", true
			case 3:
				value, isEmpty = "const()", true
			case 4, 5:
				value = inside[take(len(numbers)+others)]
				isEmpty, hasColon, hasCall = value == "", value == "1 : 2", value == "a(1 : 2)"
				for range 1 + take(3) {
					value = "(" + value + ")"
				}
			}
			inParentheses := value[0] == '('
			if between == "" && !inParentheses {
				between = " " // otherwise it is another name
			}
			text += "dcl-c" + before + name + between + value + ";"
			end := strings.Count(text, "\n") + 1
			isOperation := name == "Read" || name == "if"
			isNextLine := strings.Contains(before, "\n")
			problem := ""
			switch {
			case inParentheses && isNextLine && (between == "" || isOperation || hasColon || hasCall):
				problem = missingName
			case inParentheses && between == "", isEmpty, hasColon:
				problem = malformedDeclaration
			}
			if problem != "" {
				problems = append(problems, fmt.Sprintf("SYNTAX_ERROR@%d-%d %s", start, end, problem))
			} else {
				declared := strings.ToUpper(strings.ReplaceAll(name, "...\n  ", ""))
				if isKnown {
					declared += " = LITERAL(T)"
				}
				if inParentheses && isNextLine {
					declared += " or a call"
				}
				declarations = append(declarations, fmt.Sprintf("CONSTANT %s @%d-%d", declared, start, end))
			}
			if take(2) == 0 { // the next statement is always kept
				text += fmt.Sprintf(" next%d();", i)
				calls = append(calls, fmt.Sprintf("CALLS NEXT%d @%d-%d", i, end, end))
			}
		}
		for _, text := range []string{text, strings.ReplaceAll(text, "\n", "\r\n"), strings.ReplaceAll(strings.TrimPrefix(text, "**FREE"), "\n", "\n       ")} {
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			if got, want := describeDeclarations(unit.Declarations), strings.Join(declarations, "\n"); got != want {
				t.Fatalf("%q\ngot\n%s\nwant\n%s", text, got, want)
			}
			if !strings.HasPrefix(text, "**FREE") {
				continue // calls are not analyzed in column-limited sources
			}
			if got, want := describeDiagnostics(unit.Diagnostics), strings.Join(problems, "\n"); got != want {
				t.Fatalf("%q\ngot\n%s\nwant\n%s", text, got, want)
			}
			if got, want := describeReferences(unit.References), strings.Join(calls, "\n"); got != want {
				t.Fatalf("%q\ngot\n%s\nwant\n%s", text, got, want)
			}
		}
	})
}
