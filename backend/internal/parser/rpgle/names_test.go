package rpgle

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// A word of the language keeps its meaning if it is split with "...". Every
// source is compared with itself after one of its words was split. Each line
// has one statement at most, so it is known how the lines move.
func TestSplitWords(t *testing.T) {
	sources := []struct {
		source string
		words  string
	}{
		{"if checkA() and (checkB());", "if and"}, {"if active()\n  and (ok());\nlast();", "and"}, {"if active()\n  or (ok())\n  and x;\nlast();", "or and"}, {"if a and\n  b or\n  not (c());", "and or not"},
		{"if not (allowed());", "not"}, {"if x in (list());\nif x\n  in (list());", "in"}, {"for i = first() to (last()) by (step());", "for to by"}, {"for i = first()\n  downto (last())\n  by (step());\nlast();", "for downto by"},
		{"for i = 1 to *hival by *b;\nlast();", "for to by"}, {"if a and *in03 or not *in04 and *in(5);\nlast();", "and or not"}, {"clear *nokey *all REC;", "clear"}, {"return *on;\nlast();", "return"}, {"test(de) *iso a;", "test"},
		{"callp(e) sendMail();", "callp"}, {"callp sendMail()\nlast();", "callp"}, {"eval(h) x = a();", "eval"}, {"chain (key(1)) ORDERS;", "chain"}, {"read(e) ORDERS\nlast();", "read"}, {"dow (more());\nenddo\nlast();", "dow enddo"}, {"return (whole());", "return"},
		{"else\nlast();\nmonitor\nlast();", "else monitor"}, {"read ORDERS\nif (last());", "read if"}, {"read ORDERS\nendif;\nx = 1\nreturn;", "endif return"}, {"on-error 100\nreturn;", "return"},
		{"dcl-f ORDERS extfile('ARCHIVE/ORDHIST');", "extfile"}, {"dcl-f A disk(80) usage(*input) extdesc('B') extfile(*extdesc);", "disk usage extdesc extfile"}, {"dcl-f A workstn;\ndcl-f B printer keyed;\ndcl-f C;", "workstn printer keyed"},
		{"dcl-f A likefile(B);\ndcl-f A template;\ndcl-f A seq;\ndcl-f A special;", "likefile template seq special"}, {"dcl-f A usage(*input)\n  keyed\nlast();", "usage keyed"}, {"dcl-f A\ndata = 1;", "data"},
		{"dcl-ds a extname('CUSTOMERS') qualified;\ndcl-ds b;\nc int(10);\nend-ds;\nend-ds;", "extname qualified int"}, {"dcl-ds a likeds(b);\nlast();", "likeds"}, {"dcl-ds a likerec(b);\nlast();", "likerec"}, {"dcl-ds a;\n  b char(1);\nreturn;", "return char"},
		{"dcl-pr a extpgm('B') end-pr;\ndcl-pr c extproc('d') end-pr;\ndcl-pr e overload(f);", "extpgm extproc overload"}, {"dcl-proc a export;\nlast();\nend-proc;", "export"}, {"dcl-s a varchar(5) inz('x')\nlast();", "varchar inz"}, {"dcl-c a const('b')\nlast();", "const"},
		{"ctl-opt main(a)\n  option(*srcstmt)\nlast();", "main option"},
	}
	mixed := func(word string) string {
		return strings.ToUpper(word[:1]) + word[1:len(word)-1] + strings.ToUpper(word[len(word)-1:])
	}
	describeUnit := func(unit model.ParsedUnit) string {
		var lines []string
		for _, r := range unit.References {
			lines = append(lines, describeReference(r))
		}
		for _, d := range unit.Diagnostics {
			lines = append(lines, fmt.Sprintf("%s %s @%d-%d", d.Code, d.Message, d.Location.StartLine, d.Location.EndLine))
		}
		for _, d := range unit.Declarations {
			lines = append(lines, describeDeclaration(d))
		}
		return strings.ToUpper(strings.Join(lines, "\n"))
	}
	// move changes a unit in the way in which more lines inside the given line do.
	move := func(unit model.ParsedUnit, line, count int) model.ParsedUnit {
		moved := func(l *model.SourceLocation) {
			if l.StartLine > line {
				l.StartLine += count
			}
			if l.EndLine >= line {
				l.EndLine += count
			}
		}
		for i := range unit.References {
			moved(&unit.References[i].Location)
		}
		for i := range unit.Diagnostics {
			moved(unit.Diagnostics[i].Location)
		}
		for i := range unit.Declarations {
			moved(&unit.Declarations[i].Location)
		}
		return unit
	}
	checked := 0
	for _, tt := range sources {
		text := freeLine + tt.source
		for _, word := range strings.Fields(tt.words) {
			found := false
			for start := range text {
				end := start + len(word)
				if end > len(text) || text[start:end] != word || strings.ContainsAny(text[start-1:start]+text[end:end+1], "abcdefghijklmnopqrstuvwxyz-*") {
					continue
				}
				found = true
				for cut := 1; cut < len(word); cut++ {
					for _, between := range []string{"...\n", "...\n    ", "... // it's; and (fake())\n", "...\n\n  // not (fake())\n \n  "} {
						for _, spelling := range []string{word, strings.ToUpper(word), mixed(word)} {
							split := text[:start] + spelling[:cut] + between + spelling[cut:] + text[end:]
							got := Parse(sourceFile("a.rpgle"), split)
							checkUnit(t, split, got)
							checkOrder(t, split)
							want := move(Parse(sourceFile("a.rpgle"), text), strings.Count(text[:start], "\n")+1, strings.Count(between, "\n"))
							if got, want := describeUnit(got), describeUnit(want); got != want {
								t.Errorf("%q: got\n%s\nwant\n%s", split, got, want)
							}
							checked++
						}
					}
				}
			}
			if !found {
				t.Errorf("%q does not contain %q", tt.source, word)
			}
		}
	}
	if checked < 2000 {
		t.Errorf("only %d variants were checked", checked)
	}
}

func TestSplitWordsAreNotCalled(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"at the start of a line", "if active()\n    an...\n    d (ok());", []string{"CALLS ACTIVE @2-4", "CALLS OK @2-4"}, nil},
		{"after a call", "if checkA() an...\n    d (checkB());", []string{"CALLS CHECKA @2-3", "CALLS CHECKB @2-3"}, nil},
		{"after a damaged literal", "x = 'a\n  o...\n  r (b());\nc();", []string{"CALLS C @5-5"}, []string{"SYNTAX_ERROR@2-4 A closing quote is missing."}},
		{"names are still names", "an...\n  dy (b());\nx = no...\n  t1(c);", []string{"CALLS ANDY @2-3", "CALLS B @2-3", "CALLS NOT1 @4-5"}, nil},
		{"names of files and structures", "dcl-f ORD...\n  ERS extfile(fi...\n  le);\ndcl-ds a extname(na...\n  me) end-ds;", []string{"REFERENCES ORDERS @2-4", "REFERENCES SYMBOL(FILE) @2-4", "REFERENCES SYMBOL(NAME) @5-6"}, []string{"UNSUPPORTED_NATIVE_IO@2-4 " + nativeFile}},
	})
}

// The lexer result keeps the original spelling.
func TestSplitWordsKeepTheirTokens(t *testing.T) {
	p := parse("a.rpgle", freeLine+"if a() an...\n  d b();")
	if got := p.source.Tokens[5].Lexeme; got != "an...\n  d" {
		t.Errorf("got %q", got)
	}
	if got, want := describeCode(p.code), ": RPG@2-3 if a ( ) and b ( ) ;"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
