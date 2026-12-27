package impact

import (
	"errors"
	"fmt"
	"slices"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// start describes where the search begins.
type start struct {
	entities []string // the target and what is part of it; not affected, but changed
	owner    string   // only if the target is a procedure that has one
	table    string   // only if the target is a column
}

// startOf decides whether the target can be analyzed and where the search for
// it begins.
func startOf(g *graph.Graph, target string) (start, error) {
	if target == "" {
		return start{}, errors.New(`the target "" is empty`)
	}
	node, ok := g.Node(target)
	if !ok {
		return startOfMissingColumn(g, target)
	}
	owner, _ := g.Owner(target)
	switch node.Kind {
	case graph.KindProcedure:
		return start{entities: []string{target}, owner: owner}, nil
	case graph.KindColumn:
		return start{entities: []string{target}, table: owner}, nil
	case graph.KindTable:
		return start{entities: append([]string{target}, g.Columns(target)...)}, nil
	case graph.KindVariable:
		return start{}, fmt.Errorf("the target %q is a variable, but the uses of variables are not tracked", target)
	case graph.KindFile:
		switch node.Role {
		case model.SourceRoleCopybook:
		case model.SourceRoleProgramSource:
			return start{}, fmt.Errorf("the target %q is the source of a program; use the program instead", target)
		default:
			return start{}, fmt.Errorf("the target %q is a file with an unknown role; only copybooks can be analyzed", target)
		}
	}
	return start{entities: append([]string{target}, g.Procedures(target)...)}, nil
}

// startOfMissingColumn accepts a column that the code never names, if some
// code may use it nevertheless, for example through SELECT *.
func startOfMissingColumn(g *graph.Graph, target string) (start, error) {
	table, ok := model.TableOfColumn(target)
	if !ok {
		return start{}, fmt.Errorf("the target %q does not exist, and it is not a column of a table", target)
	}
	if node, _ := g.Node(table); node.Kind != graph.KindTable {
		return start{}, fmt.Errorf("the target %q does not exist, and neither does its table %q", target, table)
	}
	if !slices.ContainsFunc(g.Incoming(table), func(d model.Dependency) bool { return d.AllColumns }) {
		return start{}, fmt.Errorf("the target %q does not exist, and no code uses all columns of its table", target)
	}
	return start{entities: []string{target}, table: table}, nil
}
