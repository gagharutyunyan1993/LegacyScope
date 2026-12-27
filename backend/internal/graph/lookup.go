package graph

import (
	"slices"

	"legacyscope/internal/model"
)

// none is the position of an entity that does not exist.
const none = -1

// groups divides positions into groups without a separate list for each one,
// because most entities of a project have no dependencies.
type groups struct {
	starts    []int // start of each group in positions, and the end of the last one
	positions []int
}

// newGroups puts every position i into the group keys[i], unless it is none.
// The positions in a group are ascending.
func newGroups(count int, keys []int) groups {
	starts := make([]int, count+1)
	for _, key := range keys {
		if key != none {
			starts[key+1]++
		}
	}
	for i := range count {
		starts[i+1] += starts[i]
	}
	positions := make([]int, starts[count])
	next := slices.Clone(starts)
	for i, key := range keys {
		if key != none {
			positions[next[key]] = i
			next[key]++
		}
	}
	return groups{starts, positions}
}

func (g groups) of(key int) []int {
	return g.positions[g.starts[key]:g.starts[key+1]]
}

// addGroups creates the indexes for the lookup of neighbors and members.
func (g *Graph) addGroups() {
	sources, targets := make([]int, len(g.edges)), make([]int, len(g.edges))
	for i, d := range g.edges {
		sources[i], targets[i] = g.nodeIndex[d.Source], g.nodeIndex[d.Target]
	}
	g.outgoing, g.incoming = newGroups(len(g.nodes), sources), newGroups(len(g.nodes), targets)

	owners := slices.Clone(g.owners)
	for i, node := range g.nodes {
		if node.Kind == KindVariable {
			owners[i] = none // so that all members of an entity have the same kind
		}
	}
	g.members = newGroups(len(g.nodes), owners)
}

// Outgoing returns the dependencies of the given entity on others, sorted by
// number. The list is empty if there are none or the entity does not exist.
func (g *Graph) Outgoing(id string) []model.Dependency {
	return g.edgesOf(g.outgoing, id)
}

// Incoming returns the dependencies of others on the given entity, sorted by
// number. The list is empty if there are none or the entity does not exist.
func (g *Graph) Incoming(id string) []model.Dependency {
	return g.edgesOf(g.incoming, id)
}

func (g *Graph) edgesOf(direction groups, id string) []model.Dependency {
	node, ok := g.nodeIndex[id]
	if !ok {
		return []model.Dependency{}
	}
	positions := direction.of(node)
	found := make([]model.Dependency, len(positions))
	for i, position := range positions {
		found[i] = g.edges[position]
	}
	return found
}

// Owner returns the entity that a procedure or variable belongs to, or the
// table of a column. Other entities have no owner.
func (g *Graph) Owner(id string) (string, bool) {
	node, ok := g.nodeIndex[id]
	if !ok || g.owners[node] == none {
		return "", false
	}
	return g.nodes[g.owners[node]].ID, true
}

// Procedures returns the procedures of a program or copybook, sorted by
// identifier. The list is empty if there are none.
func (g *Graph) Procedures(ownerID string) []string {
	if owner, _ := g.Node(ownerID); owner.Kind != KindProgram && owner.Role != model.SourceRoleCopybook {
		return []string{}
	}
	return g.membersOf(ownerID)
}

// Columns returns the known columns of a table, sorted by identifier. The list
// is empty if there are none.
func (g *Graph) Columns(tableID string) []string {
	if owner, _ := g.Node(tableID); owner.Kind != KindTable {
		return []string{}
	}
	return g.membersOf(tableID)
}

// membersOf returns the members of an existing entity. They all have the same
// kind: only tables have columns, and only programs and copybooks have
// procedures.
func (g *Graph) membersOf(id string) []string {
	positions := g.members.of(g.nodeIndex[id])
	found := make([]string, len(positions))
	for i, position := range positions {
		found[i] = g.nodes[position].ID
	}
	return found
}
