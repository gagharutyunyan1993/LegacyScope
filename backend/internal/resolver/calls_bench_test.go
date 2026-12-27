package resolver

import (
	"fmt"
	"testing"
	"time"

	"legacyscope/internal/model"
)

// call adds a call to the declaration with the given number.
func (f declaring) call(owner int, name string) {
	line := len(f.Unit.References) + 1
	r := model.Reference{Type: model.DependencyCalls, TargetKind: model.TargetCallable, Owner: owner, Name: model.NameExpression{Kind: model.NameLiteral, Text: name}, Location: model.SourceLocation{File: f.Unit.Path, StartLine: line, EndLine: line}}
	if owner > 0 {
		r.Scope = []string{f.Unit.Declarations[owner-1].Name}
	}
	f.Unit.References = append(f.Unit.References, r)
}

func (f declaring) programPrototype(name, program string) {
	f.add(0, model.Declaration{Kind: model.DeclarationPrototype, Name: name, Linkage: new(model.LinkageProgram), LinkageName: &model.NameExpression{Kind: model.NameLiteral, Text: program}})
}

func (f declaring) include(path string) {
	f.Unit.References = append(f.Unit.References, model.Reference{Type: model.DependencyIncludes, PathPatterns: []string{path}})
}

func smallCalls(int) []Source {
	order, invoice := newFile("ORDER.rpgle"), newFile("copybooks/invoice.rpgleinc")
	order.include("copybooks/invoice.rpgleinc")
	notify := order.procedure("NOTIFY")
	order.variable(0, "ITEMS", model.VariableKindVariable)
	invoice.programPrototype("PRINT", "INVOICE")
	for _, name := range []string{"NOTIFY", "ITEMS", "PRINT"} {
		order.call(0, name)
		order.call(notify, name)
	}
	return []Source{order.Source, invoice.Source}
}

// manyCalls has a program with many calls of 100 procedures and arrays, one
// half in a copybook.
func manyCalls(count int) []Source {
	order, copybook := newFile("ORDER.rpgle"), newFile("a.rpgleinc")
	order.include("a.rpgleinc")
	for i := range 25 {
		order.procedure(fmt.Sprintf("N%d", i))
		order.variable(0, fmt.Sprintf("N%d", 25+i), model.VariableKindVariable)
		copybook.prototype(fmt.Sprintf("N%d", 50+i))
		copybook.programPrototype(fmt.Sprintf("N%d", 75+i), fmt.Sprintf("P%d", i))
	}
	for i := range count {
		order.call(1+i%2*2, fmt.Sprintf("N%d", i%100))
	}
	return []Source{order.Source, copybook.Source}
}

// callingPrograms has programs that each call ten others.
func callingPrograms(count int) []Source {
	var sources []Source
	for i := range count {
		f := newFile(fmt.Sprintf("PGM%d.rpgle", i))
		for k := range 10 {
			name := fmt.Sprintf("PGM%d", (i*7+k)%count)
			f.programPrototype(name, name)
			f.call(0, name)
		}
		sources = append(sources, f.Source)
	}
	return sources
}

// manyExports has modules with 100 exported procedures and as many programs,
// which call ten of them.
func manyExports(count int) []Source {
	var sources []Source
	for i := range count / 100 {
		module, program := newFile(fmt.Sprintf("MOD%d.rpgle", i)), newFile(fmt.Sprintf("PGM%d.rpgle", i))
		for k := range 100 {
			module.procedure(fmt.Sprintf("PROC%d", i*100+k))
		}
		for k := range 10 {
			name := fmt.Sprintf("PROC%d", (i*37+k*101)%count)
			program.prototype(name)
			program.call(0, name)
		}
		sources = append(sources, module.Source, program.Source)
	}
	return sources
}

// deepIncludes has a long chain of copybooks. The program at its start calls
// procedures that the last one declares, and names that nobody declares.
func deepIncludes(count int) []Source {
	order := newFile("ORDER.rpgle")
	order.include("C0.rpgleinc")
	sources := []Source{order.Source}
	for i := range count {
		f := newFile(fmt.Sprintf("C%d.rpgleinc", i))
		if i < count-1 {
			f.include(fmt.Sprintf("C%d.rpgleinc", i+1))
		} else {
			for k := range 100 {
				f.prototype(fmt.Sprintf("PROC%d", k))
			}
		}
		sources = append(sources, f.Source)
	}
	for i := range count {
		order.call(0, fmt.Sprintf("PROC%d", i%200))
	}
	return sources
}

// missingSymbols has programs with 1000 copybooks each. They call names that
// are not declared at all, or only in a file that they do not include.
func missingSymbols(count int) []Source {
	var sources []Source
	other := newFile("other.rpgleinc")
	for i := range 50 {
		other.prototype(fmt.Sprintf("OTHER%d", i))
	}
	sources = append(sources, other.Source)
	for i := range 1000 {
		f := newFile(fmt.Sprintf("C%d.rpgleinc", i))
		f.prototype(fmt.Sprintf("PROC%d", i))
		sources = append(sources, f.Source)
	}
	for i := range count / 1000 {
		f := newFile(fmt.Sprintf("PGM%d.rpgle", i))
		for k := range 1000 {
			f.include(fmt.Sprintf("C%d.rpgleinc", k))
		}
		for k := range 1000 {
			f.call(0, fmt.Sprintf([]string{"NONE%d", "OTHER%d"}[k%2], k%50))
		}
		sources = append(sources, f.Source)
	}
	return sources
}

// sharedPrototypes has programs that include the same copybook, which
// includes ten others.
func sharedPrototypes(count int) []Source {
	all := newFile("copy/ALL.rpgleinc")
	sources := []Source{all.Source}
	for i := range 10 {
		f := newFile(fmt.Sprintf("copy/C%d.rpgleinc", i))
		all.include(f.Unit.Path)
		for k := range 100 {
			f.prototype(fmt.Sprintf("PROC%d", i*100+k))
		}
		sources = append(sources, f.Source)
	}
	for i := range count {
		f := newFile(fmt.Sprintf("PGM%d.rpgle", i))
		f.include("copy/ALL.rpgleinc")
		for k := range 10 {
			f.call(0, fmt.Sprintf("PROC%d", (i+k*97)%1000))
		}
		sources = append(sources, f.Source)
	}
	return sources
}

// ambiguousCalls has 100 programs with the same name, and as many procedures.
// Every library also has a copybook with the same prototypes.
func ambiguousCalls(count int) []Source {
	var sources []Source
	for i := range 100 {
		f := newFile(fmt.Sprintf("LIB%d/PAYMENT.rpgle", i))
		f.procedure("FORMAT")
		sources = append(sources, f.Source)
	}
	for i := range count / 100 {
		copybook, program := newFile(fmt.Sprintf("LIB%d/COMMON.rpgleinc", i)), newFile(fmt.Sprintf("LIB%d/PGM%d.rpgle", i, i))
		copybook.programPrototype("PAY", "PAYMENT")
		copybook.prototype("FORMAT")
		program.include(copybook.Unit.Path)
		program.call(0, "PAY")
		program.call(0, "FORMAT")
		sources = append(sources, copybook.Source, program.Source)
	}
	return sources
}

// sameSymbolicExport has procedures that all take the same external name from
// a constant. Nobody calls them.
func sameSymbolicExport(count int) []Source {
	f := newFile("MODULE.rpgle")
	f.textConstant(0, "NAME", "work")
	for i := range count {
		f.add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: fmt.Sprintf("PROC%d", i), Linkage: new(model.LinkageProcedure), LinkageName: &model.NameExpression{Kind: model.NameSymbol, Text: "NAME"}})
	}
	return []Source{f.Source}
}

// sameLocalProcedure has programs that each call their own procedure WORK.
func sameLocalProcedure(count int) []Source {
	var sources []Source
	for i := range count {
		f := newFile(fmt.Sprintf("PGM%d.rpgle", i))
		f.add(0, model.Declaration{Kind: model.DeclarationPrototype, Name: "RUNIT", Linkage: new(model.LinkageProcedure), LinkageName: &model.NameExpression{Kind: model.NameLiteral, Text: "WORK"}})
		f.add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: "WORK"})
		f.call(0, "RUNIT")
		sources = append(sources, f.Source)
	}
	return sources
}

// includesInProcedures has procedures that each include the first one of a
// chain of as many copybooks. All of these copybooks have a prototype whose
// external name is a constant of the procedure.
func includesInProcedures(count int) []Source {
	order := newFile("ORDER.rpgle")
	sources := []Source{order.Source}
	for i := range count {
		f := newFile(fmt.Sprintf("C%d.rpgleinc", i))
		if i < count-1 {
			f.include(fmt.Sprintf("C%d.rpgleinc", i+1))
		}
		f.add(0, model.Declaration{Kind: model.DeclarationPrototype, Name: fmt.Sprintf("CALL%d", i), Linkage: new(model.LinkageProgram), LinkageName: &model.NameExpression{Kind: model.NameSymbol, Text: "TARGET"}})
		sources = append(sources, f.Source)
	}
	for i := range count {
		name := fmt.Sprintf("PROC%d", i)
		procedure := order.procedure(name)
		order.textConstant(procedure, "TARGET", fmt.Sprintf("PGM%d", i))
		order.includeIn(procedure, "C0.rpgleinc")
		order.call(procedure, fmt.Sprintf("CALL%d", i))
	}
	return sources
}

// ownCopybooks returns a program with procedures that each include a copybook
// of their own, with the prototypes that names returns for this procedure. The
// calls are added by the caller.
func ownCopybooks(count int, names func(i int) []string) (order declaring, procedures []int, sources []Source) {
	order = newFile("ORDER.rpgle")
	sources = []Source{order.Source}
	for i := range count {
		f := newFile(fmt.Sprintf("OWN%d.rpgleinc", i))
		for _, name := range names(i) {
			f.programPrototype(name, fmt.Sprintf("PGM%d", i))
		}
		procedure := order.procedure(fmt.Sprintf("PROC%d", i))
		order.includeIn(procedure, f.Unit.Path)
		procedures, sources = append(procedures, procedure), append(sources, f.Source)
	}
	return order, procedures, sources
}

func (f declaring) includeIn(procedure int, path string) {
	f.Unit.References = append(f.Unit.References, model.Reference{Type: model.DependencyIncludes, PathPatterns: []string{path}, Owner: procedure, Scope: []string{f.Unit.Declarations[procedure-1].Name}})
}

// scopedPrototypes has procedures that all call the same name, which means
// another program in each of them.
func scopedPrototypes(count int) []Source {
	order, procedures, sources := ownCopybooks(count, func(int) []string { return []string{"DOWORK"} })
	for _, procedure := range procedures {
		order.call(procedure, "DOWORK")
	}
	return sources
}

// scopedShadowing has the same, but the file declares the name as well. A
// second name is only declared for the file.
func scopedShadowing(count int) []Source {
	order, procedures, sources := ownCopybooks(count, func(int) []string { return []string{"DOWORK"} })
	global := newFile("GLOBAL.rpgleinc")
	global.programPrototype("DOWORK", "GLOBAL")
	global.programPrototype("AUDIT", "GLOBAL")
	order.include("GLOBAL.rpgleinc")
	for _, procedure := range procedures {
		order.call(procedure, "DOWORK")
		order.call(procedure, "AUDIT")
	}
	return append(sources, global.Source)
}

// scopedSharedIncludes has procedures that include a common copybook besides
// their own. It includes ten others.
func scopedSharedIncludes(count int) []Source {
	order, procedures, sources := ownCopybooks(count, func(i int) []string { return []string{fmt.Sprintf("OWN%d", i)} })
	common := newFile("COMMON.rpgleinc")
	for i := range 10 {
		f := newFile(fmt.Sprintf("SHARED%d.rpgleinc", i))
		f.prototype(fmt.Sprintf("WORK%d", i))
		f.add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: fmt.Sprintf("WORK%d", (i+1)%10)})
		common.include(f.Unit.Path)
		sources = append(sources, f.Source)
	}
	for i, procedure := range procedures {
		order.includeIn(procedure, "COMMON.rpgleinc")
		order.call(procedure, fmt.Sprintf("OWN%d", i))
		for k := range 3 {
			order.call(procedure, fmt.Sprintf("WORK%d", (i+k)%10))
		}
	}
	return append(sources, common.Source)
}

// scopedMissingSymbols has calls of names that only another procedure
// includes: ten in each procedure.
func scopedMissingSymbols(count int) []Source {
	count = max(1, count/10)
	order, procedures, sources := ownCopybooks(count, func(i int) []string { return []string{fmt.Sprintf("OWN%d", i)} })
	for i, procedure := range procedures {
		for k := range 10 {
			order.call(procedure, fmt.Sprintf("OWN%d", (i+k+1)%count))
		}
	}
	return sources
}

func (f declaring) textConstant(owner int, name, text string) {
	number := f.variable(owner, name, model.VariableKindConstant)
	f.Unit.Declarations[number-1].Value = &model.NameExpression{Kind: model.NameLiteral, Text: text}
}

var callProjects = []struct {
	name  string
	count int
	build func(count int) []Source
}{
	{"Small", 1, smallCalls}, {"ManyCalls", 100000, manyCalls}, {"ManyPrograms", 10000, callingPrograms}, {"ManyExports", 10000, manyExports}, {"DeepIncludes", 10000, deepIncludes},
	{"MissingSymbols", 100000, missingSymbols}, {"SharedCopybook", 10000, sharedPrototypes}, {"AmbiguousCalls", 10000, ambiguousCalls},
	{"SameSymbolicExport", 8000, sameSymbolicExport}, {"SameLocalProcedure", 8000, sameLocalProcedure}, {"IncludesInProcedures", 2000, includesInProcedures},
	{"ScopedPrototypes", 2000, scopedPrototypes}, {"ScopedShadowing", 2000, scopedShadowing}, {"ScopedSharedIncludes", 2000, scopedSharedIncludes}, {"ScopedMissingSymbols", 10000, scopedMissingSymbols},
}

func builtEntities(t testing.TB, sources []Source) (*Result, *Entities) {
	files := resolvedFiles(t, sources)
	entities, err := BuildEntities(files)
	if err != nil {
		t.Fatal(err)
	}
	return files, entities
}

func BenchmarkCalls(b *testing.B) {
	for _, project := range callProjects {
		b.Run(project.name, func(b *testing.B) {
			files, entities := builtEntities(b, project.build(project.count))
			b.ReportAllocs()
			dependencies, diagnostics := 0, 0
			for b.Loop() {
				calls := ResolveCalls(files, entities, DefaultConfig())
				dependencies, diagnostics = len(calls.Dependencies), len(calls.Diagnostics)
			}
			b.ReportMetric(float64(dependencies), "calls")
			b.ReportMetric(float64(diagnostics), "problems")
		})
	}
}

// TestTimeOfCalls finds projects whose time grows faster than their size.
func TestTimeOfCalls(t *testing.T) {
	const factor = 8
	timeOf := func(files *Result, entities *Entities) time.Duration {
		start := time.Now()
		ResolveCalls(files, entities, DefaultConfig())
		return time.Since(start)
	}
	for _, project := range callProjects {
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
