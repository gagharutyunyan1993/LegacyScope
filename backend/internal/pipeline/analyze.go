package pipeline

import (
	"cmp"
	"fmt"

	"legacyscope/internal/graph"
	"legacyscope/internal/impact"
	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/resolver"
	"legacyscope/internal/version"
)

// Analyze analyzes the project in the directory root and returns the complete
// content of the report. The result belongs to the caller: it shares no data
// with the options or with other results, and it does not need the project any
// more. Several analyses can run at the same time.
//
// Problems in the analyzed code become diagnostics of the result. An error
// means that there is no meaningful result.
func Analyze(root string, options Options) (*model.AnalysisResult, error) {
	return analyze(root, options, languages())
}

func analyze(root string, options Options, languages []parser.Registration) (*model.AnalysisResult, error) {
	options = options.copy() // before the check, so that the checked values are used
	if err := checkInput(root, options); err != nil {
		return nil, fmt.Errorf("invalid input: %w", err)
	}
	registry, err := parser.NewRegistry(languages...)
	if err != nil {
		return nil, fmt.Errorf("cannot register the languages: %w", err)
	}
	sources, err := collectSources(root, registry, options.OnNotice)
	if err != nil {
		return nil, fmt.Errorf("cannot read the project: %w", err)
	}
	resolved, err := resolver.Resolve(sources, resolver.DefaultConfig())
	if err != nil {
		return nil, fmt.Errorf("cannot resolve the references: %w", err)
	}
	return finish(resolved, options)
}

// finish turns the resolved project into the result, which takes over the data
// of both arguments. The resolver has already sorted and numbered everything.
func finish(p *resolver.ResolvedProject, options Options) (*model.AnalysisResult, error) {
	// The graph is also built without a target, because it checks the project
	// for contradictions.
	g, err := graph.Build(graph.Input{
		Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables,
		Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies,
	})
	if err != nil {
		return nil, fmt.Errorf("cannot build the dependency graph: %w", err)
	}
	result := model.NewAnalysisResult(version.Schema, cmp.Or(options.AnalyzerVersion, version.Application))
	result.Project.Name = options.ProjectName
	result.Files, result.Programs, result.Procedures, result.Variables = p.Files, p.Programs, p.Procedures, p.Variables
	result.Tables, result.Columns, result.Dependencies, result.Diagnostics = p.Tables, p.Columns, p.Dependencies, p.Diagnostics
	if options.Target != nil {
		result.Impact, err = impact.Analyze(g, p.Diagnostics, *options.Target)
		if err != nil {
			return nil, fmt.Errorf("cannot analyze the impact: %w", err)
		}
	}
	return &result, nil
}
