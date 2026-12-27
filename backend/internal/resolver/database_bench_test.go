package resolver

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

func literal(schema, name string) model.NameExpression {
	n := model.NameExpression{Kind: model.NameLiteral, Text: name}
	if schema != "" {
		n.Qualifier = &schema
	}
	return n
}

// refer adds a reference in a line of its own.
func (f declaring) refer(r model.Reference) {
	line := len(f.Unit.References) + 1
	r.Location = model.SourceLocation{File: f.Unit.Path, StartLine: line, EndLine: line}
	f.Unit.References = append(f.Unit.References, r)
}

func (f declaring) table(use model.DependencyType, name model.NameExpression) {
	f.refer(model.Reference{Type: use, TargetKind: model.TargetTable, Name: name})
}

func smallDatabase(int) []Source {
	order, copybook := newFile("ORDER.rpgle"), newFile("a.rpgleinc")
	order.include("a.rpgleinc")
	copybook.textConstant(0, "HISTORY", "ARCHIVE/ORDERS")
	order.table(model.DependencyReads, literal("", "ORDERS"))
	order.table(model.DependencyUpdates, literal("SALES", "CUSTOMERS"))
	order.table(model.DependencyReferences, model.NameExpression{Kind: model.NameSymbol, Text: "HISTORY"})
	return []Source{order.Source, copybook.Source}
}

// perFile distributes work over files with 100 parts each.
func perFile(count int, add func(f declaring, i int)) []Source {
	var sources []Source
	var f declaring
	for i := range count {
		if i%100 == 0 {
			f = newFile(fmt.Sprintf("PGM%d.rpgle", i/100))
			sources = append(sources, f.Source)
		}
		add(f, i)
	}
	return sources
}

func manyTables(count int) []Source {
	return perFile(count, func(f declaring, i int) { f.table(model.DependencyReads, literal("", fmt.Sprintf("TABLE%d", i))) })
}

func repeatedReferences(count int) []Source {
	return perFile(count, func(f declaring, i int) {
		f.table([]model.DependencyType{model.DependencyReads, model.DependencyWrites}[i%2], literal("SALES", fmt.Sprintf("TABLE%d", i%10)))
	})
}

// manySchemas has tables that all have the same name, each in a schema of its
// own. One reference has no schema.
func manySchemas(count int) []Source {
	sources := perFile(count, func(f declaring, i int) { f.table(model.DependencyReads, literal(fmt.Sprintf("LIB%d", i), "ORDERS")) })
	f := newFile("AAA.rpgle")
	f.table(model.DependencyReads, literal("", "ORDERS"))
	return append(sources, f.Source)
}

// nativeFiles has files whose names are in constants, one half of them in a
// copybook.
func nativeFiles(count int) []Source {
	copybook := newFile("names.rpgleinc")
	for i := range 100 {
		copybook.textConstant(0, fmt.Sprintf("SHARED%d", i), fmt.Sprintf("LIB/SHARED%d", i))
	}
	return append(perFile(count, func(f declaring, i int) {
		name := fmt.Sprintf("SHARED%d", i%100)
		if i%100 == 0 {
			f.include("names.rpgleinc")
		}
		if i%2 == 0 {
			name = fmt.Sprintf("OWN%d", i)
			f.textConstant(0, name, fmt.Sprintf("LIB/FILE%d", i))
		}
		f.table(model.DependencyReferences, literal("", fmt.Sprintf("FILE%d", i)))
		f.table(model.DependencyReferences, model.NameExpression{Kind: model.NameSymbol, Text: name})
	}), copybook.Source)
}

func (f declaring) column(use model.DependencyType, name string, tables []model.NameExpression) {
	f.refer(model.Reference{Type: use, TargetKind: model.TargetColumn, Name: literal("", name), CandidateTables: tables})
}

func manyColumns(count int) []Source {
	return perFile(count, func(f declaring, i int) {
		table := []model.NameExpression{literal("SALES", fmt.Sprintf("TABLE%d", i/100))}
		f.column(model.DependencyReads, fmt.Sprintf("COLUMN%d", i), table)
	})
}

func namedTables(count int) []model.NameExpression {
	var tables []model.NameExpression
	for i := range count {
		tables = append(tables, literal("", fmt.Sprintf("TABLE%d", i)))
	}
	return tables
}

// ambiguousColumns has columns that can belong to 100 tables each.
func ambiguousColumns(count int) []Source {
	f, tables := newFile("ORDER.rpgle"), namedTables(100)
	for i := range count {
		f.column(model.DependencyReads, fmt.Sprintf("COLUMN%d", i), tables)
	}
	return []Source{f.Source}
}

// sharedCandidates has a statement that names ten columns of 100 tables again
// and again.
func sharedCandidates(count int) []Source {
	f, tables := newFile("ORDER.rpgle"), namedTables(100)
	for i := range count {
		f.column(model.DependencyReads, fmt.Sprintf("COLUMN%d", i%10), tables)
		f.Unit.References[i].Location = model.SourceLocation{File: f.Unit.Path, StartLine: 1, EndLine: 9}
	}
	return []Source{f.Source}
}

// listOf returns a list with the given number of parts.
func listOf(count int, separator string, part func(i int) string) string {
	parts := make([]string, count)
	for i := range parts {
		parts[i] = part(i)
	}
	return strings.Join(parts, separator)
}

// inSchemas deletes from the table T in the given number of schemas.
func inSchemas(count int) string {
	return listOf(count, "\n", func(i int) string { return fmt.Sprintf("exec sql delete from S%d.T;", i) })
}

// repeatedColumn names one column as often as there are tables.
func repeatedColumn(count int) []Source {
	return []Source{source("ORDER.rpgle", "exec sql select "+listOf(count, ", ", func(int) string { return "STATUS" })+
		" into :r from "+listOf(count, ", ", func(i int) string { return fmt.Sprintf("T%d", i) })+";")}
}

// manyAliases reads a column of one table through many aliases. The table is
// also used in as many schemas.
func manyAliases(count int) []Source {
	return []Source{source("ORDER.rpgle", "exec sql select "+listOf(count, ", ", func(i int) string { return fmt.Sprintf("A%d.STATUS", i) })+
		" into :r from "+listOf(count, ", ", func(i int) string { return fmt.Sprintf("T A%d", i) })+";\n"+inSchemas(count))}
}

var databaseProjects = []struct {
	name  string
	count int
	build func(count int) []Source
}{
	{"Small", 1, smallDatabase}, {"ManyTables", 10000, manyTables}, {"RepeatedReferences", 100000, repeatedReferences}, {"ManySchemas", 10000, manySchemas},
	{"NativeFiles", 10000, nativeFiles}, {"ManyColumns", 100000, manyColumns}, {"AmbiguousColumns", 100, ambiguousColumns}, {"SharedCandidates", 100000, sharedCandidates},
	{"RepeatedColumn", 10000, repeatedColumn}, {"ManyAliases", 1000, manyAliases},
}

func BenchmarkDatabase(b *testing.B) {
	for _, project := range databaseProjects {
		b.Run(project.name, func(b *testing.B) {
			files, entities := builtEntities(b, project.build(project.count))
			b.ReportAllocs()
			result := &Database{}
			for b.Loop() {
				result = ResolveDatabase(files, entities)
			}
			b.ReportMetric(float64(len(result.Dependencies)), "dependencies")
			b.ReportMetric(float64(len(result.Tables)), "tables")
			b.ReportMetric(float64(len(result.Columns)), "columns")
		})
	}
}

// TestTimeOfDatabase finds projects whose time grows faster than their size.
func TestTimeOfDatabase(t *testing.T) {
	const factor = 8
	timeOf := func(files *Result, entities *Entities) time.Duration {
		start := time.Now()
		ResolveDatabase(files, entities)
		return time.Since(start)
	}
	for _, project := range databaseProjects {
		smallFiles, smallEntities := builtEntities(t, project.build(max(1, project.count/4)))
		largeFiles, largeEntities := builtEntities(t, project.build(max(1, project.count/4*factor)))
		before, after := time.Hour, time.Hour
		grows := true
		for run := 0; run < 5 && grows; run++ {
			before = min(before, timeOf(smallFiles, smallEntities))
			after = min(after, timeOf(largeFiles, largeEntities))
			// As in TestTimeOfLargeProjects.
			grows = after > 100*time.Millisecond && after > 3*factor*before
		}
		t.Logf("%-20s %s", project.name, after)
		if grows {
			t.Errorf("%s: %s, but %s for %d times the size", project.name, before, after, factor)
		}
	}
}

// Every reference that copied a list of candidates would need memory for the
// whole list.
func TestMemoryOfDatabase(t *testing.T) {
	const factor = 8
	for _, project := range databaseProjects {
		small, large := min(project.count, 200), min(project.count, 200*factor)
		if large < small*factor {
			small, large = max(1, project.count/factor), max(1, project.count/factor)*factor
		}
		smallFiles, smallEntities := builtEntities(t, project.build(small))
		largeFiles, largeEntities := builtEntities(t, project.build(large))
		measure.MemoryGrowth(t, project.name, factor, func() { ResolveDatabase(smallFiles, smallEntities) }, func() { ResolveDatabase(largeFiles, largeEntities) })
	}
}
