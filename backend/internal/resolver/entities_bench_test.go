package resolver

import (
	"fmt"
	"strings"
	"testing"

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
	d := model.Declaration{Kind: model.DeclarationVariable, Name: name, VariableKind: &kind, DataType: new("char(10)"), Qualified: kind == model.VariableKindDataStructure}
	if owner > 0 {
		d.Depth = f.Unit.Declarations[owner-1].Depth
	}
	if d.Qualified {
		d.Depth++
	}
	return f.add(owner, d)
}

func (f declaring) procedure(name string) int {
	return f.add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: name, Linkage: new(model.LinkageProcedure), LinkageName: &model.NameExpression{Kind: model.NameLiteral, Text: name}})
}

func (f declaring) prototype(name string) int {
	return f.add(0, model.Declaration{Kind: model.DeclarationPrototype, Name: name, Linkage: new(model.LinkageProcedure), LinkageName: &model.NameExpression{Kind: model.NameLiteral, Text: name}})
}

// nativeFile adds a dcl-f with a reference to its table.
func (f declaring) nativeFile(owner int, name, table string) {
	number := f.add(owner, model.Declaration{Kind: model.DeclarationFile, Name: name})
	d := f.Unit.Declarations[number-1]
	f.Unit.References = append(f.Unit.References, model.Reference{
		Type: model.DependencyReferences, TargetKind: model.TargetTable, Scope: d.Scope, Owner: owner, Declaration: number, Location: d.Location, Name: literal("", table), AllColumns: true,
	})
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

// repeatedFiles has as many native files as repetitions of them. All of the
// repetitions name the same table.
func repeatedFiles(count int) []Source {
	f := newFile("ORDER.rpgle")
	for i := range count {
		f.nativeFile(0, fmt.Sprintf("FILE%d", i), fmt.Sprintf("TABLE%d", i))
	}
	for i := range count {
		f.nativeFile(0, fmt.Sprintf("FILE%d", i), "OTHER")
	}
	return []Source{f.Source}
}

// oneRepeatedFile declares a name again and again.
func oneRepeatedFile(count int) []Source {
	f := newFile("ORDER.rpgle")
	for i := range count {
		f.nativeFile(0, "FILE", fmt.Sprintf("TABLE%d", i))
	}
	return []Source{f.Source}
}

// repeatedFilesInProcedures declares the same name twice in each procedure.
func repeatedFilesInProcedures(count int) []Source {
	f := newFile("ORDER.rpgle")
	for i := range count {
		p := f.procedure(fmt.Sprintf("PROC%d", i))
		f.nativeFile(p, "FILE", fmt.Sprintf("TABLE%d", i))
		f.nativeFile(p, "FILE", "OTHER")
	}
	return []Source{f.Source}
}

// Of all these files, only the first ones count.
func TestRepeatedFiles(t *testing.T) {
	for _, tt := range []struct {
		name               string
		build              func(count int) []Source
		tables, duplicates int // for 1000 files
	}{{"RepeatedFiles", repeatedFiles, 1000, 1000}, {"OneRepeatedFile", oneRepeatedFile, 1, 999}, {"InProcedures", repeatedFilesInProcedures, 1000, 1000}} {
		p, err := Resolve(tt.build(1000), DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Tables) != tt.tables || len(p.Dependencies) != tt.tables || len(p.Diagnostics) != tt.duplicates {
			t.Errorf("%s: got %d tables, %d dependencies and %d diagnostics", tt.name, len(p.Tables), len(p.Dependencies), len(p.Diagnostics))
		}
	}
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
	{"RepeatedColumn", 10000, repeatedColumn}, {"RepeatedFiles", 4000, repeatedFiles}, {"OneRepeatedFile", 8000, oneRepeatedFile}, {"RepeatedFilesInProcedures", 4000, repeatedFilesInProcedures},
	{"AmbiguousConstants", 10000, ambiguousConstants}, {"AmbiguousCopybooks", 4000, ambiguousCopybooks},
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

// buildAndLookUp also looks up every declaration once.
func buildAndLookUp(t testing.TB, files *Result) {
	e, err := BuildEntities(files)
	if err != nil {
		t.Fatal(err)
	}
	for i, file := range files.Files {
		for n, d := range file.Unit.Declarations {
			if e.verdicts[declarationAt{i, n}] == damaged {
				continue
			}
			if s := e.symbols.scopeOf(i, model.Reference{Owner: d.Owner}); s != nil && s.names[d.Name] == (declared{}) && s.files[d.Name] == nil {
				t.Fatalf("%s was not found", strings.Join(append(d.Scope, d.Name), "."))
			}
		}
	}
}

func TestLookupInProjectsOfBenchmarks(t *testing.T) {
	for _, project := range entityProjects {
		buildAndLookUp(t, resolvedFiles(t, project.build(min(project.count, 100))))
	}
}
