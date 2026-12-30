package pipeline

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

// repeat returns the given number of lines. The format can use the number of
// the line several times, with %[1]d.
func repeat(count int, format string) string {
	var text strings.Builder
	for i := range count {
		fmt.Fprintf(&text, format+"\n", i)
	}
	return text.String()
}

// The projects of the review in which many files, procedures or statements
// share the same names. The numbers are worked out for any size. The resolver
// has the same projects and more of them in its workloads_test.go.
func TestControlProjects(t *testing.T) {
	const prototype, callable = "dcl-pr helper extpgm('REAL') end-pr;\n", "program:REAL"
	constants := func(n int) map[string]string { // ISSUE-125
		files := map[string]string{"SH.rpgleinc": repeat(n, "dcl-c\n  K%d (1);"), "APP.rpgle": repeat(n, "/copy C%d.rpgleinc")}
		for i := range n {
			files[fmt.Sprintf("C%d.rpgleinc", i)] = fmt.Sprintf("/copy SH.rpgleinc\ndcl-pr K%d extpgm('REAL') end-pr;\n", i)
		}
		return files
	}
	tree := func(n int, last, other string) map[string]string { // ISSUE-034
		files := map[string]string{"SH.rpgleinc": repeat(n, "/copy L%d.rpgleinc"), "REAL.rpgle": "", "OTHER.rpgle": other,
			"APP.rpgle": repeat(n, "dcl-proc P%d;\n/copy C%[1]d.rpgleinc\nhelper();\nend-proc;")}
		for i := range n {
			files[fmt.Sprintf("C%d.rpgleinc", i)], files[fmt.Sprintf("L%d.rpgleinc", i)] = "/copy SH.rpgleinc\n", ""
		}
		files[fmt.Sprintf("L%d.rpgleinc", n-1)] = last
		return files
	}
	statements := func(n int, separator string) map[string]string { // ISSUE-044
		text := strings.ReplaceAll(repeat(n, "exec sql select A into :v from T, U%d;"), "\n", separator)
		return map[string]string{"APP.sqlrpgle": text + "\n" + repeat(n, "exec sql select * from S%d.T;")}
	}
	for _, n := range []int{5, 60} {
		for _, tt := range []struct {
			name, target string
			files        map[string]string
			want         map[string]int
			isComplete   bool
		}{
			{"constants", "program:APP", constants(n), map[string]int{"files": n + 2, "programs": 1, "variables": n, "INCLUDES": 2 * n, "EXACT": 2 * n, "SYNTAX_ERROR": n}, false},
			{"tree", callable, tree(n, prototype, ""), map[string]int{"files": 2*n + 4, "programs": 3, "procedures": n, "INCLUDES": 3 * n, "CALLS": n, "EXACT": 4 * n, "impact": n + 1}, true},
			{"tree without a prototype", callable, tree(n, "", prototype), map[string]int{"files": 2*n + 4, "programs": 3, "procedures": n, "INCLUDES": 3 * n, "EXACT": 3 * n, "UNKNOWN_SYMBOL": n}, false},
			{"one line", "table:T", statements(n, " "), map[string]int{"files": 1, "programs": 1, "tables": 2*n + 1, "columns": 2*n + 1, "READS": 5*n + 2, "EXACT": 2 * n, "AMBIGUOUS": 3*n + 2, "allColumns": n, "AMBIGUOUS_REFERENCE": 2, "impact": 1}, true},
			// Here every statement has a line, and so dependencies, of its own.
			{"many lines", "table:T", statements(n, "\n"), map[string]int{"files": 1, "programs": 1, "tables": 2*n + 1, "columns": 2*n + 1, "READS": 2*n*n + 5*n, "EXACT": 2 * n, "AMBIGUOUS": 2*n*n + 3*n, "allColumns": n, "AMBIGUOUS_REFERENCE": 2 * n, "impact": 1}, true},
		} {
			files := map[string]string{}
			for path, text := range tt.files {
				files[path] = "**FREE\n" + text
			}
			result := analyzeFiles(t, files, Options{Target: &tt.target})
			got := map[string]int{"files": len(result.Files), "programs": len(result.Programs), "procedures": len(result.Procedures), "variables": len(result.Variables),
				"tables": len(result.Tables), "columns": len(result.Columns), "impact": len(result.Impact.Items)}
			for _, d := range result.Dependencies {
				got[string(d.Type)]++
				got[string(d.Resolution)]++
				if d.AllColumns {
					got["allColumns"]++
				}
			}
			for _, d := range result.Diagnostics {
				got[string(d.Code)]++
			}
			maps.DeleteFunc(got, func(_ string, count int) bool { return count == 0 })
			if !maps.Equal(got, tt.want) || result.Impact.Complete != tt.isComplete {
				t.Errorf("%s with %d parts: got %v, complete %t, want %v, %t", tt.name, n, got, result.Impact.Complete, tt.want, tt.isComplete)
			}
		}
	}
}
