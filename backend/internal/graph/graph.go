package graph

import "legacyscope/internal/model"

// Input is the part of an analysis result that a graph is built from.
type Input struct {
	Files        []model.SourceFile
	Programs     []model.Program
	Procedures   []model.Procedure
	Variables    []model.Variable
	Tables       []model.DatabaseTable
	Columns      []model.DatabaseColumn
	Dependencies []model.Dependency
}

// Kind is the kind of an entity.
type Kind string

const (
	KindFile      Kind = "FILE"
	KindProgram   Kind = "PROGRAM"
	KindProcedure Kind = "PROCEDURE"
	KindVariable  Kind = "VARIABLE"
	KindTable     Kind = "TABLE"
	KindColumn    Kind = "COLUMN"
)

// Node is an entity in the graph.
type Node struct {
	ID       string
	Kind     Kind
	Role     model.SourceRole // empty if the role is unknown or the node is no file
	External bool             // a program or procedure that no analyzed file defines
}

// containsCode reports whether the node can be the source of dependencies.
func (n Node) containsCode() bool {
	switch n.Kind {
	case KindProgram, KindProcedure:
		return !n.External
	case KindFile:
		return n.Role == model.SourceRoleCopybook
	}
	return false
}

// Graph is a directed multigraph of all entities of a project and their
// dependencies. Create it with Build. It never changes, so several goroutines
// can use it at the same time.
type Graph struct {
	nodes     []Node             // sorted by identifier
	nodeIndex map[string]int     // by identifier
	edges     []model.Dependency // sorted by number
	edgeIndex map[string]int     // by identifier

	// The following fields contain positions in nodes and edges.
	outgoing groups // edges by source
	incoming groups // edges by target
	owners   []int  // owner of each node, or none
	members  groups // procedures and columns by owner
}

// Build returns the graph of a project. The order of the lists has no
// influence on it, and it shares no data with them. An error means that the
// input contradicts itself, which is a mistake of the caller.
func Build(input Input) (*Graph, error) {
	entities := collectEntities(input)
	nodeIndex, err := indexEntities(entities)
	if err != nil {
		return nil, err
	}
	paths, err := filePaths(entities)
	if err != nil {
		return nil, err
	}
	owners, err := findOwners(entities, nodeIndex)
	if err != nil {
		return nil, err
	}
	edges := sortDependencies(input.Dependencies)
	edgeIndex, err := indexDependencies(edges)
	if err != nil {
		return nil, err
	}
	nodes := make([]Node, len(entities))
	for i, e := range entities {
		nodes[i] = e.Node
	}
	if err := checkDependencies(edges, nodes, nodeIndex, paths); err != nil {
		return nil, err
	}
	g := &Graph{nodes: nodes, nodeIndex: nodeIndex, edges: edges, edgeIndex: edgeIndex, owners: owners}
	g.addGroups()
	return g, nil
}

// NodeCount returns the number of entities.
func (g *Graph) NodeCount() int { return len(g.nodes) }

// EdgeCount returns the number of dependencies.
func (g *Graph) EdgeCount() int { return len(g.edges) }

// Node returns the entity with the given identifier.
func (g *Graph) Node(id string) (Node, bool) {
	i, ok := g.nodeIndex[id]
	if !ok {
		return Node{}, false
	}
	return g.nodes[i], true
}

// Dependency returns the dependency with the given identifier.
func (g *Graph) Dependency(id string) (model.Dependency, bool) {
	i, ok := g.edgeIndex[id]
	if !ok {
		return model.Dependency{}, false
	}
	return g.edges[i], true
}
