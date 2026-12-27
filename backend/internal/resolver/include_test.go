package resolver

import (
	"testing"
)

func TestPatterns(t *testing.T) {
	checkProjects(t, []projectCase{
		{"path", []Source{parsed("a.rpgle", "copybooks/customer.rpgleinc"), parsed("Copybooks/CUSTOMER.rpgleinc"), parsed("src/copybooks/customer.rpgleinc")}, "a.rpgle:1 -> Copybooks/CUSTOMER.rpgleinc EXACT"},
		{"path with another extension", []Source{parsed("a.rpgle", "customer.rpgle"), parsed("customer.rpgleinc")}, "a.rpgle:1 UNRESOLVED_INCLUDE"},
		{"path of another language", []Source{parsed("a.rpgle", "old/b.rpg"), skipped("old/b.rpg")}, "a.rpgle:1 -> old/b.rpg EXACT\nfile:old/b.rpg UNSUPPORTED_LANGUAGE"},
		{"directory that is part of the root", []Source{parsed("a.rpgle", "**/QRPGLESRC/PRICE.*"), parsed("qrpglesrc/price.rpgle")}, "a.rpgle:1 -> qrpglesrc/price.rpgle EXACT"},
		{"any directory", []Source{parsed("a.rpgle", "**/QRPGLESRC/PRICE.*"), parsed("x/y/QRPGLESRC/PRICE.sqlrpgle"), parsed("x/QRPGLESRC/y/PRICE.rpgle"), parsed("xQRPGLESRC/PRICE.rpgle"), parsed("PRICE.rpgle")}, "a.rpgle:1 -> x/y/QRPGLESRC/PRICE.sqlrpgle EXACT"},
		{"library", []Source{parsed("a.rpgle", "**/LIB/QRPGLEREF/CUSTPR.*|**/QRPGLEREF/CUSTPR.*"), parsed("lib/qrpgleref/custpr.rpgle"), parsed("other/qrpgleref/custpr.rpgle"), parsed("x/lib/qrpgleref/custpr.rpgle"), parsed("mylib/qrpgleref/custpr.rpgle")},
			"a.rpgle:1 -> lib/qrpgleref/custpr.rpgle AMBIGUOUS\na.rpgle:1 -> x/lib/qrpgleref/custpr.rpgle AMBIGUOUS\na.rpgle:1 AMBIGUOUS_REFERENCE"},
		{"other library", []Source{parsed("a.rpgle", "**/LIB/QRPGLEREF/CUSTPR.*|**/QRPGLEREF/CUSTPR.*"), parsed("other/qrpgleref/custpr.rpgle")}, "a.rpgle:1 -> other/qrpgleref/custpr.rpgle EXACT"},
		{"one directory", []Source{parsed("src/a.rpgle", "src/CUSTOMER.*"), parsed("src/customer.rpgle"), parsed("src/x/customer.rpgle"), parsed("x/src/customer.rpgle"), parsed("customer.rpgle")}, "src/a.rpgle:1 -> src/customer.rpgle EXACT"},
		{"root directory", []Source{parsed("a.rpgle", "CUSTOMER.*"), parsed("customer.rpgle"), parsed("src/customer.rpgle")}, "a.rpgle:1 -> customer.rpgle EXACT"},
		{"no pattern", []Source{parsed("a.rpgle", "")}, "a.rpgle:1 UNRESOLVED_INCLUDE"},
		{"patterns without a name", []Source{parsed("a.rpgle", "**/|**/.*|.*|/|**/**/a.*|src/"), parsed("src/b.rpgle")}, "a.rpgle:1 UNRESOLVED_INCLUDE"},
		{"path in any directory", []Source{parsed("a.rpgle", "**/x/b.rpgle"), parsed("x/b.rpgle"), parsed("x/b.c.rpgle"), parsed("xx/b.rpgle")}, "a.rpgle:1 -> x/b.rpgle EXACT"},

		{"compound name", []Source{parsed("a.rpgle", "**/QRPGLESRC/ORDER.*"), parsed("QRPGLESRC/ORDER.pgm.rpgle"), parsed("QRPGLESRC/ORDERS.rpgle"), parsed("QRPGLESRC/MY.ORDER.rpgle")}, "a.rpgle:1 -> QRPGLESRC/ORDER.pgm.rpgle EXACT"},
		{"dot in the name", []Source{parsed("a.rpgle", "ORDER.PGM.*"), parsed("order.pgm.rpgle"), parsed("order.pgm.v2.rpgle"), parsed("order.rpgle"), parsed("order.pgmx.rpgle")}, "a.rpgle:1 -> order.pgm.rpgle AMBIGUOUS\na.rpgle:1 -> order.pgm.v2.rpgle AMBIGUOUS\na.rpgle:1 AMBIGUOUS_REFERENCE"},
		{"name without an extension", []Source{parsed("a.rpgle", "order"), parsed("order.rpgle")}, "a.rpgle:1 UNRESOLVED_INCLUDE"},
		{"same language only", []Source{parsed("a.rpgle", "b.*", "c.*"), skipped("b.cbl"), parsed("b.rpgle"), skipped("c.sql")}, "a.rpgle:1 -> b.rpgle EXACT\na.rpgle:2 UNRESOLVED_INCLUDE\nfile:b.cbl UNSUPPORTED_LANGUAGE\nfile:c.sql UNSUPPORTED_LANGUAGE"},

		{"first pattern decides", []Source{parsed("a.rpgle", "x.rpgle|b.*|c.*"), parsed("c.rpgle"), parsed("b.rpgleinc"), parsed("b.rpgle"), parsed("B.sqlrpgle")},
			"a.rpgle:1 -> B.sqlrpgle AMBIGUOUS\na.rpgle:1 -> b.rpgle AMBIGUOUS\na.rpgle:1 -> b.rpgleinc AMBIGUOUS\na.rpgle:1 AMBIGUOUS_REFERENCE"},
		{"paths that differ in case", []Source{parsed("a.rpgle", "SRC/B.rpgle"), parsed("src/b.rpgle"), parsed("Src/B.RPGLE")}, "a.rpgle:1 -> Src/B.RPGLE AMBIGUOUS\na.rpgle:1 -> src/b.rpgle AMBIGUOUS\na.rpgle:1 AMBIGUOUS_REFERENCE"},
		{"same file from several lines", []Source{parsed("a.rpgle", "b.*", "c.*", "b.rpgle"), parsed("b.rpgle"), parsed("c.rpgle")}, "a.rpgle:1 -> b.rpgle EXACT\na.rpgle:2 -> c.rpgle EXACT\na.rpgle:3 -> b.rpgle EXACT"},
		{"failed file", []Source{parsed("a.rpgle", "b.*"), failed("b.rpgle")}, "a.rpgle:1 -> b.rpgle EXACT\nfile:b.rpgle INVALID_ENCODING"},

		{"special characters", []Source{parsed("a.rpgle", "мой каталог/ФАЙЛ 100%@[x]?.rpgle", "**/мой каталог/файл 100%@[X]?.*", "[a-z].*", "?.rpgle"), parsed("Мой Каталог/файл 100%@[x]?.rpgle"), parsed("b.rpgle")},
			"a.rpgle:1 -> Мой Каталог/файл 100%@[x]?.rpgle EXACT\na.rpgle:2 -> Мой Каталог/файл 100%@[x]?.rpgle EXACT\na.rpgle:3 UNRESOLVED_INCLUDE\na.rpgle:4 UNRESOLVED_INCLUDE"},
		{"letters with three forms", []Source{parsed("a.rpgle", "\u212Aß.*", "ΟΣ.*"), parsed("k\u1E9E.rpgle"), parsed("ος.rpgle")}, "a.rpgle:1 -> k\u1E9E.rpgle EXACT\na.rpgle:2 -> ος.rpgle EXACT"},
		{"stars are ordinary characters", []Source{parsed("a.rpgle", "*.*", "x/**/b.*", "*/b.rpgle"), parsed("x/y/b.rpgle"), parsed("x/b.rpgle")}, "a.rpgle:1 UNRESOLVED_INCLUDE\na.rpgle:2 UNRESOLVED_INCLUDE\na.rpgle:3 UNRESOLVED_INCLUDE"},
	})
}
