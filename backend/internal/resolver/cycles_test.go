package resolver

import "testing"

func TestCircularIncludes(t *testing.T) {
	checkProjects(t, []projectCase{
		{"itself", []Source{parsed("a.rpgleinc", "b.rpgleinc", "a.rpgleinc"), parsed("b.rpgleinc")}, "a.rpgleinc:1 -> b.rpgleinc EXACT\na.rpgleinc:2 -> a.rpgleinc EXACT\na.rpgleinc:2 CIRCULAR_INCLUDE"},
		{"two files", []Source{parsed("a.rpgleinc", "b.rpgleinc"), parsed("b.rpgleinc", "a.rpgleinc")}, "a.rpgleinc:1 -> b.rpgleinc EXACT\nb.rpgleinc:1 -> a.rpgleinc EXACT\na.rpgleinc:1 CIRCULAR_INCLUDE"},
		{"three files", []Source{parsed("a.rpgle", "d.rpgleinc"), parsed("d.rpgleinc", "c.rpgleinc"), parsed("b.rpgleinc", "d.rpgleinc"), parsed("c.rpgleinc", "b.rpgleinc")},
			"a.rpgle:1 -> d.rpgleinc EXACT\nb.rpgleinc:1 -> d.rpgleinc EXACT\nc.rpgleinc:1 -> b.rpgleinc EXACT\nd.rpgleinc:1 -> c.rpgleinc EXACT\nb.rpgleinc:1 CIRCULAR_INCLUDE"},
		{"cycle behind a file", []Source{parsed("a.rpgle", "b.rpgleinc"), parsed("b.rpgleinc", "c.rpgleinc"), parsed("c.rpgleinc", "b.rpgleinc")}, "a.rpgle:1 -> b.rpgleinc EXACT\nb.rpgleinc:1 -> c.rpgleinc EXACT\nc.rpgleinc:1 -> b.rpgleinc EXACT\nb.rpgleinc:1 CIRCULAR_INCLUDE"},
		{"first directive into the group", []Source{parsed("a.rpgleinc", "x.rpgleinc", "c.rpgleinc", "b.rpgleinc", "a.rpgleinc"), parsed("b.rpgleinc", "a.rpgleinc"), parsed("c.rpgleinc"), parsed("x.rpgleinc")},
			"a.rpgleinc:1 -> x.rpgleinc EXACT\na.rpgleinc:2 -> c.rpgleinc EXACT\na.rpgleinc:3 -> b.rpgleinc EXACT\na.rpgleinc:4 -> a.rpgleinc EXACT\nb.rpgleinc:1 -> a.rpgleinc EXACT\na.rpgleinc:3 CIRCULAR_INCLUDE"},
		{"cycles with a common file", []Source{parsed("a.rpgleinc", "b.rpgleinc", "c.rpgleinc"), parsed("b.rpgleinc", "a.rpgleinc"), parsed("c.rpgleinc", "a.rpgleinc")},
			"a.rpgleinc:1 -> b.rpgleinc EXACT\na.rpgleinc:2 -> c.rpgleinc EXACT\nb.rpgleinc:1 -> a.rpgleinc EXACT\nc.rpgleinc:1 -> a.rpgleinc EXACT\na.rpgleinc:1 CIRCULAR_INCLUDE"},
		{"independent cycles", []Source{parsed("a.rpgleinc", "b.rpgleinc", "c.rpgleinc"), parsed("b.rpgleinc", "a.rpgleinc"), parsed("c.rpgleinc", "d.rpgleinc"), parsed("d.rpgleinc", "c.rpgleinc", "e.rpgleinc"), parsed("e.rpgleinc", "e.rpgleinc")},
			"a.rpgleinc:1 -> b.rpgleinc EXACT\na.rpgleinc:2 -> c.rpgleinc EXACT\nb.rpgleinc:1 -> a.rpgleinc EXACT\nc.rpgleinc:1 -> d.rpgleinc EXACT\nd.rpgleinc:1 -> c.rpgleinc EXACT\nd.rpgleinc:2 -> e.rpgleinc EXACT\ne.rpgleinc:1 -> e.rpgleinc EXACT\na.rpgleinc:1 CIRCULAR_INCLUDE\nc.rpgleinc:1 CIRCULAR_INCLUDE\ne.rpgleinc:1 CIRCULAR_INCLUDE"},
		{"diamond", []Source{parsed("a.rpgle", "b.rpgleinc", "c.rpgleinc"), parsed("b.rpgleinc", "d.rpgleinc"), parsed("c.rpgleinc", "d.rpgleinc"), parsed("d.rpgleinc")},
			"a.rpgle:1 -> b.rpgleinc EXACT\na.rpgle:2 -> c.rpgleinc EXACT\nb.rpgleinc:1 -> d.rpgleinc EXACT\nc.rpgleinc:1 -> d.rpgleinc EXACT"},
		{"programs that do not count", []Source{limited("a.rpgle", "b.rpgle"), limited("b.rpgle", "a.rpgle")}, "file:a.rpgle UNSUPPORTED_FORMAT\nfile:b.rpgle UNSUPPORTED_FORMAT"},
		{"the same with a file that counts", []Source{limited("a.rpgle", "b.rpgle"), limited("b.rpgle", "a.rpgle"), parsed("c.rpgle", "b.rpgle")}, "a.rpgle:1 -> b.rpgle EXACT\nb.rpgle:1 -> a.rpgle EXACT\nc.rpgle:1 -> b.rpgle EXACT\na.rpgle:1 CIRCULAR_INCLUDE"},
		{"candidates", []Source{parsed("a.rpgle", "b.*"), parsed("b.rpgle"), parsed("b.rpgleinc", "a.rpgle")}, "a.rpgle:1 -> b.rpgle AMBIGUOUS\na.rpgle:1 -> b.rpgleinc AMBIGUOUS\nb.rpgleinc:1 -> a.rpgle EXACT\na.rpgle:1 AMBIGUOUS_REFERENCE\na.rpgle:1 CIRCULAR_INCLUDE"},
		{"file that could not be parsed", []Source{parsed("a.rpgle", "b.rpgle"), failed("b.rpgle")}, "a.rpgle:1 -> b.rpgle EXACT\nfile:b.rpgle INVALID_ENCODING"},
	})
}
