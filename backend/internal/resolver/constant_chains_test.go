package resolver

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

// constantChain is a program that includes a chain of copybooks: each of them
// includes the next one, and the last one contains constants that can also be
// calls. Another program declares prototypes.
type constantChain struct {
	name       string
	constants  int
	everywhere bool // every copybook has a constant, not only the last one
	hasOwnName bool // and each of them another one

	// prototype says where the prototypes are. If it is empty, nothing has the
	// name of a constant. They are all in one file: "program" (the first one),
	// "OTHER", or the "first", "middle" or "last" copybook. Or each of them is in
	// another one: "each" (next to its constant), "before" or "after" (in the
	// neighbor in the chain), "chain" (in a second chain), "programs" (in a
	// program that includes only the copybook of the constant and those after it),
	// "procedures" (the same in a procedure of the copybook before), "headers" (in
	// a copybook of its own; all directives are written twice) or "circle" (like
	// "each", and the last copybook includes the first one).
	prototype string
}

var constantChains = []constantChain{
	{"Unrelated", 1, false, false, ""},
	{"OtherProgram", 1, false, false, "OTHER"},
	{"Start", 1, false, false, "first"},
	{"Middle", 1, false, false, "middle"},
	{"End", 1, false, false, "last"},
	{"SeveralNames", 20, false, false, "OTHER"},
	{"SeveralNamesInMiddle", 20, false, false, "middle"},
	{"EveryCopybook", 1, true, false, "OTHER"},
	{"EveryCopybookAtEnd", 1, true, false, "last"},
	{"OwnNames", 1, true, true, "OTHER"},
	{"OwnNamesAtStart", 1, true, true, "program"},
	{"OwnPrototypes", 1, true, true, "each"},
	{"OwnPrototypesBefore", 1, true, true, "before"},
	{"OwnPrototypesAfter", 1, true, true, "after"},
	{"OwnPrototypesInChain", 1, true, true, "chain"},
	{"OwnPrototypesInPrograms", 1, true, true, "programs"},
	{"OwnPrototypesInProcedures", 1, true, true, "procedures"},
	{"OwnPrototypesInHeaders", 1, true, true, "headers"},
	{"OwnPrototypesInCircle", 1, true, true, "circle"},
	{"EveryCopybookInPrograms", 1, true, false, "programs"},
}

func (c constantChain) build(count int) []Source {
	names := c.constants
	if c.hasOwnName {
		names = count
	}
	write := func(format string, from, to int) string {
		var text strings.Builder
		for i := from; i < to; i++ {
			fmt.Fprintf(&text, format, fmt.Sprintf("K%d", i))
		}
		return text.String()
	}
	const constant, prototype = "dcl-c\n  %s (1);\n", "dcl-pr %s extpgm('REAL') end-pr;\n"
	prototypes := write(prototype, 0, names)
	place := map[string]int{"first": 0, "middle": count / 2, "last": count - 1}
	app, other := "/copy C0.rpgleinc\n"+write("%s(1:2);\n", 0, names), ""
	switch c.prototype {
	case "":
		other = "dcl-pr Z extpgm('REAL') end-pr;\n"
	case "OTHER":
		other = prototypes
	case "program":
		app += prototypes
	case "chain":
		app += "/copy D0.rpgleinc\n"
	}
	sources := []Source{source("APP.rpgle", app), source("OTHER.rpgle", other), source("REAL.rpgle", "")}
	for i := range count {
		text := ""
		if at, isInChain := place[c.prototype]; isInChain && i == at {
			text = prototypes
		}
		switch {
		case c.hasOwnName:
			text += write(constant, i, i+1)
		case c.everywhere || i == count-1:
			text += write(constant, 0, names)
		}
		next := ""
		if i < count-1 {
			next = "/copy %s" + fmt.Sprintf("%d.rpgleinc\n", i+1)
			text += fmt.Sprintf(next, "C")
		}
		own := write(prototype, i%names, i%names+1)
		switch c.prototype {
		case "each":
			text += own
		case "circle":
			text += own
			if next == "" {
				text += "/copy C0.rpgleinc\n"
			}
		case "headers":
			text += strings.Repeat(fmt.Sprintf("/copy H%d.rpgleinc\n", i), 2)
			if next != "" {
				text += fmt.Sprintf(next, "C")
			}
			sources = append(sources, source(fmt.Sprintf("H%d.rpgleinc", i), own))
		case "before":
			text += write(prototype, i+1, min(i+2, count))
		case "after":
			text += write(prototype, max(i-1, 0), i)
		case "chain":
			if next != "" {
				own += fmt.Sprintf(next, "D")
			}
			sources = append(sources, source(fmt.Sprintf("D%d.rpgleinc", i), own))
		case "programs":
			sources = append(sources, source(fmt.Sprintf("P%d.rpgle", i), own+fmt.Sprintf("/copy C%d.rpgleinc\n", i)))
		case "procedures":
			if next != "" {
				text += fmt.Sprintf("dcl-proc Q%d;\n", i) + write(prototype, i+1, i+2) + fmt.Sprintf(next, "C") + "end-proc;\n"
			}
		}
		sources = append(sources, source(fmt.Sprintf("C%d.rpgleinc", i), text))
	}
	return sources
}

// The chains must contain what their names say. Otherwise the checks of the
// time would prove nothing.
func TestConstantChains(t *testing.T) {
	const count = 40
	want := map[string][3]int{ // calls, constants and reported constants
		"Unrelated":            {0, 1, 0},
		"OtherProgram":         {0, 1, 0},
		"Start":                {1, 1, 1},
		"Middle":               {1, 1, 1},
		"End":                  {1, 0, 1}, // the prototype stands in the same file
		"SeveralNames":         {0, 20, 0},
		"SeveralNamesInMiddle": {20, 20, 20},
		"EveryCopybook":        {0, count, 0},
		"EveryCopybookAtEnd":   {1, 0, count}, // or in one that all of them include
		"OwnNames":             {0, count, 0},
		"OwnNamesAtStart":      {count, count, count},

		"OwnPrototypes":             {count, 0, count},
		"OwnPrototypesBefore":       {count - 1, count, count - 1},
		"OwnPrototypesAfter":        {count - 1, 1, count - 1},
		"OwnPrototypesInChain":      {count, count, count},
		"OwnPrototypesInPrograms":   {0, count, count},
		"OwnPrototypesInProcedures": {0, count, count - 1},
		"OwnPrototypesInHeaders":    {count, 0, count},
		"OwnPrototypesInCircle":     {count, 0, count},
		"EveryCopybookInPrograms":   {0, count, count},
	}
	for _, chain := range constantChains {
		p := project(t, chain.build(count)...)
		var got [3]int
		for _, d := range p.Dependencies {
			if d.Type == model.DependencyCalls {
				got[0]++
			}
		}
		got[1] = len(p.Variables)
		for _, d := range p.Diagnostics {
			if d.Code == model.DiagnosticSyntaxError {
				got[2]++
			}
		}
		if expected, isKnown := want[chain.name]; !isKnown || got != expected {
			t.Errorf("%s: got %d calls, constants and reports, want %d", chain.name, got, expected)
		}
	}
}

func TestMemoryOfConstantChains(t *testing.T) {
	const factor = 8
	for _, chain := range constantChains {
		resolve := func(count int) func() {
			sources := chain.build(count)
			return func() {
				if _, err := Resolve(sources, DefaultConfig()); err != nil {
					t.Fatal(err)
				}
			}
		}
		measure.MemoryGrowth(t, chain.name, factor, resolve(250), resolve(250*factor))
	}
}

// stages are the parts of the resolver that are measured. Each
// function prepares one of them.
var stages = []struct {
	name    string
	prepare func(t testing.TB, sources []Source) func()
}{
	{"ResolveIncludes", func(t testing.TB, sources []Source) func() { return func() { resolvedFiles(t, sources) } }},
	{"BuildEntities", func(t testing.TB, sources []Source) func() {
		files := resolvedFiles(t, sources)
		return func() {
			if _, err := BuildEntities(files); err != nil {
				t.Fatal(err)
			}
		}
	}},
	{"ResolveCalls", func(t testing.TB, sources []Source) func() {
		files, entities := builtEntities(t, sources)
		return func() { ResolveCalls(files, entities, DefaultConfig()) }
	}},
	{"ResolveDatabase", func(t testing.TB, sources []Source) func() {
		files, entities := builtEntities(t, sources)
		return func() { ResolveDatabase(files, entities) }
	}},
	{"Resolve", func(t testing.TB, sources []Source) func() {
		return func() {
			if _, err := Resolve(sources, DefaultConfig()); err != nil {
				t.Fatal(err)
			}
		}
	}},
}

func BenchmarkConstantChains(b *testing.B) {
	for _, chain := range constantChains {
		for _, count := range []int{500, 1000, 2000, 4000, 8000, 16000} {
			sources := chain.build(count)
			for _, stage := range stages {
				b.Run(fmt.Sprintf("%s/%s/%d", chain.name, stage.name, count), func(b *testing.B) {
					run := stage.prepare(b, sources)
					b.ReportAllocs()
					for b.Loop() {
						run()
					}
				})
			}
		}
	}
}
