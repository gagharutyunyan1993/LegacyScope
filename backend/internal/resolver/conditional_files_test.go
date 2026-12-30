package resolver

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

// conditionalFiles are texts with many declarations of one file in conditional
// branches: some for each block, and some of these are duplicates.
var conditionalFiles = []struct {
	name                       string
	build                      func(count int) string
	filesOfBlock, isDuplicated int
}{
	{"Blocks", func(count int) string {
		return strings.Repeat("/if defined(A)\n%s/elseif defined(B)\n%s%s/endif\n", count)
	}, 3, 1},
	{"EmptyElse", func(count int) string {
		return strings.Repeat("/if defined(A)\n%s/elseif defined(B)\n%s/else\n/endif\n", count)
	}, 2, 0},
	{"Covered", func(count int) string { // only the first block counts
		return strings.Repeat("/if defined(A)\n%s/else\n%s/endif\n%s", count)
	}, 3, 3},
	{"NestedCovered", func(count int) string { // each block covers a branch of the one around it
		return strings.Repeat("/if defined(A)\n", count) + strings.Repeat("%s/else\n%s/endif\n%s", count)
	}, 3, 2},
	{"Branches", func(count int) string {
		return "/if defined(A)\n" + strings.Repeat("/elseif defined(B)\n%s%s", count) + "/endif\n"
	}, 2, 1},
	{"Nested", func(count int) string {
		return strings.Repeat("/if defined(A)\n/if defined(B)\n%s/endif\n", count) + strings.Repeat("%s/endif\n", count)
	}, 2, 0},
	{"NestedDuplicates", func(count int) string {
		return strings.Repeat("/if defined(A)\n%s%s", count) + strings.Repeat("/endif\n", count)
	}, 2, 2},
	{"Damaged", func(count int) string {
		return strings.Repeat("%s/if defined(A)\n%s%s/else\n", count)
	}, 3, 1},
}

// conditionalFile parses such a text. Every %s in it becomes a declaration
// with another table.
func conditionalFile(text string) []Source {
	var code strings.Builder
	for i, part := range strings.Split(text, "%s") {
		if i > 0 {
			fmt.Fprintf(&code, "dcl-f F disk(80) extfile('TABLE%d');\n", i)
		}
		code.WriteString(part)
	}
	return []Source{source("APP.rpgle", code.String())}
}

func TestConditionalFiles(t *testing.T) {
	const count = 1000
	for _, tt := range conditionalFiles {
		p := project(t, conditionalFile(tt.build(count))...)
		duplicates := 0
		for _, d := range p.Diagnostics {
			if d.Code == model.DiagnosticDuplicateDeclaration {
				duplicates++
			}
		}
		used := count * (tt.filesOfBlock - tt.isDuplicated)
		switch tt.name {
		case "NestedDuplicates", "NestedCovered": // the first one is around all others
			used++
		case "Covered":
			used += 2
		}
		if want := count*tt.filesOfBlock - used; len(p.Tables) != used || len(p.Dependencies) != used || duplicates != want {
			t.Errorf("%s: got %d tables, %d dependencies and %d duplicates; want %d and %d", tt.name, len(p.Tables), len(p.Dependencies), duplicates, used, want)
		}
	}
}

func TestMemoryOfConditionalFiles(t *testing.T) {
	const factor = 8
	resolve := func(sources []Source) func() {
		return func() {
			if _, err := Resolve(sources, DefaultConfig()); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, text := range conditionalFiles {
		measure.MemoryGrowth(t, text.name, factor, resolve(conditionalFile(text.build(1000))), resolve(conditionalFile(text.build(1000*factor))))
	}
}

func BenchmarkConditionalFiles(b *testing.B) {
	for _, text := range conditionalFiles {
		for _, count := range []int{1000, 2000, 4000, 8000, 16000} {
			b.Run(fmt.Sprintf("%s/%d", text.name, count), func(b *testing.B) {
				code := text.build(count)
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Resolve(conditionalFile(code), DefaultConfig()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
