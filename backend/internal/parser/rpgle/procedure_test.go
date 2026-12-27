package rpgle

import "testing"

func TestProcedures(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"local names",
		"dcl-s total packed(11:2);\n\ndcl-proc calculateTotal;\n\n  dcl-pi *n packed(11:2);\n    quantity int(10) const;\n    price packed(9:2) const;\n  end-pi;\n\n  dcl-s total packed(11:2);\n\n  total = quantity * price;\n\n  return total;\n\nend-proc;\ndcl-s after ind;",
		[]string{"VARIABLE TOTAL packed(11:2) @2-2", "PROCEDURE CALCULATETOTAL @4-17", "PARAMETER CALCULATETOTAL/QUANTITY int(10) @7-7", "PARAMETER CALCULATETOTAL/PRICE packed(9:2) @8-8",
			"VARIABLE CALCULATETOTAL/TOTAL packed(11:2) @11-11", "VARIABLE AFTER ind @18-18"}, nil,
		[]string{"CALCULATETOTAL: RPG@13-13 total = quantity * price ;", "CALCULATETOTAL: RPG@15-15 return total ;"},
	}, {
		"exported", "dcl-proc calcTax export;\n  dcl-pi *n packed(11:2);\n    amount packed(11:2) const;\n  end-pi;\nend-proc;\ndcl-proc roundAmount Export;\n  dcl-pi *n packed(11:2)\n    extproc('roundAmount');\n    amount packed(11:2) const;\n  end-pi;\nend-proc roundAmount;",
		[]string{"PROCEDURE CALCTAX -> PROCEDURE LITERAL(CALCTAX) @2-6", "PARAMETER CALCTAX/AMOUNT packed(11:2) @4-4", "PROCEDURE ROUNDAMOUNT -> PROCEDURE LITERAL(roundAmount) @7-12", "PARAMETER ROUNDAMOUNT/AMOUNT packed(11:2) @10-10"}, nil, []string{""},
	}, {
		"forms of the exported name",
		"dcl-proc sendMail export;\n  dcl-pi sendMail extproc(*dclcase) end-pi;\nend-proc;\ndcl-proc a export pgminfo(*yes);\n  dcl-pi *n extproc end-pi;\nend-proc;\ndcl-proc b;\n  dcl-pi *n extproc('b') end-pi;\nend-proc;\ndcl-proc c export;\n  dcl-pi *n extproc(*java:'A':'b') end-pi;\nend-proc;",
		[]string{"PROCEDURE SENDMAIL -> PROCEDURE LITERAL(sendMail) @2-4", "PROCEDURE A -> PROCEDURE LITERAL(A) @5-7", "PROCEDURE B @8-10", "PROCEDURE C @11-13"},
		[]string{"UNSUPPORTED_SYNTAX@12-12 " + unsupportedExternalName}, nil,
	}, {
		"damaged interfaces", "dcl-proc a export;\n  dcl-pi *n extproc('exportA')\n    b ind;\n  end-pi;\nend-proc;\ndcl-proc c export;\n  dcl-pi *n int(10)) extproc('exportC') end-pi;\nend-proc;\ndcl-proc d export;\n  dcl-pi *n extproc('exportD) end-pi;\n  end-pi;\nend-proc;",
		[]string{"PROCEDURE A -> PROCEDURE LITERAL(exportA) @2-6", "PARAMETER A/B ind @4-4", "PROCEDURE C -> PROCEDURE LITERAL(exportC) @7-9", "PROCEDURE D @10-13"},
		[]string{"SYNTAX_ERROR@3-3 " + missingSemicolon, "SYNTAX_ERROR@8-8 " + missingOpening, "SYNTAX_ERROR@11-11 A closing quote is missing."}, nil,
	}, {
		"main interface", "dcl-pi ORDER extpgm('X');\n  id int(10);\n  dcl-parm in char(1);\n  *n ind;\nend-pi;\ndcl-pi *n end-pi;\nx = 1;", []string{"PARAMETER ID int(10) @3-3", "PARAMETER IN char(1) @4-4"}, nil, []string{": RPG@8-8 x = 1 ;"},
	}, {
		"a main interface does not change the procedure before it", "dcl-proc a export;\nend-proc;\ndcl-pi *n extproc('x') end-pi;", []string{"PROCEDURE A -> PROCEDURE LITERAL(A) @2-3"}, nil, nil,
	}})
}
