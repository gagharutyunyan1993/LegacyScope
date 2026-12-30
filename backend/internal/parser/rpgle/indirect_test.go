package rpgle

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// indirectAt returns the expected warnings about indirect calls at the given
// places, such as "2-2".
func indirectAt(places ...string) (diagnostics []string) {
	for _, place := range places {
		diagnostics = append(diagnostics, "UNSUPPORTED_SYNTAX@"+place+" "+indirectCalls)
	}
	return diagnostics
}

// indirectWarnings returns the places of these warnings.
func indirectWarnings(unit model.ParsedUnit) (places []string) {
	for _, d := range unit.Diagnostics {
		if d.Code == model.DiagnosticUnsupportedSyntax && d.Message == indirectCalls {
			places = append(places, fmt.Sprintf("%d-%d", d.Location.StartLine, d.Location.EndLine))
		}
	}
	return places
}

// A procedure or program that is passed on is no call, but it needs a warning.
// The other calls of the statement are kept.
func TestIndirectCalls(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"%paddr in an assignment", "ptr = %paddr(compare);", nil, indirectAt("2-2")},
		{"%paddr as an argument", "sortRows(%paddr(compare));", []string{"CALLS SORTROWS @2-2"}, indirectAt("2-2")},
		{"%paddr after callp", "callp(e) register(%paddr(handler));", []string{"CALLS REGISTER @2-2"}, indirectAt("2-2")},
		{"%paddr in an expression", "result = wrap(%paddr(process));", []string{"CALLS WRAP @2-2"}, indirectAt("2-2")},
		{"%paddr with a literal", "ptr = %paddr('PROCESS');", nil, indirectAt("2-2")},
		{"%paddr in a condition", "if ptr = %PADDR (process) and isValid(a);\nendif;", []string{"CALLS ISVALID @2-2"}, indirectAt("2-2")},

		{"xml-sax", "xml-sax %handler(onEvent : count)\n        %xml(document);", nil, indirectAt("2-3")},
		{"xml-sax with a call", "xml-sax(e) %handler(onEvent : count)\n        %xml(readDocument());", []string{"CALLS READDOCUMENT @2-3"}, indirectAt("2-3")},
		{"xml-into", "xml-into %handler(loadRows : context)\n         %xml(document);", nil, indirectAt("2-3")},
		{"data-into with a handler", "data-into %handler(loadRows : context)\n          %data(document)\n          %parser('JSONPARSE');", nil, indirectAt("2-4")},

		{"parser", "data-into row\n  %data(document)\n  %parser('JSONPARSE');", nil, indirectAt("2-4")},
		{"parser in a variable", "data-into row\n  %data(getDocument())\n  %parser(parserName);", []string{"CALLS GETDOCUMENT @2-4"}, indirectAt("2-4")},
		{"parser with an address", "data-into row\n  %data(document)\n  %parser(%paddr(parseJson));", nil, indirectAt("2-4")},
		{"parser with options", "data-into row %data(document) %parser('LIB/JSONPARSE' : getOptions());", []string{"CALLS GETOPTIONS @2-2"}, indirectAt("2-2")},

		{"generator", "data-gen row %data(document) %gen('JSONGEN');", nil, indirectAt("2-2")},
		{"generator in a library", "data-gen row %data(document) %gen('LIB/JSONGEN');", nil, indirectAt("2-2")},
		{"generator in a service program", "data-gen row %data(document) %gen('LIB/GENS(makeJson)');", nil, indirectAt("2-2")},
		{"generator in a variable", "data-gen row %data(document) %gen(generator);", nil, indirectAt("2-2")},
		{"generator with an address", "data-gen row %data(document) %gen(%paddr(makeJson));", nil, indirectAt("2-2")},
		{"generator with options", "data-gen row %data(document) %gen('JSONGEN' : 'sep=,');", nil, indirectAt("2-2")},
		{"generator on several lines", "data-gen row\n  // comment\n  %data('orders.json' : 'doc=file')\n  %gen('JSONGEN');", nil, indirectAt("2-5")},
		{"generator with a call", "data-gen getRow(1) %data(document) %gen('JSONGEN' : makeOptions());", []string{"CALLS GETROW @2-2", "CALLS MAKEOPTIONS @2-2"}, indirectAt("2-2")},
		{"mixed case", "Data-Gen row %Data(document) %GeN('JSONGEN');", nil, indirectAt("2-2")},
	})
}

// A statement gets one warning, however many targets it has.
func TestOneWarningForEachStatement(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"two addresses", "f(%paddr(a) : %paddr(b));", []string{"CALLS F @2-2"}, indirectAt("2-2")},
		{"nested", "f(%paddr(a) : g(%paddr(b)));", []string{"CALLS F @2-2", "CALLS G @2-2"}, indirectAt("2-2")},
		{"handler and parser", "data-into %handler(loadRows : context) %data(document) %parser(%paddr(parse));", nil, indirectAt("2-2")},
		{"two statements", "f(%paddr(a));\nf(%paddr(a));", []string{"CALLS F @2-2", "CALLS F @3-3"}, indirectAt("2-2", "3-3")},
		{"two statements in one line", "f(%paddr(a)); g(%paddr(b));", []string{"CALLS F @2-2", "CALLS G @2-2"}, indirectAt("2-2", "2-2")},
		{"declaration with two", "dcl-s table pointer(*proc) dim(2) inz(%paddr(a)) based(%paddr(b));", nil, indirectAt("2-2")},
	})
}

func TestIndirectCallsInDeclarations(t *testing.T) {
	for _, tt := range []struct {
		name, source, want string
		diagnostics        []string
	}{
		{"variable", "dcl-s ptr pointer(*proc) inz(%paddr(foo));", "VARIABLE PTR pointer(*proc) @2-2", indirectAt("2-2")},
		{"several lines", "dcl-s ptr pointer(*proc)\n  inz(%PADDR('FOO'));", "VARIABLE PTR pointer(*proc) @2-3", indirectAt("2-3")},
		{"constant", "dcl-c ADDRESS const(%paddr('FOO'));\ndcl-c OTHER %paddr('FOO');", "CONSTANT ADDRESS @2-2\nCONSTANT OTHER @3-3", indirectAt("2-2", "3-3")},
		{"subfields", "dcl-ds handlers qualified;\n  first pointer(*proc) inz(%paddr(foo));\n  second pointer(*proc);\n  dcl-subf open pointer(*proc) inz(%paddr(bar));\n  *n pointer(*proc) inz(%paddr(foo));\nend-ds;",
			"DATA_STRUCTURE HANDLERS @2-2\nSUBFIELD HANDLERS/FIRST pointer(*proc) @3-3\nSUBFIELD HANDLERS/SECOND pointer(*proc) @4-4\nSUBFIELD HANDLERS/OPEN pointer(*proc) @5-5", indirectAt("3-3", "5-5", "6-6")},
		{"in a procedure", "dcl-proc p;\n  dcl-s ptr pointer(*proc) inz(%paddr(foo));\nend-proc;", "PROCEDURE P @2-4\nVARIABLE P/PTR pointer(*proc) @3-3", indirectAt("3-3")},
		{"without a target", "dcl-s ptr pointer(*proc);\ndcl-s data pointer inz(%addr(value));", "VARIABLE PTR pointer(*proc) @2-2\nVARIABLE DATA pointer @3-3", nil},
		{"missing semicolon", "dcl-s ptr pointer(*proc) inz(%paddr(foo))\ndcl-s other pointer(*proc) inz(%paddr(foo));", "VARIABLE OTHER pointer(*proc) @3-3", append([]string{"SYNTAX_ERROR@2-2 " + missingSemicolon}, indirectAt("3-3")...)},
		{"damaged", "dcl-s ptr pointer(*proc) inz(%paddr(foo)) unknown;", "", []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration}},
		{"damaged subfield", "dcl-ds a;\n  b pointer(*proc) inz(%paddr(foo)) unknown;\nend-ds;", "DATA_STRUCTURE A @2-2", []string{"SYNTAX_ERROR@3-3 " + malformedDeclaration}},
	} {
		text := freeLine + tt.source
		unit := Parse(sourceFile("a.rpgle"), text)
		checkUnit(t, text, unit)
		if got := describeDeclarations(unit.Declarations); got != tt.want || len(unit.References) != 0 {
			t.Errorf("%s: got\n%s\n%s\nwant\n%s", tt.name, got, describeReferences(unit.References), tt.want)
		}
		if got, want := describeDiagnostics(unit.Diagnostics), strings.Join(tt.diagnostics, "\n"); got != want {
			t.Errorf("%s: got\n%s\nwant\n%s", tt.name, got, want)
		}
	}

	// A structure that is nested too deep has one diagnostic for everything inside.
	text := freeLine + "dcl-ds a0 qualified;\n" + strings.Repeat("dcl-ds a;\n", model.MaxNesting) + "ptr pointer(*proc) inz(%paddr(foo));\n" + strings.Repeat("end-ds;\n", model.MaxNesting) + "ptr pointer(*proc) inz(%paddr(foo));\nend-ds;"
	line := 2*model.MaxNesting + 4
	want := fmt.Sprintf("UNSUPPORTED_SYNTAX@%d-%[1]d %s\n%s", model.MaxNesting+2, model.NestedTooDeep, indirectAt(fmt.Sprintf("%d-%[1]d", line))[0])
	if got := describeDiagnostics(Parse(sourceFile("a.rpgle"), text).Diagnostics); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// A display or printer file with a handler calls it for every operation. The
// warning of a DISK file already covers this.
func TestHandlersOfFiles(t *testing.T) {
	disk := []string{nativeIO}
	checkReferencesFree(t, []referenceCase{
		{"display", "dcl-f DSP workstn;", nil, nil},
		{"printer", "dcl-f PRT printer;", nil, nil},
		{"display with a handler", "dcl-f DSP workstn handler('WEB');", nil, indirectAt("2-2")},
		{"printer with a handler", "dcl-f PRT printer handler('PDF');", nil, indirectAt("2-2")},
		{"handler in a variable", "dcl-f DSP workstn handler(handlerName);", nil, indirectAt("2-2")},
		{"handler with an address", "dcl-f DSP workstn handler(%paddr(web) : area);", nil, indirectAt("2-2")},
		{"handler before the device", "dcl-f DSP\n  HANDLER('LIB/WEB(show)' : area)\n  workstn(*ext) usropn;", nil, indirectAt("2-4")},
		{"file named handler", "dcl-f handler workstn infds(handler);", nil, nil},
		{"disk", "dcl-f ORDERS disk;", []string{"REFERENCES ORDERS @2-2"}, disk},
		{"disk with a handler", "dcl-f ORDERS handler('ORDERIO');", []string{"REFERENCES ORDERS @2-2"}, disk},
		{"disk with an address", "dcl-f ORDERS disk handler(%paddr(io));", []string{"REFERENCES ORDERS @2-2"}, disk},
		{"disk with another file", "dcl-f ORDERS extfile('LIB/ORDERS') handler('IO');", []string{"REFERENCES ORDERS @2-2", "REFERENCES LIB/ORDERS @2-2"}, disk},
		{"other device", "dcl-f A seq handler('IO');", nil, []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedFile}},
		{"template", "dcl-f A workstn template handler('IO');", nil, []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedFile}},
		{"damaged", "dcl-f DSP workstn handler('WEB') unknown;", nil, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration}},
	})
}

func TestNoIndirectCalls(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"comments", "// %paddr(fake)\nx = 1; // f(%handler(fake))", nil, nil},
		{"literals", "message = '%paddr(fake)';\nmessage = '%handler(fake)';\nmessage = '%parser(fake)';\nmessage = '%gen(fake)';", nil, nil},
		{"names of variables", "dcl-s handler char(10);\ndcl-s parser char(10);\ndcl-s generator char(10);\ndcl-s paddr char(10);\nhandler = parser + gen;", nil, nil},
		{"names of procedures", "handler();\nparser();\ngen();\npaddr(a);", []string{"CALLS HANDLER @2-2", "CALLS PARSER @3-3", "CALLS GEN @4-4", "CALLS PADDR @5-5"}, nil},
		{"other built-in functions", "ptr = %addr(value);\nx = %genx(a) + %parsers(a) + %handlers(a) + %paddrs(a) + %proc();\nxml-into row %xml(document);\nxml-sax(e) %xml(document);", nil, nil},
		{"SQL", "exec sql insert into T (A) values ('%paddr(fake)');\nexec sql\n  -- %gen(fake)\n  delete /* %handler(fake) */ from T;", []string{"WRITES T @2-2", "WRITES T.A @2-2", "DELETES T @3-5"}, nil},
	})
}

func TestIndirectCallsInOtherPlaces(t *testing.T) {
	conditional := "CONDITIONAL_COMPILATION@3-3 Conditional compilation directives are not evaluated. All branches are analyzed."
	checkReferencesFree(t, []referenceCase{
		{"damaged statements", "f(%paddr(a);\nx = %paddr(a) ? b;\nx = %paddr('a);\ng();", []string{"CALLS G @5-5"},
			[]string{"SYNTAX_ERROR@2-2 " + missingParenthesis, "SYNTAX_ERROR@3-3 The statement contains characters that are not allowed here.", "SYNTAX_ERROR@4-4 A closing quote is missing."}},
		{"missing semicolon before", "x = 1\nf(%paddr(a));", []string{"CALLS F @3-3"}, append([]string{"SYNTAX_ERROR@2-2 " + missingSemicolon}, indirectAt("3-3")...)},
		{"missing semicolon after", "ptr = %paddr(a)\nf();", []string{"CALLS F @3-3"}, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon}},
		{"directive inside", "data-gen row\n/if defined(A)\n  %data(document)\n/endif\n  %gen('JSONGEN');", nil, []string{indirectAt("2-6")[0], conditional}},
		{"include inside", "f(\n/copy b\n%paddr(a));", []string{"CALLS F @2-4", "INCLUDES b @3-3"}, indirectAt("2-4")},
		{"in a procedure", "dcl-proc p;\n  f(%paddr(a));\nend-proc;", []string{"P: CALLS F @3-3"}, indirectAt("3-3")},
		{"in a procedure without a name", "dcl-proc;\n  f(%paddr(a));\nend-proc;", nil, append([]string{"SYNTAX_ERROR@2-2 " + missingName}, indirectAt("3-3")...)},
	})

	// Declarations are supported in column-limited sources, other code is not.
	text := "       dcl-s ptr pointer(*proc) inz(%paddr(foo));\n\n       f(%paddr(a));"
	want := indirectAt("1-1")[0] + "\nUNSUPPORTED_SYNTAX@3-3 " + unsupportedFreeForm
	if got := describeDiagnostics(Parse(sourceFile("a.rpgle"), text).Diagnostics); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
