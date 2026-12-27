package resolver

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// owners are the tables that can own a column. There is only one value for the
// same tables, however many lists name them: a statement can contain hundreds
// of aliases of one table.
type owners struct {
	named  []*table // as the code names them, sorted by identifier
	tables []*table // all that the names can mean, sorted in the same way; nil if this is not known yet
}

// candidateList identifies a list of candidate tables. Many columns share one
// list, so its content is read only once.
type candidateList struct {
	first *model.NameExpression
	count int
}

// oneMore leads from some tables to these tables and one more.
type oneMore struct {
	before *owners // nil if there is no other table
	table  *table
}

type columnOf struct {
	*owners
	name string
}

// columnIndex contains all columns of the project.
type columnIndex struct {
	lists    map[candidateList]*owners
	owners   map[oneMore]*owners
	outcomes map[columnOf]*outcome
	known    map[string]bool // identifiers
	all      []model.DatabaseColumn
}

func newColumnIndex() *columnIndex {
	return &columnIndex{lists: map[candidateList]*owners{}, owners: map[oneMore]*owners{}, outcomes: map[columnOf]*outcome{}, known: map[string]bool{}}
}

// readColumn finds the candidate tables of a reference to a column.
func (r *databaseResolver) readColumn(from *scope, reference *model.Reference) databaseUse {
	candidates := reference.CandidateTables
	key := candidateList{&candidates[0], len(candidates)}
	o := r.columns.lists[key]
	if o == nil {
		named := make([]*table, len(candidates))
		for i := range candidates {
			named[i] = r.tables.add(&candidates[i])
		}
		o = r.columns.ownersOf(named)
		r.columns.lists[key] = o
	}
	return databaseUse{Reference: reference, from: from, owners: o}
}

// ownersOf returns the only value for the given tables. Their order and
// repetitions do not matter. The list is changed.
//
// The tables are compared one after the other, and not by a text with all
// their names, which could be equal for different tables.
func (x *columnIndex) ownersOf(named []*table) *owners {
	slices.SortFunc(named, byID)
	named = slices.Compact(named)
	var o *owners
	for i, t := range named {
		key := oneMore{o, t}
		o = x.owners[key]
		if o == nil {
			o = &owners{named: named[:i+1]}
			x.owners[key] = o
		}
	}
	return o
}

// meaning returns the outcome of a reference to a column. Every table that
// the candidates can mean has the column: the code does not say which tables
// really do.
func (x *columnIndex) meaning(o *owners, name string) *outcome {
	key := columnOf{o, name}
	found := x.outcomes[key]
	if found != nil {
		return found
	}
	if o.tables == nil {
		o.tables = matchesOf(o.named)
	}
	found = &outcome{resolution: model.ResolutionExact}
	for _, t := range o.tables {
		id := model.ColumnID(t.schema, t.name, name)
		if !x.known[id] {
			x.known[id] = true
			x.all = append(x.all, model.DatabaseColumn{ID: id, Name: name, TableID: t.id})
		}
		found.targets = append(found.targets, id)
	}
	if len(o.tables) > 1 {
		found.resolution = model.ResolutionAmbiguous
		found.problems = []problem{{model.DiagnosticAmbiguousReference,
			fmt.Sprintf("Column \"%s\" can belong to %d tables: %s. All of them are taken as used.", name, len(o.tables), listTables(o.tables))}}
	}
	x.outcomes[key] = found
	return found
}

// matchesOf returns the tables that any of the given names can mean, without
// repetitions.
func matchesOf(named []*table) []*table {
	if len(named) == 1 {
		return named[0].matches
	}
	var tables []*table
	isKnown := map[*table]bool{}
	for _, t := range named {
		for _, match := range t.matches {
			if !isKnown[match] {
				isKnown[match] = true
				tables = append(tables, match)
			}
		}
	}
	slices.SortFunc(tables, byID)
	return tables
}

// listTables returns the names of the tables for a message, but not more than
// three of them.
func listTables(tables []*table) string {
	const most = 3
	var names []string
	for _, t := range tables[:min(most, len(tables))] {
		names = append(names, strings.TrimPrefix(t.id, "table:"))
	}
	switch others := len(tables) - most; {
	case others == 1:
		names = append(names, "1 other")
	case others > 1:
		names = append(names, fmt.Sprintf("%d others", others))
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// entities returns the columns in the order of their identifiers.
func (x *columnIndex) entities() []model.DatabaseColumn {
	slices.SortFunc(x.all, func(a, b model.DatabaseColumn) int { return cmp.Compare(a.ID, b.ID) })
	return x.all
}
