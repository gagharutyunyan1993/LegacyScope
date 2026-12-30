package resolver

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

func inStructure(name, copybook string) string {
	return fmt.Sprintf("dcl-ds %s qualified;\n  /copy %s.rpgleinc\nend-ds;\n", name, copybook)
}

func subfields(count int) string {
	var text strings.Builder
	for i := range count {
		fmt.Fprintf(&text, "field%d packed(11:2);\n", i)
	}
	return text.String()
}

// manyFields has one copybook with many subfields.
func manyFields(count int) []Source {
	return []Source{source("APP.rpgle", inStructure("row", "fields")), source("fields.rpgleinc", subfields(count))}
}

// sharedFields has five copybooks that all programs include in structures.
func sharedFields(count int) []Source {
	var sources []Source
	text := ""
	for i := range 5 {
		text += inStructure(fmt.Sprintf("row%d", i), fmt.Sprintf("fields%d", i))
		sources = append(sources, source(fmt.Sprintf("fields%d.rpgleinc", i), subfields(20)))
	}
	for i := range count {
		sources = append(sources, source(fmt.Sprintf("PGM%d.rpgle", i), text))
	}
	return sources
}

// manyStructures has a program with a copybook for each of its structures.
func manyStructures(count int) []Source {
	var sources []Source
	var text strings.Builder
	for i := range count {
		text.WriteString(inStructure(fmt.Sprintf("row%d", i), fmt.Sprintf("fields%d", i)))
		sources = append(sources, source(fmt.Sprintf("fields%d.rpgleinc", i), subfields(3)))
	}
	return append(sources, source("APP.rpgle", text.String()))
}

// fieldChain has copybooks with subfields that include the next one. The last
// one includes the first one if they form a cycle.
func fieldChain(count int, isCycle bool) []Source {
	var sources []Source
	for i := range count {
		text := subfields(3)
		if next := i + 1; next < count {
			text += fmt.Sprintf("/copy fields%d.rpgleinc", next)
		} else if isCycle {
			text += "/copy fields0.rpgleinc"
		}
		sources = append(sources, source(fmt.Sprintf("fields%d.rpgleinc", i), text))
	}
	return sources
}

func deepFields(count int) []Source {
	return append(fieldChain(count, false), source("APP.rpgle", inStructure("row", "fields0")))
}

func circularFields(count int) []Source {
	return append(fieldChain(count, true), source("APP.rpgle", inStructure("row", "fields0")))
}

// commonTail has as many programs as copybooks in the chain that all of them
// include, half of them in a structure and half of them outside.
func commonTail(count int) []Source {
	sources := fieldChain(count, false)
	for i := range count {
		text := inStructure("row", "fields0")
		if i%2 == 1 {
			text = "/copy fields0.rpgleinc"
		}
		sources = append(sources, source(fmt.Sprintf("PGM%d.rpgle", i), text))
	}
	return sources
}

// manyDepths has a chain of copybooks that stands in 1 to 30 data structures,
// each time in another program. That is the largest number of visits to a file.
func manyDepths(count int) []Source {
	sources := fieldChain(count, false)
	for depth := 1; depth <= model.MaxNesting; depth++ {
		text := strings.Repeat("dcl-ds s qualified;\n", depth) + "/copy fields0.rpgleinc\n" + strings.Repeat("end-ds;\n", depth)
		sources = append(sources, source(fmt.Sprintf("PGM%d.rpgle", depth), text))
	}
	return sources
}

// growingCycle has copybooks that form a cycle through one data structure, so
// they get deeper in every round.
func growingCycle(count int) []Source {
	sources := fieldChain(count, true)
	sources[0] = source("fields0.rpgleinc", "id int(10);\n"+inStructure("row", "fields1"))
	return append(sources, source("APP.rpgle", inStructure("row", "fields0")))
}

// repeatedTree has copybooks that include the next one in two data structures.
// The number of paths doubles with every file.
func repeatedTree(count int) []Source {
	var sources []Source
	for i := range count {
		text := subfields(2)
		if next := i + 1; next < count {
			text += inStructure("a", fmt.Sprintf("fields%d", next)) + inStructure("b", fmt.Sprintf("fields%d", next)) + fmt.Sprintf("/copy fields%d.rpgleinc\n", next)
		}
		sources = append(sources, source(fmt.Sprintf("fields%d.rpgleinc", i), text))
	}
	return append(sources, source("APP.rpgle", inStructure("row", "fields0")))
}

// manyConstants has a copybook with constants that programs use in enumerations
// and outside of them.
func manyConstants(count int) []Source {
	var constants strings.Builder
	for i := range count {
		fmt.Fprintf(&constants, "dcl-c NAME%d const('PGM%d');\n", i, i)
	}
	return []Source{
		source("fields.rpgleinc", constants.String()), source("APP.rpgle", "/copy fields.rpgleinc"),
		source("OTHER.rpgle", "dcl-enum names qualified;\n/copy fields.rpgleinc\nend-enum;"),
	}
}

var fragmentProjects = []struct {
	name  string
	count int
	build func(count int) []Source
}{
	{"ManyFields", 10000, manyFields}, {"SharedFields", 1000, sharedFields}, {"ManyStructures", 5000, manyStructures},
	{"DeepFields", 10000, deepFields}, {"CommonTail", 1000, commonTail}, {"CircularFields", 1000, circularFields},
	{"ManyDepths", 1000, manyDepths}, {"GrowingCycle", 1000, growingCycle}, {"RepeatedTree", 1000, repeatedTree}, {"ManyConstants", 10000, manyConstants},
}

func BenchmarkFragments(b *testing.B) {
	for _, tt := range fragmentProjects {
		for _, divisor := range []int{8, 4, 2, 1} {
			b.Run(fmt.Sprintf("%s/%d", tt.name, tt.count/divisor), func(b *testing.B) {
				sources := tt.build(tt.count / divisor)
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Resolve(sources, DefaultConfig()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkFragmentsParsed also parses the files, which are read once for each
// kind of declaration that can be around them.
func BenchmarkFragmentsParsed(b *testing.B) {
	for _, count := range []int{1250, 2500, 5000, 10000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Resolve(manyFields(count), DefaultConfig()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestMemoryOfFragments(t *testing.T) {
	const factor = 8
	for _, tt := range fragmentProjects {
		resolve := func(count int) func() {
			sources := tt.build(count)
			return func() {
				if _, err := Resolve(sources, DefaultConfig()); err != nil {
					t.Fatal(err)
				}
			}
		}
		measure.MemoryGrowth(t, tt.name, factor, resolve(100), resolve(100*factor))
	}
}

func TestProjectsOfFragments(t *testing.T) {
	for _, tt := range fragmentProjects {
		p := project(t, tt.build(8)...)
		for _, d := range p.Diagnostics {
			isExpected := d.Code == "CIRCULAR_INCLUDE"
			switch tt.name {
			case "CommonTail": // the programs that include the subfields outside of a structure are wrong
				isExpected = d.Code == "UNKNOWN_SYMBOL"
			case "GrowingCycle":
				isExpected = isExpected || d.Message == model.NestedTooDeep
			case "ManyConstants":
				isExpected = d.Code == "UNSUPPORTED_SYNTAX" && d.FileID == "file:OTHER.rpgle"
			}
			if !isExpected {
				t.Errorf("%s: got %+v", tt.name, d)
			}
		}
		if len(p.Dependencies) == 0 || len(p.Variables) < 8 {
			t.Errorf("%s has %d dependencies and %d variables", tt.name, len(p.Dependencies), len(p.Variables))
		}
	}
}
