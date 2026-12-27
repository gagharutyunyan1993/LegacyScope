package impact

import (
	"cmp"
	"slices"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// search goes against the direction of the dependencies, one level of distance
// after the other. The paths of a level are compared before the next level
// begins, so an entity keeps the best of all shortest paths, whatever the
// order is in which they are found.
type search struct {
	graph    *graph.Graph
	table    string         // of the target, if this is a column
	found    []reached      // by distance and, from the second level on, by path
	position map[string]int // in found, by entity
	changed  int            // number of entities at the beginning that are not affected, but changed
}

// reached is an entity with the last step of its path. The other steps are
// those of previous, so that paths are not copied during the search.
type reached struct {
	id         string
	distance   int
	previous   int    // position in found
	dependency string // from this entity to the previous one; empty if distance is 0
	rank       int    // order of the path among those of the same distance; equal for equal paths
}

func newSearch(g *graph.Graph, begin start) *search {
	s := &search{graph: g, table: begin.table, position: map[string]int{}, changed: len(begin.entities)}
	for _, id := range begin.entities {
		s.add(reached{id: id})
	}
	if begin.owner != "" {
		s.add(reached{id: begin.owner})
	}
	return s
}

func (s *search) add(r reached) {
	s.position[r.id] = len(s.found)
	s.found = append(s.found, r)
}

func (s *search) run() {
	for first := 0; first < len(s.found); {
		next := len(s.found)
		for i := first; i < next; i++ {
			for _, d := range s.dependenciesOn(i) {
				s.propose(next, reached{id: d.Source, distance: s.found[i].distance + 1, previous: i, dependency: d.ID})
			}
		}
		s.addOwners(next)
		s.rank(next)
		first = next
	}
}

// addOwners adds the owners of the procedures in the level that begins at the
// given position. The way from a procedure to its owner is no dependency, so
// both have the same path. The path of the procedure must therefore be known.
func (s *search) addOwners(level int) {
	for _, r := range s.found[level:] {
		if owner, ok := s.graph.Owner(r.id); ok {
			r.id = owner
			s.propose(level, r)
		}
	}
}

// dependenciesOn returns the dependencies that lead to an entity. For a target
// column, this includes those on the whole table that may involve the column.
func (s *search) dependenciesOn(position int) []model.Dependency {
	dependencies := s.graph.Incoming(s.found[position].id)
	if position == 0 && s.table != "" {
		for _, d := range s.graph.Incoming(s.table) {
			if d.AllColumns {
				dependencies = append(dependencies, d)
			}
		}
	}
	return dependencies
}

// propose offers a path to an entity of the level that begins at the given
// position. It is ignored if the entity has a better one.
func (s *search) propose(level int, r reached) {
	position, isKnown := s.position[r.id]
	switch {
	case !isKnown:
		s.add(r)
	case position >= level && s.compare(r, s.found[position]) < 0:
		s.found[position] = r
	}
}

// compare compares the paths of two entities of the same level. The rank of
// the previous entity stands for the whole path up to it.
func (s *search) compare(a, b reached) int {
	return cmp.Or(cmp.Compare(s.found[a.previous].rank, s.found[b.previous].rank), model.CompareDependencyIDs(a.dependency, b.dependency))
}

// rank sorts the level that begins at the given position by path.
func (s *search) rank(level int) {
	slices.SortFunc(s.found[level:], s.compare)
	for i := level; i < len(s.found); i++ {
		s.position[s.found[i].id] = i
		if i > level {
			s.found[i].rank = s.found[i-1].rank + min(1, s.compare(s.found[i], s.found[i-1]))
		}
	}
}

// path returns the dependencies from the target to an entity.
func (s *search) path(position int) []string {
	path := make([]string, s.found[position].distance)
	for i := len(path) - 1; i >= 0; i-- {
		path[i] = s.found[position].dependency
		position = s.found[position].previous
	}
	return path
}
