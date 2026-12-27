package rpgle

import "testing"

func TestDataTypes(t *testing.T) {
	// The type is written as in the source.
	for _, dataType := range []string{
		"int(10)", "uns(5)", "packed(11:2)", "Zoned(5 : 0)", "bindec(9:2)", "float(8)", "ind", "IND", "char(10)", "varchar(100:4)", "varchar (10)", "ucs2(5)", "varucs2(5)",
		"graph(5)", "vargraph(5)", "date", "date(*iso)", "time(*hms:)", "timestamp(6)", "pointer", "pointer(*proc)", "object(*JAVA:'java.lang.String')", "SQLTYPE(CLOB:1000)", "char(MAX_LENGTH)", "packed((9):2)",
	} {
		checkParseFree(t, []parseCase{{
			dataType, "dcl-s a " + dataType + " inz;\ndcl-s b " + dataType + ";\ndcl-pi *n int(5);\n  c " + dataType + " const;\nend-pi;",
			[]string{"VARIABLE A " + dataType + " @2-2", "VARIABLE B " + dataType + " @3-3", "PARAMETER C " + dataType + " @5-5"}, nil, nil,
		}})
	}
	checkParseFree(t, []parseCase{{
		"line breaks are left out", "dcl-s a char( // b\n  LONG...\n   NAME\n\n  : 2\n  );", []string{"VARIABLE A char(LONGNAME: 2) @2-7"}, nil, nil,
	}, {
		"only the first keyword can be the type", "dcl-s a inz(0) int(10);\ndcl-s b date date;", nil,
		[]string{"SYNTAX_ERROR@2-2 " + malformedDeclaration, "SYNTAX_ERROR@3-3 " + malformedDeclaration}, nil,
	}})
}
