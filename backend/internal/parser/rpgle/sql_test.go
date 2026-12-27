package rpgle

import (
	"testing"

	"legacyscope/internal/model"
)

const (
	damagedSQL     = "The SQL statement is not complete or contains something that cannot belong to it."
	dynamicSQL     = "The text of the SQL statement is known only when the program runs."
	unsupportedSQL = "The SQL statement is not supported."
	subquery       = "Subqueries, common table expressions and set operations such as UNION are not supported."
)

func TestSQLReferences(t *testing.T) {
	checkReferencesFree(t, []referenceCase{
		{"between calls", "a(); exec sql select B into :c from D; e();", []string{"CALLS A @2-2", "READS D.B @2-2", "READS D @2-2", "CALLS E @2-2"}, nil},
		{"several lines", "x = 1;\nexec sql\n  -- from FAKE\n  delete from /* FAKE2 */ A\n\n  where B = 'from FAKE3;' // C = 1;\n;\nd();", []string{"DELETES A @3-8", "REFERENCES A.B @3-8", "CALLS D @9-9"}, nil},
		{"functions are not calls", "exec sql select max(A), myFunction(B) into :c from D;", []string{"READS D.A @2-2", "READS D.B @2-2", "READS D @2-2"}, nil},
		{"in a procedure", "dcl-proc p;\n  exec sql update A set B = 1;\nend-proc;\nexec sql delete from C;", []string{"P: UPDATES A @3-3", "P: UPDATES A.B @3-3", "DELETES C @5-5"}, nil},
		{"after an open structure in a procedure", "dcl-proc p;\n  dcl-ds a;\n    b ind;\n  exec sql delete from C;\nend-proc;", []string{"P: DELETES C @5-5"}, []string{"SYNTAX_ERROR@3-3 " + noEndDS}},
		{"in a procedure without a name", "dcl-proc na?me;\n  exec sql delete from A;\n  exec sql include B;\n  exec sql prepare s from :c;\n  d();\nend-proc;\nexec sql delete from E;\nexec sql include F;", []string{"?: INCLUDES B @4-4", "DELETES E @8-8", "INCLUDES F @9-9"},
			[]string{"SYNTAX_ERROR@2-2 The statement contains characters that are not allowed here.", "DYNAMIC_SQL@5-5 " + dynamicSQL}},
		{"include", "exec sql include sqlca;\nexec sql include myCopy;\n/copy myCopy", []string{"INCLUDES MYCOPY @3-3", "INCLUDES myCopy @4-4"}, nil},
		{"with file declarations", "dcl-f A disk;\ndcl-ds b extname('C') end-ds;\nexec sql select * from A;", []string{"REFERENCES A @2-2", "REFERENCES C @3-3", "READS A * @4-4"}, []string{nativeIO}},
	})
}

// A statement that cannot be analyzed gets one diagnostic and creates no
// references. The statements around it are not affected.
func TestSQLRecovery(t *testing.T) {
	for _, tt := range []struct{ sql, diagnostic string }{
		{"exec sql select A from;", "SYNTAX_ERROR@3-3 " + damagedSQL},
		{"exec sql select (A from B where C = 1;", "SYNTAX_ERROR@3-3 " + damagedSQL},
		{"exec sql update A set B = [1];", "SYNTAX_ERROR@3-3 " + damagedSQL},
		{"exec sql select 'A from B;", "SYNTAX_ERROR@3-3 A closing quote is missing."},
		{"exec sql select A /* from B;", "SYNTAX_ERROR@3-3 An SQL comment has no end."},
		{"exec sql delete from A", "SYNTAX_ERROR@3-3 " + missingSemicolon},
		{"exec sql commit x = fake(1);", "SYNTAX_ERROR@3-3 " + damagedSQL},
		{"exec sql execute immediate 'delete from A';", "DYNAMIC_SQL@3-3 " + dynamicSQL},
		{"exec sql call P(:a);", "UNSUPPORTED_SQL@3-3 " + unsupportedSQL},
		{"exec sql select A from B where C in (select D from E);", "UNSUPPORTED_SQL@3-3 " + subquery},
	} {
		checkReferencesFree(t, []referenceCase{{
			tt.sql, "exec sql delete from X;\n" + tt.sql + "\nexec sql update Y set Z = 1; w();",
			[]string{"DELETES X @2-2", "UPDATES Y @4-4", "UPDATES Y.Z @4-4", "CALLS W @4-4"}, []string{tt.diagnostic},
		}})
	}
}

func TestSQLInclude(t *testing.T) {
	unit := Parse(sourceFile("src/ORDER.sqlrpgle"), freeLine+"dcl-proc p;\nexec sql include custTypes;\nend-proc;")
	if len(unit.References) != 1 {
		t.Fatalf("got %+v", unit)
	}
	if r := unit.References[0]; r.TargetKind != model.TargetFile || len(r.PathPatterns) != 1 || r.PathPatterns[0] != "src/CUSTTYPES.*" || len(r.Scope) != 1 {
		t.Errorf("got %+v", r)
	}
}

// SQL is not supported in column-limited sources.
func TestSQLInColumnLimitedSource(t *testing.T) {
	unit := Parse(sourceFile("a.rpgle"), "       exec sql delete from A;")
	if got, want := describeDiagnostics(unit.Diagnostics), "UNSUPPORTED_SYNTAX@1-1 "+unsupportedFreeForm; got != want || len(unit.References) > 0 {
		t.Errorf("got %s and %d references", got, len(unit.References))
	}
}
