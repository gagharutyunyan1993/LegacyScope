package graph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// sortDependencies returns a copy of the dependencies, sorted by number. The
// numbers are compared as texts, because they can have any size.
func sortDependencies(dependencies []model.Dependency) []model.Dependency {
	sorted := slices.Clone(dependencies)
	slices.SortFunc(sorted, func(a, b model.Dependency) int {
		return cmp.Or(cmp.Compare(len(a.ID), len(b.ID)), strings.Compare(a.ID, b.ID))
	})
	return sorted
}

// indexDependencies returns the position of each dependency by its identifier.
func indexDependencies(dependencies []model.Dependency) (map[string]int, error) {
	index := make(map[string]int, len(dependencies))
	for i, d := range dependencies {
		if !isDependencyID(d.ID) {
			return nil, fmt.Errorf("the identifier %q of a dependency is not \"dep:\" with a positive number", d.ID)
		}
		if _, isKnown := index[d.ID]; isKnown {
			return nil, fmt.Errorf("the identifier %q is used by two dependencies", d.ID)
		}
		index[d.ID] = i
	}
	return index, nil
}

func isDependencyID(id string) bool {
	number, ok := strings.CutPrefix(id, "dep:")
	return ok && number != "" && number[0] != '0' && strings.Trim(number, "0123456789") == ""
}

// checkDependencies checks everything but the identifiers of the dependencies.
// The paths are those of all files.
func checkDependencies(dependencies []model.Dependency, nodes []Node, index map[string]int, paths map[string]bool) error {
	for _, d := range dependencies {
		source, hasSource := index[d.Source]
		target, hasTarget := index[d.Target]
		var problem string
		switch {
		case !hasSource:
			problem = fmt.Sprintf("the source %q does not exist", d.Source)
		case !hasTarget:
			problem = fmt.Sprintf("the target %q does not exist", d.Target)
		case !nodes[source].containsCode():
			problem = fmt.Sprintf("the source %q contains no code of the project", d.Source)
		case !canDependOn(d.Type, nodes[target].Kind):
			problem = fmt.Sprintf("the type %q is not possible for the target %q", d.Type, d.Target)
		case d.AllColumns && nodes[target].Kind != KindTable:
			problem = fmt.Sprintf("the target %q is no table, so it cannot have allColumns", d.Target)
		case d.Resolution != model.ResolutionExact && d.Resolution != model.ResolutionAmbiguous:
			problem = fmt.Sprintf("the resolution %q is unknown", d.Resolution)
		case !paths[d.Evidence.File]:
			problem = fmt.Sprintf("the file %q of the evidence does not exist", d.Evidence.File)
		case d.Evidence.StartLine < 1 || d.Evidence.EndLine < d.Evidence.StartLine:
			problem = fmt.Sprintf("the evidence has the invalid lines %d to %d", d.Evidence.StartLine, d.Evidence.EndLine)
		default:
			continue
		}
		return fmt.Errorf("dependency %q: %s", d.ID, problem)
	}
	return nil
}

// canDependOn reports whether the type is known and allows such a target.
func canDependOn(t model.DependencyType, target Kind) bool {
	switch t {
	case model.DependencyCalls:
		return target == KindProgram || target == KindProcedure
	case model.DependencyIncludes:
		return target == KindFile
	case model.DependencyDeletes:
		return target == KindTable
	case model.DependencyReads, model.DependencyWrites, model.DependencyUpdates, model.DependencyReferences:
		return target == KindTable || target == KindColumn
	}
	return false
}
