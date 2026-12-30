package rpgle

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// The names of the files tell in which branch they are expected.
func TestBranches(t *testing.T) {
	for _, tt := range []struct {
		name, code string
		branches   []int
	}{
		{"no directive", "dcl-f B0;", nil},
		{"directives without branches", "/define A\ndcl-f B0;\n/undefine A\n/copy B\n/eof\ndcl-f B0;", nil},
		{"one branch", "dcl-f B0;\n/if defined(A)\ndcl-f B1;\n/endif\ndcl-f B0;", []int{1}},
		{"three branches", "/if defined(A)\ndcl-f B1;\n/elseif defined(B)\ndcl-f B2;\n/else\ndcl-f B3;\n/endif\ndcl-f B0;", []int{1, 2, 3}},
		{"nested", "/if A\ndcl-f B1;\n/if B\ndcl-f B2;\n/else\ndcl-f B3;\n/if C\n/endif\n/endif\ndcl-f B1;\n/else\ndcl-f B5;\n/endif\n/if D\ndcl-f B6;\n/endif\ndcl-f B0;", []int{4, 2, 4, 4, 5, 6}},
		{"spelling", " /IF DEFINED(A) // b\n dcl-f B1;\n\t/Else\n dcl-f B2;\n/ENDIF   \n dcl-f B0;", []int{1, 2}},
		{"in a statement", "dcl-f\n/if A\nB0\n/else\n  disk\n/endif\n;\ndcl-f B0; dcl-f\n/if A\n  B0; dcl-f B3;\n/endif", []int{1, 2, 3}},
		{"in a procedure", "/if A\ndcl-proc p;\ndcl-f B1;\n/else\ndcl-f B2;\nend-proc;\n/endif\ndcl-f B0;", []int{1, 2}},

		// These do not fit together.
		{"no start", "dcl-f B1;\n/else\ndcl-f B2;\n/endif\ndcl-f B3;", []int{1, 2, 3}},
		{"only /elseif", "dcl-f B1;\n/elseif B\ndcl-f B2;", []int{1, 2}},
		{"only an end", "dcl-f B1;\ndcl-f B1;\n/define A\ndcl-f B1;\n/endif\ndcl-f B2;", []int{1, 2}},
		{"no end", "dcl-f B1;\n/if A\ndcl-f B2;\n/if B\ndcl-f B3;\n/endif\ndcl-f B4;", []int{1, 2, 3, 4}},
		{"two last branches", "/if A\ndcl-f B2;\n/else\ndcl-f B3;\n/else\ndcl-f B4;\n/endif\ndcl-f B5;", []int{1, 2, 3, 4, 5}},
		{"a branch after the last one", "/if A\n/else\ndcl-f B3;\n/elseif C\ndcl-f B4;\n/endif", []int{1, 2, 3, 4, 5}},
	} {
		for _, text := range []string{tt.code, strings.ReplaceAll(tt.code, "\n", "\r\n")} {
			text = freeLine + text
			unit := Parse(sourceFile("a.rpgle"), text)
			checkUnit(t, text, unit)
			if !slices.Equal(unit.Branches, tt.branches) {
				t.Errorf("%s: got the branches %v, want %v", tt.name, unit.Branches, tt.branches)
			}
			count := 0
			for _, d := range unit.Declarations {
				if d.Kind == model.DeclarationFile {
					count++
					if want := fmt.Sprint("B", d.Branch); d.Name != want {
						t.Errorf("%s: %s is in %s", tt.name, d.Name, want)
					}
				}
			}
			if count != strings.Count(text, "dcl-f") {
				t.Errorf("%s: got %d files", tt.name, count)
			}
		}
	}
}

// IsInBranch must know what is inside of what.
func TestIsInBranch(t *testing.T) {
	unit := Parse(sourceFile("a.rpgle"), freeLine+"/if A\n/if B\n/else\n/endif\n/else\n/if C\n/endif\n/endif\n/if D\n/endif")
	around := map[int][]int{0: {0}, 1: {0, 1}, 2: {0, 1, 2}, 3: {0, 1, 3}, 4: {0, 4}, 5: {0, 4, 5}, 6: {0, 6}}
	if len(unit.Branches) != 6 {
		t.Fatalf("got the branches %v", unit.Branches)
	}
	for inner, all := range around {
		for outer := range around {
			if got, want := unit.IsInBranch(inner, outer), slices.Contains(all, outer); got != want {
				t.Errorf("branch %d in branch %d: got %t", inner, outer, got)
			}
		}
	}
}
