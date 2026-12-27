package rpgle

import (
	"slices"
	"testing"
)

func TestVariables(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"types and other keywords",
		"dcl-s customerId int(10);\ndcl-s customerName varchar(100);\ndcl-s total packed(11:2) inz(0);\ndcl-s active ind inz(*on);\ndcl-s items char(30) dim(100);",
		[]string{"VARIABLE CUSTOMERID int(10) @2-2", "VARIABLE CUSTOMERNAME varchar(100) @3-3", "VARIABLE TOTAL packed(11:2) @4-4", "VARIABLE ACTIVE ind @5-5", "VARIABLE ITEMS char(30) @6-6"}, nil, []string{""},
	}, {
		"no type", "dcl-s copy like(customerId);\ndcl-s row likeds(rowType) dim(5);\ndcl-s a;\ndcl-s b inz('int(10)');",
		[]string{"VARIABLE COPY @2-2", "VARIABLE ROW @3-3", "VARIABLE A @4-4", "VARIABLE B @5-5"}, nil, nil,
	}, {
		"several lines", "DCL-S customer...\n  Name // it's\n\n  VarChar(\n  50 : 2)\n/copy a\n  inz('x+\n   y');", []string{"VARIABLE CUSTOMERNAME VarChar(50 : 2) @2-9"}, nil, nil,
	}, {
		"names", "dcl-s Größe char(1);\ndcl-s char char(1);\ndcl-s and ind;\ndcl-s #a_1 ind;",
		[]string{"VARIABLE GRÖßE char(1) @2-2", "VARIABLE CHAR char(1) @3-3", "VARIABLE AND ind @4-4", "VARIABLE #A_1 ind @5-5"}, nil, nil,
	}, {
		"duplicates are kept", "dcl-s a ind;\ndcl-s A char(1);", []string{"VARIABLE A ind @2-2", "VARIABLE A char(1) @3-3"}, nil, nil,
	}, {
		"several on one line", "dcl-s a ind; dcl-s b ind; x = 1;", []string{"VARIABLE A ind @2-2", "VARIABLE B ind @2-2"}, nil, []string{": RPG@2-2 x = 1 ;"},
	}, {
		"all branches", "/if defined(A)\ndcl-s a ind;\n/else\ndcl-s a char(1);\n/endif", []string{"VARIABLE A ind @3-3", "VARIABLE A char(1) @5-5"},
		[]string{"CONDITIONAL_COMPILATION@2-2 Conditional compilation directives are not evaluated. All branches are analyzed."}, nil,
	}})
}

func TestConstants(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"values",
		"dcl-c MAX_ITEMS 100;\ndcl-c TAX_RATE 0.2;\ndcl-c PROGRAM_NAME 'PAYMENT';\ndcl-c SERVICE_NAME 'sendInvoiceMail';",
		[]string{"CONSTANT MAX_ITEMS @2-2", "CONSTANT TAX_RATE @3-3", "CONSTANT PROGRAM_NAME = LITERAL(PAYMENT) @4-4", "CONSTANT SERVICE_NAME = LITERAL(sendInvoiceMail) @5-5"}, nil, []string{""},
	}, {
		"forms of a value",
		"dcl-c A const('it''s');\ndcl-c B const(-1);\ndcl-c C\n  'AB-\n  CD';\ndcl-c D *blanks;\ndcl-c E x'F1';\ndcl-c F 'A' + 'B';\ndcl-c G %size(row : *all);\ndcl-c H '';\ndcl-c I ('A');\ndcl-c J 'LIB/PGM';\ndcl-c K\n  const('A');\ndcl-c L 1 +\n  X;\ndcl-c M;\ndcl-c N\n %len(x);",
		[]string{"CONSTANT A = LITERAL(it's) @2-2", "CONSTANT B @3-3", "CONSTANT C = LITERAL(AB  CD) @4-6", "CONSTANT D @7-7", "CONSTANT E @8-8", "CONSTANT F @9-9", "CONSTANT G @10-10",
			"CONSTANT H = LITERAL() @11-11", "CONSTANT I @12-12", "CONSTANT J = LITERAL(LIB/PGM) @13-13", "CONSTANT K = LITERAL(A) @14-15", "CONSTANT L @16-17", "CONSTANT M @18-18", "CONSTANT N @19-20"}, nil, nil,
	}, {
		"missing semicolon",
		"dcl-c A 1\nrealCall();\ndcl-c B\nx = 1;\ndcl-c C\nrealCall();\ndcl-c D\nreturn;\ndcl-c E 'A'\n*inlr = *on;",
		nil, []string{"SYNTAX_ERROR@2-2 " + missingSemicolon, "SYNTAX_ERROR@4-4 " + missingSemicolon, "SYNTAX_ERROR@6-6 " + missingSemicolon, "SYNTAX_ERROR@8-8 " + missingSemicolon, "SYNTAX_ERROR@10-10 " + missingSemicolon},
		[]string{": RPG@3-3 realCall ( ) ;", ": RPG@5-5 x = 1 ;", ": RPG@7-7 realCall ( ) ;", ": RPG@9-9 return ;", ": RPG@11-11 * inlr = *on ;"},
	}, {
		"two values", "dcl-c D %size(a b);\ndcl-c A 1 realCall();\ndcl-c B 'A' 'B';\ndcl-c C 1 end-ds;", nil, []string{"SYNTAX_ERROR@2-2 " + malformedDeclaration, "SYNTAX_ERROR@3-3 " + malformedDeclaration, "SYNTAX_ERROR@4-4 " + malformedDeclaration, "SYNTAX_ERROR@5-5 " + malformedDeclaration}, []string{""},
	}})
}

func TestDataStructures(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"named", "dcl-ds customer qualified;\n  id int(10);\n  name varchar(100);\n  balance packed(11:2);\nend-ds;\nx = 1;",
		[]string{"DATA_STRUCTURE CUSTOMER @2-2", "SUBFIELD CUSTOMER/ID int(10) @3-3", "SUBFIELD CUSTOMER/NAME varchar(100) @4-4", "SUBFIELD CUSTOMER/BALANCE packed(11:2) @5-5"}, nil, []string{": RPG@7-7 x = 1 ;"},
	}, {
		"unnamed", "dcl-ds *N;\n  batchCode char(8);\n  *n char(1);\n  batchYear char(4) overlay(batchCode);\nend-ds;",
		[]string{"SUBFIELD BATCHCODE char(8) @3-3", "SUBFIELD BATCHYEAR char(4) @5-5"}, nil, nil,
	}, {
		"subfields with the names of other words", "dcl-ds a;\n  dcl-subf select char(1);\n  value int(10);\n  date date;\n  b;\n  c extfld('X');\nend-ds a;",
		[]string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/SELECT char(1) @3-3", "SUBFIELD A/VALUE int(10) @4-4", "SUBFIELD A/DATE date @5-5", "SUBFIELD A/B @6-6", "SUBFIELD A/C @7-7"}, nil, nil,
	}, {
		"without subfields", "dcl-ds a len(10) end-ds;\ndcl-ds b likeds(a);\ndcl-ds c LikeRec(r : *input) inz;\ndcl-ds d extname('F')\nend-ds;\ndcl-ds e extname('F') qualified template;\nend-ds;\ndcl-s f ind;",
		[]string{"DATA_STRUCTURE A @2-2", "DATA_STRUCTURE B @3-3", "DATA_STRUCTURE C @4-4", "DATA_STRUCTURE D @5-6", "DATA_STRUCTURE E @7-7", "VARIABLE F ind @9-9"}, nil, []string{""},
	}, {
		"nested", "dcl-ds a qualified;\n  dcl-ds b;\n    c int(10);\n    dcl-ds d qualified;\n      e ind;\n    end-ds;\n  end-ds;\n  dcl-ds *n;\n    f ind;\n  end-ds;\n  dcl-ds g likeds(t);\n  h ind;\nend-ds;\ndcl-s i ind;",
		[]string{"DATA_STRUCTURE A @2-2", "DATA_STRUCTURE A/B @3-3", "SUBFIELD A/B/C int(10) @4-4", "DATA_STRUCTURE A/B/D @5-5", "SUBFIELD A/B/D/E ind @6-6", "SUBFIELD A/F ind @10-10",
			"DATA_STRUCTURE A/G @12-12", "SUBFIELD A/H ind @13-13", "VARIABLE I ind @15-15"}, nil, nil,
	}, {
		"in a procedure", "dcl-proc p;\n  dcl-ds a;\n    b ind;\n  end-ds;\n  dcl-ds *n;\n    c ind;\n  end-ds;\n  dcl-s d ind;\nend-proc;",
		[]string{"PROCEDURE P @2-10", "DATA_STRUCTURE P/A @3-3", "SUBFIELD P/A/B ind @4-4", "SUBFIELD P/C ind @7-7", "VARIABLE P/D ind @9-9"}, nil, nil,
	}, {
		"directives inside", "dcl-ds a;\n/copy b\n  c ind;\nend-ds;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/C ind @4-4"}, nil, nil,
	}})
}

func TestQualifiedStructures(t *testing.T) {
	const text = freeLine + `dcl-ds plain;
  dcl-subf qualified ind;
end-ds;
dcl-ds full QUALIFIED;
  dcl-ds nested;
    dcl-ds deeper; end-ds;
  end-ds;
end-ds;
dcl-ds copy likeds(plain);
dcl-ds record likerec(format);
dcl-ds external extname('T') end-ds;
dcl-ds externalFull extname('T') qualified end-ds;
dcl-ds damaged qualified 5;
  a ind;
end-ds;
dcl-ds plainDamaged 5;
  b ind;
end-ds;
dcl-s s ind;`
	unit := Parse(sourceFile("a.rpgle"), text)
	checkUnit(t, text, unit)
	var got []string
	for _, d := range unit.Declarations {
		if d.Qualified {
			got = append(got, d.Name)
		}
	}
	if want := []string{"FULL", "NESTED", "DEEPER", "COPY", "RECORD", "EXTERNALFULL", "DAMAGED"}; !slices.Equal(got, want) || len(unit.Declarations) != 14 {
		t.Errorf("got %q of %d declarations, want %q", got, len(unit.Declarations), want)
	}
}
