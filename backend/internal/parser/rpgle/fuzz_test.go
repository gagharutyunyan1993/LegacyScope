package rpgle

import (
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// FuzzStatementSplitter checks the statements of any text, and that a new
// valid statement after a complete one changes nothing before it.
func FuzzStatementSplitter(f *testing.F) {
	for _, text := range readSamples(f) {
		f.Add(text)
	}
	for _, code := range []string{
		"", ";", "x = (1;", "x = 1);", "x = ?? ( ;\ny = 10;", "x = 'a\ny;", "f('a\n: b);", "f('a :\nb);\ng();", "if a = 'b\nand c;", "dcl-pi *n\nend-pi;", "dcl-proc end-proc;", "dcl-ds\nend-ds;", "end-ds\nend-proc;", "dcl-s a(b end-proc;", "dcl-s a\ndcl-s b;", "x = f(\nend-proc;\ny = f(\nend-proc);", "dcl-proc a export(\nend-proc // b\n a;", "x =\ndcl-s // a\n\nb ind;", "x =\ndcl-s\n/copy a\nb;", "x =\ndcl-s\ndcl-c\na 1;",
		"exec sql select 'broken; realCall();", "x = 1 exec sql commit;", "x = a\n/if b\n+ c\n/endif\n;", "x\n**CTDATA\ny", "a...\n// b\n c;", "exec sql /* a\nexec sql b;",
	} {
		f.Add(freeLine + code)
		f.Add("       " + strings.ReplaceAll(code, "\n", "\n       "))
	}
	f.Add("     D a\n     D b\n\n     D c\n      /copy d")
	f.Fuzz(func(t *testing.T, text string) {
		source := lexer.Tokenize(text)
		statements, diagnostics := split("a.rpgle", source)
		checkInvariants(t, text, source, statements, diagnostics)

		if source.Format != lexer.FormatFree || len(statements) == 0 || strings.Contains(text, "**") && strings.LastIndex(text, "**") > 0 {
			return // the text can end with compile-time data
		}
		last := len(statements) - 1
		for last > 0 && statements[last].Kind == statementDirective {
			last--
		}
		if statements[last].Kind == statementInvalid {
			return // the new statement can belong to it
		}
		more, moreDiagnostics := split("a.rpgle", lexer.Tokenize(text+"\nrealCall();"))
		if len(more) != len(statements)+1 || more[len(more)-1].Kind != statementRPG || !strings.HasSuffix(describe(more[len(more)-1]), " realCall ( ) ;") {
			t.Fatalf("%q: got\n%s\nafter adding a call to\n%s", text, describeAll(more), describeAll(statements))
		}
		if describeAll(more[:len(statements)]) != describeAll(statements) || count(moreDiagnostics, model.DiagnosticSyntaxError) != count(diagnostics, model.DiagnosticSyntaxError) {
			t.Fatalf("%q: a new statement changes those before it:\n%s\n%s", text, describeAll(more), describeAll(statements))
		}
	})
}

func count(diagnostics []model.Diagnostic, code model.DiagnosticCode) int {
	n := 0
	for _, d := range diagnostics {
		if d.Code == code {
			n++
		}
	}
	return n
}
