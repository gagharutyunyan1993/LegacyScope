package resolver

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/model"
)

// declaring builds the result of a parser without a source text.
type declaring struct{ Source }

func newFile(path string) declaring { return declaring{parsed(path)} }

// add adds a declaration to the one with the given number and returns its own.
func (f declaring) add(owner int, d model.Declaration) int {
	unit := f.Unit
	number := len(unit.Declarations) + 1
	d.Owner, d.Scope = owner, []string{}
	if owner > 0 {
		o := unit.Declarations[owner-1]
		d.Scope = append(append(d.Scope, o.Scope...), o.Name)
	}
	d.Location = model.SourceLocation{File: unit.Path, StartLine: number, EndLine: number}
	unit.Declarations = append(unit.Declarations, d)
	return number
}

func (f declaring) variable(owner int, name string, kind model.VariableKind) int {
	return f.add(owner, model.Declaration{Kind: model.DeclarationVariable, Name: name, VariableKind: &kind, DataType: new("char(10)"), Qualified: kind == model.VariableKindDataStructure})
}

func (f declaring) procedure(name string) int {
	return f.add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: name, Linkage: new(model.LinkageProcedure), LinkageName: &model.NameExpression{Kind: model.NameLiteral, Text: name}})
}

func (f declaring) prototype(name string) int {
	return f.add(0, model.Declaration{Kind: model.DeclarationPrototype, Name: name, Linkage: new(model.LinkageProcedure), LinkageName: &model.NameExpression{Kind: model.NameLiteral, Text: name}})
}

// The builders of projects have the given number of files or declarations.

func smallEntities(int) []Source {
	order, tax := newFile("ORDER.rpgle"), newFile("TAXLIB.rpgleinc")
	for i := range 10 {
		order.variable(0, fmt.Sprintf("FIELD%d", i), model.VariableKindVariable)
	}
	p := order.procedure("CALC")
	order.variable(p, "AMOUNT", model.VariableKindParameter)
	row := order.variable(p, "ROW", model.VariableKindDataStructure)
	order.variable(row, "ID", model.VariableKindSubfield)
	tax.prototype("CALC")
	tax.prototype("ROUND")
	return []Source{order.Source, tax.Source}
}

func manyPrograms(count int) []Source {
	var sources []Source
	for i := range count {
		f := newFile(fmt.Sprintf("LIB%d/PGM%d.rpgle", i, i/2)) // two of each name
		f.variable(0, "ID", model.VariableKindVariable)
		sources = append(sources, f.Source)
	}
	return sources
}

func manyVariables(count int) []Source {
	f := newFile("ORDER.rpgle")
	for i := range count {
		f.variable(0, fmt.Sprintf("FIELD%d", i), model.VariableKindVariable)
	}
	return []Source{f.Source}
}

func manyProcedures(count int) []Source {
	f := newFile("ORDER.rpgle")
	for i := range count {
		name := fmt.Sprintf("PROC%d", i)
		f.prototype(name)
		p := f.procedure(name)
		f.variable(p, "ID", model.VariableKindParameter)
		f.variable(p, "TOTAL", model.VariableKindVariable)
	}
	return []Source{f.Source}
}

func duplicateNames(count int) []Source {
	f := newFile("ORDER.rpgle")
	f.variable(0, "AMOUNT", model.VariableKindVariable)
	for range count / 2 {
		s := f.variable(0, "AMOUNT", model.VariableKindDataStructure)
		f.variable(s, "ID", model.VariableKindSubfield)
		f.procedure("AMOUNT")
	}
	return []Source{f.Source}
}

func sharedCopybook(count int) []Source {
	copybook := newFile("copy/COMMON.rpgleinc")
	for i := range 1000 {
		copybook.prototype(fmt.Sprintf("PROC%d", i))
		copybook.variable(0, fmt.Sprintf("FIELD%d", i), model.VariableKindVariable)
	}
	sources := []Source{copybook.Source}
	for i := range count {
		sources = append(sources, parsed(fmt.Sprintf("PGM%d.rpgle", i), "copy/COMMON.rpgleinc"))
	}
	return sources
}

func nestedStructures(count int) []Source {
	f := newFile("ORDER.rpgle")
	for i := range count / 30 {
		owner := 0
		for depth := range 30 {
			owner = f.variable(owner, fmt.Sprintf("PART%d", i*(1-min(depth, 1))), model.VariableKindDataStructure)
		}
		f.variable(owner, "ID", model.VariableKindSubfield)
	}
	return []Source{f.Source}
}

var entityProjects = []struct {
	name  string
	count int
	build func(count int) []Source
}{
	{"Small", 1, smallEntities}, {"ManyPrograms", 10000, manyPrograms}, {"ManyVariables", 100000, manyVariables}, {"ManyProcedures", 10000, manyProcedures},
	{"DuplicateNames", 10000, duplicateNames}, {"SharedCopybook", 1000, sharedCopybook}, {"NestedStructures", 10000, nestedStructures},
	{"RepeatedColumn", 10000, repeatedColumn},
}

func resolvedFiles(t testing.TB, sources []Source) *Result {
	files, err := ResolveIncludes(sources)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func BenchmarkEntities(b *testing.B) {
	for _, project := range entityProjects {
		b.Run(project.name, func(b *testing.B) {
			files := resolvedFiles(b, project.build(project.count))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := BuildEntities(files); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkLookup finds one name among 100 000. The time must be that of a
// lookup in a map.
func BenchmarkLookup(b *testing.B) {
	files := resolvedFiles(b, manyVariables(100000))
	e, err := BuildEntities(files)
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if e.symbols.scopeOf(0, model.Reference{}).names["FIELD99999"].entity == nil {
			b.Fatal("not found")
		}
	}
}

// TestTimeOfEntities finds projects whose time grows faster than their size.
// Every declaration is also looked up once.
func TestTimeOfEntities(t *testing.T) {
	const factor = 8
	timeOf := func(files *Result) time.Duration {
		start := time.Now()
		e, err := BuildEntities(files)
		if err != nil {
			t.Fatal(err)
		}
		for i, file := range files.Files {
			for _, d := range file.Unit.Declarations {
				if s := e.symbols.scopeOf(i, model.Reference{Owner: d.Owner}); s != nil && s.names[d.Name] == (declared{}) {
					t.Fatalf("%s was not found", strings.Join(append(d.Scope, d.Name), "."))
				}
			}
		}
		return time.Since(start)
	}
	for _, project := range entityProjects {
		small, large := resolvedFiles(t, project.build(project.count/2)), resolvedFiles(t, project.build(project.count/2*factor))
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOf(small))
			after = min(after, timeOf(large))
			// As in TestTimeOfLargeProjects.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-17s %s", project.name, after)
		if grows {
			t.Errorf("%s: %s, but %s for %d times the size", project.name, before, after, factor)
		}
	}
}
