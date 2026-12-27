package rpgle

import "testing"

func TestPrototypes(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"external names",
		"dcl-pr payment extpgm;\n  amount packed(11:2) const;\nend-pr;\n\ndcl-pr printInvoice extpgm('INVOICE');\n  orderId int(10) const;\nend-pr printInvoice;\n\n" +
			"dcl-pr sendMail extproc('sendMail');\nend-pr;\n\ndcl-pr runReport extpgm(reportProgram);\nend-pr;\n\ndcl-pr calculateTax packed(11:2);\nend-pr;\n\ndcl-pr bill extpgm('BILLING/INVOICE');\nend-pr;\nx = 1;",
		[]string{"PROTOTYPE PAYMENT -> PROGRAM LITERAL(PAYMENT) @2-2", "PROTOTYPE PRINTINVOICE -> PROGRAM LITERAL(INVOICE) @6-6", "PROTOTYPE SENDMAIL -> PROCEDURE LITERAL(sendMail) @10-10",
			"PROTOTYPE RUNREPORT -> PROGRAM SYMBOL(REPORTPROGRAM) @13-13", "PROTOTYPE CALCULATETAX -> PROCEDURE LITERAL(CALCULATETAX) @16-16", "PROTOTYPE BILL -> PROGRAM LITERAL(BILLING:INVOICE) @19-19"}, nil,
		[]string{": RPG@21-21 x = 1 ;"},
	}, {
		"forms of external programs",
		"dcl-pr a ExtPgm('*libl/PGM') end-pr;\ndcl-pr b extpgm('LIB  /PGM  ') end-pr;\ndcl-pr c extpgm('/QSYS.LIB/A.LIB/B.PGM') end-pr;\ndcl-pr d extpgm(names.report) end-pr;\ndcl-pr e extpgm(LONG...\nNAME) end-pr;\ndcl-pr f extpgm('mixed') end-pr;\ndcl-pr g extpgm('*LIBL/')\nend-pr;\ndcl-pr h extpgm('/PGM') end-pr;",
		[]string{"PROTOTYPE A -> PROGRAM LITERAL(PGM) @2-2", "PROTOTYPE B -> PROGRAM LITERAL(LIB:PGM) @3-3", "PROTOTYPE C -> PROGRAM LITERAL(/QSYS.LIB/A.LIB:B.PGM) @4-4", "PROTOTYPE D -> PROGRAM SYMBOL(NAMES.REPORT) @5-5",
			"PROTOTYPE E -> PROGRAM SYMBOL(LONGNAME) @6-7", "PROTOTYPE F -> PROGRAM LITERAL(mixed) @8-8", "PROTOTYPE H -> PROGRAM LITERAL(PGM) @11-11"},
		[]string{"UNSUPPORTED_SYNTAX@9-10 " + unsupportedExternalName}, nil,
	}, {
		"forms of external procedures",
		"dcl-pr a extproc end-pr;\ndcl-pr b extproc(*CL : 'cName') end-pr;\ndcl-pr c extproc(*cwiden:'x') end-pr;\ndcl-pr d int(10) ExtProc(*cnowiden:handler) end-pr;\ndcl-pr eMail extproc(*DclCase) end-pr;\ndcl-pr f extproc(handler) end-pr;\ndcl-pr g extproc('a/b ') end-pr;",
		[]string{"PROTOTYPE A -> PROCEDURE LITERAL(A) @2-2", "PROTOTYPE B -> PROCEDURE LITERAL(cName) @3-3", "PROTOTYPE C -> PROCEDURE LITERAL(x) @4-4", "PROTOTYPE D -> PROCEDURE SYMBOL(HANDLER) @5-5",
			"PROTOTYPE EMAIL -> PROCEDURE LITERAL(eMail) @6-6", "PROTOTYPE F -> PROCEDURE SYMBOL(HANDLER) @7-7", "PROTOTYPE G -> PROCEDURE LITERAL(a/b ) @8-8"}, nil, nil,
	}, {
		"external names that cannot be read",
		"dcl-pr a extproc(*java:'java.lang.String':'trim') end-pr;\ndcl-pr b extpgm('A' + 'B') end-pr;\ndcl-pr c extpgm() end-pr;\ndcl-pr d extproc('') end-pr;\ndcl-pr e extpgm(x'F1') end-pr;\ndcl-pr f extpgm(*dclcase) end-pr;\n" +
			"dcl-pr g extpgm(a(1)) end-pr;\ndcl-pr h extpgm(a b);\n  i ind;\nend-pr;\ndcl-pr j extproc('A':'B') end-pr;\ndcl-pr k extpgm(a.) end-pr;\ndcl-pr l extproc(*cl + 'x') end-pr;\ndcl-pr m extproc(*dclcase:'x') end-pr;\ndcl-pr n extproc('  ') end-pr;\ndcl-pr o extpgm('') end-pr;",
		nil, []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@3-3 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@4-4 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@5-5 " + unsupportedExternalName,
			"UNSUPPORTED_SYNTAX@6-6 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@7-7 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@8-8 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@9-9 " + unsupportedExternalName,
			"UNSUPPORTED_SYNTAX@12-12 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@13-13 " + unsupportedExternalName,
			"UNSUPPORTED_SYNTAX@14-14 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@15-15 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@16-16 " + unsupportedExternalName, "UNSUPPORTED_SYNTAX@17-17 " + unsupportedExternalName}, nil,
	}, {
		"overloaded prototypes have no end", "dcl-pr format char(10) overload(formatDate : formatTime);\ndcl-s a ind;", []string{"VARIABLE A ind @3-3"},
		[]string{"UNSUPPORTED_SYNTAX@2-2 Overloaded prototypes are not supported."}, nil,
	}, {
		"parameters are not variables", "dcl-pr a;\n  *n int(10);\n  dcl-parm read char(1);\n  b likeds(c) options(*nopass);\nend-pr;\ndcl-proc p;\n  dcl-pr d;\n    e ind;\n  end-pr;\n  e = 1;\nend-proc;",
		[]string{"PROTOTYPE A -> PROCEDURE LITERAL(A) @2-2", "PROCEDURE P @7-12", "PROTOTYPE P/D -> PROCEDURE LITERAL(D) @8-8"}, nil, []string{"P: RPG@11-11 e = 1 ;"},
	}, {
		"words in parentheses are not keywords", "dcl-pr a int(10) options(extpgm) rtnparm end-pr;", []string{"PROTOTYPE A -> PROCEDURE LITERAL(A) @2-2"}, nil, nil,
	}})
}
