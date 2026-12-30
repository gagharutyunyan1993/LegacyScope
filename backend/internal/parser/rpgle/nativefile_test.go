package rpgle

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
)

const nativeIO = "UNSUPPORTED_NATIVE_IO@2-2 " + nativeFile

func TestNativeFiles(t *testing.T) {
	disk := []string{nativeIO}
	unsupported := []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedFile}
	unreadable := []string{nativeIO, "UNSUPPORTED_SYNTAX@2-2 " + unsupportedExternalName}
	checkReferencesFree(t, []referenceCase{
		{"declared name", "dcl-f customers;", []string{"REFERENCES CUSTOMERS @2-2"}, disk},
		{"keywords", "dcl-f CUSTOMERS usage(*input) keyed;", []string{"REFERENCES CUSTOMERS @2-2"}, disk},
		{"device", "dcl-f CUSTOMERS disk(*ext) usage(*input: *output);", []string{"REFERENCES CUSTOMERS @2-2"}, disk},
		{"device and extdesc", "dcl-f CUST disk(*ext) extdesc('CUSTOMERS');", []string{"REFERENCES CUSTOMERS @2-2", "REFERENCES CUST @2-2"}, disk},
		{"extfile", "dcl-f CUSTOMERS extfile('SALES/CUSTHIST');", []string{"REFERENCES CUSTOMERS @2-2", "REFERENCES SALES/CUSTHIST @2-2"}, disk},
		{"extdesc", "dcl-f CUST extdesc('CUSTOMERS');", []string{"REFERENCES CUSTOMERS @2-2", "REFERENCES CUST @2-2"}, disk},
		{"both", "dcl-f CUST extfile('B') extdesc('LIB/A');", []string{"REFERENCES LIB/A @2-2", "REFERENCES B @2-2"}, disk},
		{"extfile(*extdesc)", "dcl-f CUST extdesc('CUSTOMERS') extfile(*EXTDESC);", []string{"REFERENCES CUSTOMERS @2-2"}, disk},
		{"program-described", "dcl-f DATA disk(80);", []string{"REFERENCES DATA @2-2"}, disk},
		{"library list", "dcl-f ORDERS extfile('*LIBL/ARCHIVE');", []string{"REFERENCES ORDERS @2-2", "REFERENCES ARCHIVE @2-2"}, disk},
		{"symbol", "dcl-f REGIONS extfile(regionFile);", []string{"REFERENCES REGIONS @2-2", "REFERENCES SYMBOL(REGIONFILE) @2-2"}, disk},
		{"subfield", "dcl-f REGIONS extfile(names.region);", []string{"REFERENCES REGIONS @2-2", "REFERENCES SYMBOL(NAMES.REGION) @2-2"}, disk},
		{"program-described symbol", "dcl-f IMPORT disk(120) extfile(importFile);", []string{"REFERENCES SYMBOL(IMPORTFILE) @2-2"}, disk},
		{"constant in extdesc", "dcl-f CUST extdesc(TABLE_NAME) extfile(*extdesc);", []string{"REFERENCES SYMBOL(TABLE_NAME) @2-2"}, disk},
		// A symbol and a table with the same name are different things.
		{"same text", "dcl-f A extdesc('A') extfile(a);", []string{"REFERENCES A @2-2", "REFERENCES SYMBOL(A) @2-2"}, disk},
		{"same table", "dcl-f A extdesc('L/A') extfile('L/A');", []string{"REFERENCES L/A @2-2"}, disk},
		{"other library", "dcl-f A extdesc('L/A') extfile('M/A');", []string{"REFERENCES L/A @2-2", "REFERENCES M/A @2-2"}, disk},
		{"case of literals", "dcl-f customers extfile('Customers');", []string{"REFERENCES CUSTOMERS @2-2", "REFERENCES Customers @2-2"}, disk},
		{"every declaration counts", "dcl-f A; dcl-f B extdesc('A') extfile(*extdesc);", []string{"REFERENCES A @2-2", "REFERENCES A @2-2"}, []string{nativeIO, nativeIO}},
		{"several lines", "dcl-f A\n  usage(*input)\n  // comment\n  extfile('B');", []string{"REFERENCES A @2-5", "REFERENCES B @2-5"}, []string{"UNSUPPORTED_NATIVE_IO@2-5 " + nativeFile}},
		{"in a procedure", "dcl-proc p;\n  dcl-f A;\nend-proc;", []string{"P: REFERENCES A @3-3"}, []string{"UNSUPPORTED_NATIVE_IO@3-3 " + nativeFile}},
		{"in a procedure without a name", "dcl-proc;\n  dcl-f A;\nend-proc;", nil, []string{"SYNTAX_ERROR@2-2 " + missingName, "UNSUPPORTED_NATIVE_IO@3-3 " + nativeFile}},
		{"order", "b(); dcl-f A; c();", []string{"CALLS B @2-2", "REFERENCES A @2-2", "CALLS C @2-2"}, disk},

		{"display", "dcl-f DSP workstn sfile(rows : line) indds(flags);", nil, nil},
		{"display with a name", "dcl-f DSP workstn extdesc('A') extfile('B');", nil, nil},
		{"printer", "dcl-f PRT printer(132) oflind(*in90);", nil, nil},
		{"special", "dcl-f A special(80) pgmname(B);", nil, unsupported},
		{"seq", "dcl-f A seq(80);", nil, unsupported},
		{"likefile", "dcl-f A likefile(B);", nil, unsupported},
		{"template", "dcl-f A template;", nil, unsupported},
		{"template of a display", "dcl-f A workstn template;", nil, unsupported},

		{"expression", "dcl-f A extfile('LIB/' + name);", []string{"REFERENCES A @2-2"}, unreadable},
		{"no parameter", "dcl-f A extfile;", []string{"REFERENCES A @2-2"}, unreadable},
		{"empty name", "dcl-f A extdesc('') extfile('LIB/');", nil, unreadable},
		{"member", "dcl-f A extfile('LIB/FILE(MBR)');", []string{"REFERENCES A @2-2"}, unreadable},
		{"path", "dcl-f A extfile('A/B/C');", []string{"REFERENCES A @2-2"}, unreadable},
		{"*extdesc without extdesc", "dcl-f A extfile(*extdesc);", []string{"REFERENCES A @2-2"}, unreadable},
		{"two parameters", "dcl-f A extdesc('B') extfile(*extdesc : 'C');", []string{"REFERENCES B @2-2"}, unreadable},
		{"unreadable extdesc", "dcl-f A extdesc('') extfile(*extdesc);", nil, unreadable},
	})
}

func TestDamagedNativeFiles(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"missing semicolon", "dcl-f CUSTOMERS usage(*input)\nrealCall();", []string{"CALLS REALCALL @3-3"}, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"only a name", "dcl-f CUSTOMERS\ndata = 1;\nrealCall();", []string{"CALLS REALCALL @4-4"}, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"another file", "dcl-f A\ndcl-f B;", []string{"REFERENCES B @3-3"}, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon, "UNSUPPORTED_NATIVE_IO@3-3 " + nativeFile}},
		{"indicator", "dcl-f A keyed\n*inlr = *on;", nil, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"no name", "dcl-f;\ndcl-f 'A';", nil, []string{"SYNTAX_ERROR@2-2 " + missingName, "SYNTAX_ERROR@3-3 " + missingName}},
		{"unknown keyword", "dcl-f A keyd;\ndcl-f B int(10);", nil, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration, "SYNTAX_ERROR@3-3 " + malformedDeclaration}},
		{"parenthesis", "dcl-f A usage(*input;\nrealCall();", []string{"CALLS REALCALL @3-3"}, []string{"SYNTAX_ERROR@2-2 " + missingParenthesis}},
	})
	if got := Parse(sourceFile("a.rpgle"), "       dcl-f A;"); len(got.References) != 0 || describeDiagnostics(got.Diagnostics) != "UNSUPPORTED_SYNTAX@1-1 "+unsupportedFreeForm {
		t.Errorf("got %+v", got)
	}
}

// Every file is declared, whether it has a table or not, and its references
// contain its number.
func TestDeclarationsOfNativeFiles(t *testing.T) {
	checkParseFree(t, []parseCase{
		{"devices", "dcl-f A;\ndcl-f b workstn;\ndcl-f C printer(132);\ndcl-f D disk template;\ndcl-f E seq(80);", []string{"FILE A @2-2", "FILE B @3-3", "FILE C @4-4", "FILE D @5-5", "FILE E @6-6"},
			[]string{nativeIO, "UNSUPPORTED_SYNTAX@5-5 " + unsupportedFile, "UNSUPPORTED_SYNTAX@6-6 " + unsupportedFile}, nil},
		{"layout", "dcl-f // a\n  long...\n    Name // b\n  disk;", []string{"FILE LONGNAME @2-5"}, []string{"UNSUPPORTED_NATIVE_IO@2-5 " + nativeFile}, nil},
		{"duplicates", "dcl-f A; dcl-f a;", []string{"FILE A @2-2", "FILE A @2-2"}, []string{nativeIO, nativeIO}, nil},
		{"unreadable name of the table", "dcl-f A extfile('A/B/C') disk(80);", []string{"FILE A @2-2"}, []string{nativeIO, "UNSUPPORTED_SYNTAX@2-2 " + unsupportedExternalName}, nil},
		{"damaged", "dcl-f 'A';\ndcl-f B wrong;\ndcl-f C disk(80;\ndcl-f D\ndcl-s x ind;", []string{"VARIABLE X ind @6-6"},
			[]string{"SYNTAX_ERROR@2-2 " + missingName, "SYNTAX_ERROR@3-3 " + malformedDeclaration, "SYNTAX_ERROR@4-4 " + missingParenthesis, "SYNTAX_ERROR@5-5 " + missingSemicolon}, nil},
		{"scopes", "dcl-proc p;\n  dcl-f A workstn;\nend-proc;\ndcl-proc;\n  dcl-f B workstn;\nend-proc;\ndcl-ds s;\n  x ind;\ndcl-f C workstn;", []string{"PROCEDURE P @2-4", "FILE P/A @3-3", "DATA_STRUCTURE S @8-8", "SUBFIELD S/X ind @9-9", "FILE C @10-10"},
			[]string{"SYNTAX_ERROR@5-5 " + missingName, "SYNTAX_ERROR@8-8 The data structure has no end-ds."}, nil},
	})
	unit := Parse(sourceFile("a"), freeLine+"dcl-s x ind;\ndcl-f A extfile('B'); dcl-f A extfile('C');\ndcl-ds r extname('D') end-ds;\ndcl-proc p;\n  dcl-f A;\nend-proc;\ndcl-ds *n extname('E') end-ds;")
	var got []string
	for _, r := range unit.References {
		got = append(got, fmt.Sprint(r.Name.Text, r.Declaration, r.Owner))
	}
	if want := "A2 0 B2 0 A3 0 C3 0 D4 0 A6 5 E0 0"; strings.Join(got, " ") != want {
		t.Errorf("got %s, want %s", strings.Join(got, " "), want)
	}
}

// Every keyword of the documentation is accepted.
func TestFileKeywords(t *testing.T) {
	text := freeLine + "dcl-f A disk alias block(*yes) charcount(*natural) commit(a) data(*cvt) datfmt(*iso) devid(a) extind(*inu1) extmbr('B') formlen(1) formofl(1) handler('C') ignore(a) include(a)" +
		" inddfs(a) infds(a) infsr(a) keyed keyloc(1) maxdev(*file) oflind(a) pass(*noind) pgmname(a) plist(a) prefix(a) prtctl(a) qualified rafdata(a) recno(a) rename(a : b) saveds(a) saveind(1) sfile(a : b)" +
		" sln(1) static timfmt(*iso) usage(*input) usropn;"
	// One of the names above is wrong on purpose.
	if got, want := describeDiagnostics(Parse(sourceFile("a"), text).Diagnostics), "SYNTAX_ERROR@2-2 "+malformedDeclaration; got != want {
		t.Errorf("got %s", got)
	}
	for _, token := range lexer.Tokenize(text).Tokens {
		if token.Lexeme == "inddfs" {
			text = text[:token.Start.Offset] + "indds" + text[token.End.Offset:]
		}
	}
	if got := describeDiagnostics(Parse(sourceFile("a"), text).Diagnostics); got != nativeIO {
		t.Errorf("got %s", got)
	}
}
