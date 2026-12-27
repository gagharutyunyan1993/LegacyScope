package graph

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// entity is a node with the data that is needed only to build the graph.
type entity struct {
	Node
	parent   *string // identifier of the entity that contains it, if there is one
	path     string  // only for files
	isParsed bool    // only for files
}

// containsCode reports whether the entity can be the source of dependencies.
func (e entity) containsCode() bool {
	switch e.Kind {
	case KindProgram, KindProcedure:
		return !e.External
	case KindFile:
		return e.isParsed && e.Role == model.SourceRoleCopybook
	}
	return false
}

// collectEntities returns all entities, sorted by identifier. Not even the
// choice between several errors may depend on the order of the input, so
// entities with the same identifier, which is an error, are sorted by kind.
func collectEntities(in Input) []entity {
	all := make([]entity, 0, len(in.Files)+len(in.Programs)+len(in.Procedures)+len(in.Variables)+len(in.Tables)+len(in.Columns))
	for _, f := range in.Files {
		node := Node{ID: f.ID, Kind: KindFile}
		if f.Role != nil {
			node.Role = *f.Role
		}
		isParsed := f.Status == model.SourceStatusParsed || f.Status == model.SourceStatusPartial
		all = append(all, entity{Node: node, path: f.Path, isParsed: isParsed})
	}
	for _, p := range in.Programs {
		all = append(all, entity{Node: Node{ID: p.ID, Kind: KindProgram, External: p.External}, parent: p.FileID})
	}
	for _, p := range in.Procedures {
		all = append(all, entity{Node: Node{ID: p.ID, Kind: KindProcedure, External: p.External}, parent: p.OwnerID})
	}
	for i := range in.Variables {
		all = append(all, entity{Node: Node{ID: in.Variables[i].ID, Kind: KindVariable}, parent: &in.Variables[i].OwnerID})
	}
	for _, t := range in.Tables {
		all = append(all, entity{Node: Node{ID: t.ID, Kind: KindTable}})
	}
	for i := range in.Columns {
		all = append(all, entity{Node: Node{ID: in.Columns[i].ID, Kind: KindColumn}, parent: &in.Columns[i].TableID})
	}
	slices.SortFunc(all, func(a, b entity) int {
		return cmp.Or(strings.Compare(a.ID, b.ID), strings.Compare(string(a.Kind), string(b.Kind)))
	})
	return all
}

// indexEntities returns the position of each entity by its identifier.
func indexEntities(entities []entity) (map[string]int, error) {
	index := make(map[string]int, len(entities))
	for i, e := range entities {
		if e.ID == "" {
			return nil, fmt.Errorf("%s with the empty identifier \"\"", e.Kind)
		}
		if _, isKnown := index[e.ID]; isKnown {
			return nil, fmt.Errorf("the identifier %q is used by two entities", e.ID)
		}
		index[e.ID] = i
	}
	return index, nil
}

// checkPaths checks that the path of the evidence can belong to one file only.
func checkPaths(entities []entity) error {
	paths := map[string]bool{}
	for _, e := range entities {
		if e.Kind != KindFile {
			continue
		}
		if e.path == "" || paths[e.path] {
			return fmt.Errorf("%s %q: the path %q is empty or used twice", e.Kind, e.ID, e.path)
		}
		paths[e.path] = true
	}
	return nil
}

// findParents returns the position of the parent of each entity, or none. This
// is its owner or, for a program, its file. It checks that the entities belong
// to each other in the way that docs/data-model.md describes.
func findParents(entities []entity, index map[string]int) ([]int, error) {
	parents := make([]int, len(entities))
	for i, e := range entities {
		parents[i] = none
		if e.parent == nil {
			if !e.External && e.Kind != KindFile && e.Kind != KindTable {
				return nil, fmt.Errorf("%s %q is not external, but belongs to no other entity", e.Kind, e.ID)
			}
			continue
		}
		parent, ok := index[*e.parent]
		switch {
		case e.External:
			return nil, fmt.Errorf("%s %q is external, but belongs to %q", e.Kind, e.ID, *e.parent)
		case !ok:
			return nil, fmt.Errorf("%s %q belongs to %q, which does not exist", e.Kind, e.ID, *e.parent)
		case !canContain(entities[parent], e.Kind):
			return nil, fmt.Errorf("%s %q cannot belong to %q", e.Kind, e.ID, *e.parent)
		}
		parents[i] = parent
	}
	return parents, checkNesting(entities, parents)
}

// canContain reports whether an entity of the given kind can belong to parent.
func canContain(parent entity, kind Kind) bool {
	switch kind {
	case KindProgram:
		return parent.isParsed && parent.Role == model.SourceRoleProgramSource
	case KindProcedure:
		return parent.containsCode() && parent.Kind != KindProcedure
	case KindColumn:
		return parent.Kind == KindTable
	}
	return parent.containsCode() || parent.Kind == KindVariable // a subfield
}

// checkNesting looks for variables that contain themselves. Only variables can
// contain entities of their own kind.
func checkNesting(entities []entity, parents []int) error {
	seenFrom := make([]int, len(entities)) // position of the first variable below it, plus 1
	for i := range entities {
		next := i
		for entities[next].Kind == KindVariable && seenFrom[next] == 0 {
			seenFrom[next] = i + 1
			next = parents[next]
		}
		if seenFrom[next] == i+1 {
			return fmt.Errorf("%s %q contains itself", entities[next].Kind, entities[next].ID)
		}
	}
	return nil
}
