package rpgle

import "testing"

func TestMissingSemicolons(t *testing.T) {
	const missing = "SYNTAX_ERROR@2-2 " + missingSemicolon
	checkParseFree(t, []parseCase{{
		"call", "dcl-s amount packed(11:2)\nrealCall();\ndcl-s b ind;", []string{"VARIABLE B ind @4-4"}, []string{missing}, []string{": RPG@3-3 realCall ( ) ;"},
	}, {
		"call directly after the name", "dcl-s amount\nrealCall();", nil, []string{missing}, []string{": RPG@3-3 realCall ( ) ;"},
	}, {
		"assignments to names that are keywords", "dcl-s a ind\nvalue = 1;\ndcl-s b ind\ndim += 1;\ndcl-s c ind\nconst.x = 1;", nil,
		[]string{missing, "SYNTAX_ERROR@4-4 " + missingSemicolon, "SYNTAX_ERROR@6-6 " + missingSemicolon}, []string{": RPG@3-3 value = 1 ;", ": RPG@5-5 dim += 1 ;", ": RPG@7-7 const . x = 1 ;"},
	}, {
		"other statements", "dcl-s a ind\n*inlr = *on;\ndcl-s b ind\n%len(x) = 1;\ndcl-s c ind\nreturn;\ndcl-s d ind\nif d;", nil,
		[]string{missing, "SYNTAX_ERROR@4-4 " + missingSemicolon, "SYNTAX_ERROR@6-6 " + missingSemicolon, "SYNTAX_ERROR@8-8 " + missingSemicolon},
		[]string{": RPG@3-3 * inlr = *on ;", ": RPG@5-5 %len ( x ) = 1 ;", ": RPG@7-7 return ;", ": RPG@9-9 if d ;"},
	}, {
		"procedure", "dcl-proc first export\nrealCall();\ndcl-s a ind;\nend-proc;", []string{"PROCEDURE FIRST -> PROCEDURE LITERAL(FIRST) @2-5", "VARIABLE FIRST/A ind @4-4"}, []string{missing}, []string{"FIRST: RPG@3-3 realCall ( ) ;"},
	}, {
		"start of a structure", "dcl-ds a qualified\n  b int(10);\nend-ds;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/B int(10) @3-3"}, []string{missing}, nil,
	}, {
		"start of an interface", "dcl-pi *n\n  value int(10);\nend-pi;", []string{"PARAMETER VALUE int(10) @3-3"}, []string{missing}, nil,
	}, {
		"start of a prototype", "dcl-pr a extpgm\n  b int(10);\nend-pr;\nx = 1;", nil, []string{missing}, []string{": RPG@5-5 x = 1 ;"},
	}, {
		"subfields", "dcl-ds a;\n  b int(10)\n  c int(10)\n  date date\n  d ind;\nend-ds;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/D ind @6-6"},
		[]string{"SYNTAX_ERROR@3-3 " + missingSemicolon, "SYNTAX_ERROR@4-4 " + missingSemicolon, "SYNTAX_ERROR@5-5 " + missingSemicolon}, nil,
	}, {
		"last subfield", "dcl-ds a;\n  b int(10)\nx = 1;", []string{"DATA_STRUCTURE A @2-2"}, []string{"SYNTAX_ERROR@2-2 " + noEndDS, "SYNTAX_ERROR@3-3 " + missingSemicolon}, []string{": RPG@4-4 x = 1 ;"},
	}, {
		"multiplication", "dcl-s a ind inz(b\n*c = d);\ndcl-s e ind *c = 1;\ndcl-c F 2\n*G;", []string{"VARIABLE A ind @2-3", "CONSTANT F @5-6"}, []string{"SYNTAX_ERROR@4-4 " + malformedDeclaration}, nil,
	}, {
		"directive in between", "dcl-s a ind\n/copy b\nrealCall();", nil, []string{missing}, []string{": RPG@4-4 realCall ( ) ;"},
	}, {
		"parts on new lines", "dcl-s\n  a\n  packed(\n  realCall\n  : 2)\n  inz(\n  0)\n  static\n  ;", []string{"VARIABLE A packed(realCall: 2) @2-10"}, nil, []string{""},
	}})
}

func TestDamagedDeclarations(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"code on the same line", "dcl-s a int(10) realCall();\ndcl-s b ind 5;\ndcl-s c (5);\ndcl-s d ind = 1;\ndcl-s e inz(1)(2);\ndcl-s f ind;", []string{"VARIABLE F ind @7-7"},
		[]string{"SYNTAX_ERROR@2-2 " + malformedDeclaration, "SYNTAX_ERROR@3-3 " + malformedDeclaration, "SYNTAX_ERROR@4-4 " + malformedDeclaration, "SYNTAX_ERROR@5-5 " + malformedDeclaration, "SYNTAX_ERROR@6-6 " + malformedDeclaration}, []string{""},
	}, {
		"no name", "dcl-s;\ndcl-s *n int(10);\ndcl-c 5;\ndcl-c *n 5;\ndcl-pr *n end-pr;\ndcl-s a ind;", []string{"VARIABLE A ind @7-7"},
		[]string{"SYNTAX_ERROR@2-2 " + missingName, "SYNTAX_ERROR@3-3 " + missingName, "SYNTAX_ERROR@4-4 " + missingName, "SYNTAX_ERROR@5-5 " + missingName, "SYNTAX_ERROR@6-6 " + missingName}, []string{""},
	}, {
		"blocks without a name", "dcl-proc;\n  dcl-s a ind;\n  dcl-ds b;\n    c ind;\n  end-ds;\n  realCall();\nend-proc;\ndcl-ds;\n  d ind;\nend-ds;\ndcl-pi;\n  e ind;\nend-pi;\ndcl-pr;\n  f ind;\nend-pr;\ndcl-proc *n;\nend-proc;\ndcl-subf;\ndcl-s g ind;",
		[]string{"PARAMETER E ind @13-13", "VARIABLE G ind @21-21"},
		[]string{"SYNTAX_ERROR@2-2 " + missingName, "SYNTAX_ERROR@9-9 " + missingName, "SYNTAX_ERROR@12-12 " + missingName, "SYNTAX_ERROR@15-15 " + missingName, "SYNTAX_ERROR@18-18 " + missingName, "SYNTAX_ERROR@20-20 " + memberOutside}, []string{""},
	}, {
		"reported by the splitter", "dcl-s a int(10;\ndcl-c b 'x;\ndcl-s c ?? ind;\ndcl-s\ndcl-s d ind", nil,
		[]string{"SYNTAX_ERROR@2-2 " + missingParenthesis, "SYNTAX_ERROR@3-3 A closing quote is missing.", "SYNTAX_ERROR@4-4 The statement contains characters that are not allowed here.", "SYNTAX_ERROR@5-5 " + missingSemicolon, "SYNTAX_ERROR@6-6 " + missingSemicolon}, []string{""},
	}, {
		"damaged starts keep the scope", "dcl-proc a export);\n  dcl-pi *n int(10;\n    b ind;\n  end-pi;\n  dcl-ds c len(5;\n    d ind;\n  end-ds;\n  dcl-pr e extpgm('A;\n    f ind;\n  end-pr;\nend-proc;\nx = 1;",
		[]string{"PROCEDURE A -> PROCEDURE LITERAL(A) @2-12", "PARAMETER A/B ind @4-4", "DATA_STRUCTURE A/C @6-6", "SUBFIELD A/C/D ind @7-7"},
		[]string{"SYNTAX_ERROR@2-2 " + missingOpening, "SYNTAX_ERROR@3-3 " + missingParenthesis, "SYNTAX_ERROR@6-6 " + missingParenthesis, "SYNTAX_ERROR@9-9 A closing quote is missing."}, []string{": RPG@13-13 x = 1 ;"},
	}, {
		"one diagnostic for a damaged start without an end", "dcl-ds a len(5;\nx = 1;\ndcl-proc b);\n  y = 1;\n  dcl-pi *n);\n  dcl-pr c);\n  y = 2;", []string{"DATA_STRUCTURE A @2-2", "PROCEDURE B @4-8"},
		[]string{"SYNTAX_ERROR@2-2 " + missingParenthesis, "SYNTAX_ERROR@4-4 " + missingOpening, "SYNTAX_ERROR@6-6 " + missingOpening, "SYNTAX_ERROR@7-7 " + missingOpening}, []string{": RPG@3-3 x = 1 ;", "B: RPG@5-5 y = 1 ;", "B: RPG@8-8 y = 2 ;"},
	}, {
		"damaged structures without subfields", "dcl-ds a likeds(b));\ndcl-ds c len(5) end-ds);\nx = 1;", nil, []string{"SYNTAX_ERROR@2-2 " + missingOpening, "SYNTAX_ERROR@3-3 " + missingOpening}, []string{": RPG@4-4 x = 1 ;"},
	}, {
		"damaged names are not used", "dcl-proc na?me;\n  dcl-s a ind;\nend-proc;\ndcl-ds b...;\n  c ind;\nend-ds;\ndcl-proc d ?;\nend-proc;", []string{"PROCEDURE D @8-9"},
		[]string{"SYNTAX_ERROR@2-2 The statement contains characters that are not allowed here.", "SYNTAX_ERROR@5-5 " + missingName, "SYNTAX_ERROR@8-8 The statement contains characters that are not allowed here."}, nil,
	}, {
		"damaged subfields do not end a structure", "dcl-ds a;\n  b pakced(5:2);\n  c int(10;\n  d ?? ind;\n  e 5;\n  f ind;\nend-ds;", []string{"DATA_STRUCTURE A @2-2", "SUBFIELD A/F ind @7-7"},
		[]string{"SYNTAX_ERROR@3-3 " + malformedDeclaration, "SYNTAX_ERROR@4-4 " + missingParenthesis, "SYNTAX_ERROR@5-5 The statement contains characters that are not allowed here.", "SYNTAX_ERROR@6-6 " + malformedDeclaration}, []string{""},
	}, {
		"wrong end on the same line", "dcl-pr a end-ds;\nend-pr;\ndcl-ds b end-ds b;\ndcl-s c ind;", []string{"VARIABLE C ind @5-5"},
		[]string{"SYNTAX_ERROR@2-2 " + malformedDeclaration, "SYNTAX_ERROR@4-4 " + malformedDeclaration}, []string{""},
	}})
}
