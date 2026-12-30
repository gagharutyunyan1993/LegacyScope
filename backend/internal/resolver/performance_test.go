//go:build performance

package resolver

import (
	"testing"

	"legacyscope/internal/measure"
)

func TestPerformanceIncludes(t *testing.T) {
	const factor = 8
	resolve := func(sources []Source) func() {
		return func() {
			if _, err := ResolveIncludes(sources); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, project := range projects {
		measure.TimeGrowth(t, project.name, factor, resolve(project.build(5000)), resolve(project.build(5000*factor)))
	}
}

func TestPerformanceEntities(t *testing.T) {
	const factor = 8
	build := func(sources []Source) func() {
		files := resolvedFiles(t, sources)
		return func() { buildAndLookUp(t, files) }
	}
	for _, project := range entityProjects {
		measure.TimeGrowth(t, project.name, factor, build(project.build(project.count/2)), build(project.build(project.count/2*factor)))
	}
}

func TestPerformanceCalls(t *testing.T) {
	const factor = 8
	resolve := func(sources []Source) func() {
		files, entities := builtEntities(t, sources)
		return func() { ResolveCalls(files, entities, DefaultConfig()) }
	}
	for _, project := range callProjects {
		size := max(1, project.count/4)
		measure.TimeGrowth(t, project.name, factor, resolve(project.build(size)), resolve(project.build(size*factor)))
	}
}

func TestPerformanceDatabase(t *testing.T) {
	const factor = 8
	resolve := func(sources []Source) func() {
		files, entities := builtEntities(t, sources)
		return func() { ResolveDatabase(files, entities) }
	}
	for _, project := range databaseProjects {
		size := max(1, project.count/4)
		measure.TimeGrowth(t, project.name, factor, resolve(project.build(size)), resolve(project.build(size*factor)))
	}
}

func TestPerformanceResolve(t *testing.T) {
	const factor = 8
	resolve := func(sources []Source) func() {
		return func() {
			if _, err := Resolve(sources, DefaultConfig()); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, project := range resolvedProjects {
		size := max(1, project.count/4)
		measure.TimeGrowth(t, name, factor, resolve(project.build(size)), resolve(project.build(size*factor)))
	}
}

// This also contains the time of the parser, which finds the branches.
func TestPerformanceConditionalFiles(t *testing.T) {
	const factor = 8
	resolve := func(code string) func() {
		return func() {
			if _, err := Resolve(conditionalFile(code), DefaultConfig()); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, text := range conditionalFiles {
		measure.TimeGrowth(t, text.name, factor, resolve(text.build(2000)), resolve(text.build(2000*factor)))
	}
}

// ISSUE-124: no search may start again in every copybook of a chain.
func TestPerformanceConstantChains(t *testing.T) {
	const factor = 8
	for _, chain := range constantChains {
		small, large := chain.build(1000), chain.build(1000*factor)
		for _, stage := range stages {
			measure.TimeGrowth(t, chain.name+"/"+stage.name, factor, stage.prepare(t, small), stage.prepare(t, large))
		}
	}
}

// ISSUE-034, 044, 125, 126, 127 and 128: files, procedures and statements that share
// names or tables must not repeat the work for all of them.
func TestPerformanceWorkloads(t *testing.T) {
	for _, group := range growingWorkloads {
		for _, w := range group.workloads {
			measured := []string{group.stage}
			if w.name == group.control {
				measured = append(measured, "Resolve")
			}
			for _, stage := range measured {
				size := 2 * group.small
				measure.TimeGrowth(t, group.name+"/"+w.name+"/"+stage, group.factor, w.prepare(t, stage, size), w.prepare(t, stage, size*group.factor))
			}
		}
	}
}

func TestPerformanceFragments(t *testing.T) {
	const factor = 8
	resolve := func(sources []Source) func() {
		return func() {
			if _, err := Resolve(sources, DefaultConfig()); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, project := range fragmentProjects {
		size := project.count / 2
		measure.TimeGrowth(t, project.name, factor, resolve(project.build(size)), resolve(project.build(size*factor)))
	}
	parse := func(count int) func() {
		return func() { manyFields(count) }
	}
	measure.TimeGrowth(t, "parser", factor, parse(2500), parse(2500*factor))
}
