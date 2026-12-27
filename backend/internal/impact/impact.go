package impact

import (
	"cmp"
	"slices"
	"strings"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// Analyze returns all entities that depend on the target, directly or through
// others, each with the shortest chain of dependencies that proves it. The
// diagnostics are those of the whole project. They only decide whether the
// result is complete.
//
// An error means that the target does not exist or cannot be analyzed.
func Analyze(g *graph.Graph, diagnostics []model.Diagnostic, target string) (*model.ImpactResult, error) {
	begin, err := startOf(g, target)
	if err != nil {
		return nil, err
	}
	s := newSearch(g, begin)
	s.run()
	isComplete := !slices.ContainsFunc(diagnostics, func(d model.Diagnostic) bool { return d.MayHideDependencies })
	return new(model.NewImpactResult(target, isComplete, s.items())), nil
}

// items returns the affected entities in the order of the report.
func (s *search) items() []model.ImpactItem {
	items := make([]model.ImpactItem, 0, len(s.found)-s.changed)
	for i := s.changed; i < len(s.found); i++ {
		path := s.path(i)
		items = append(items, model.NewImpactItem(s.found[i].id, len(path), path))
	}
	slices.SortFunc(items, func(a, b model.ImpactItem) int {
		return cmp.Or(cmp.Compare(a.Distance, b.Distance), strings.Compare(a.EntityID, b.EntityID))
	})
	return items
}
