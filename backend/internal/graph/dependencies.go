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
func checkDependencies(dependencies []model.Dependency, entities []entity, index map[string]int, parents []int) error {
	for _, d := range dependencies {
		source, hasSource := index[d.Source]
		target, hasTarget := index[d.Target]
		var problem string
		switch {
		case !hasSource:
			problem = fmt.Sprintf("the source %q does not exist", d.Source)
		case !hasTarget:
			problem = fmt.Sprintf("the target %q does not exist", d.Target)
		case !entities[source].containsCode():
			problem = fmt.Sprintf("the source %q contains no code of the project", d.Source)
		case !canDependOn(d.Type, entities[target].Node):
			problem = fmt.Sprintf("the type %q is not possible for the target %q", d.Type, d.Target)
		case d.AllColumns && entities[target].Kind != KindTable:
			problem = fmt.Sprintf("the target %q is no table, so it cannot have allColumns", d.Target)
		case d.Resolution != model.ResolutionExact && d.Resolution != model.ResolutionAmbiguous:
			problem = fmt.Sprintf("the resolution %q is unknown", d.Resolution)
		case d.Evidence.File != pathOf(source, entities, parents):
			problem = fmt.Sprintf("the evidence is in %q, but the code of the source %q is in %q", d.Evidence.File, d.Source, pathOf(source, entities, parents))
		case d.Evidence.StartLine < 1 || d.Evidence.EndLine < d.Evidence.StartLine:
			problem = fmt.Sprintf("the evidence has the invalid lines %d to %d", d.Evidence.StartLine, d.Evidence.EndLine)
		default:
			continue
		}
		return fmt.Errorf("dependency %q: %s", d.ID, problem)
	}
	return nil
}

// pathOf returns the path of the file with the code of an entity. A procedure
// belongs to a copybook, which is a file, or to a program, which belongs to a
// file, so there are never more than two steps.
func pathOf(position int, entities []entity, parents []int) string {
	for entities[position].Kind != KindFile {
		position = parents[position]
	}
	return entities[position].path
}

// canDependOn reports whether the type is known and allows such a target. An
// included file is a copybook, even if it could not be parsed.
func canDependOn(t model.DependencyType, target Node) bool {
	switch t {
	case model.DependencyCalls:
		return target.Kind == KindProgram || target.Kind == KindProcedure
	case model.DependencyIncludes:
		return target.Role == model.SourceRoleCopybook
	case model.DependencyDeletes:
		return target.Kind == KindTable
	case model.DependencyReads, model.DependencyWrites, model.DependencyUpdates, model.DependencyReferences:
		return target.Kind == KindTable || target.Kind == KindColumn
	}
	return false
}
