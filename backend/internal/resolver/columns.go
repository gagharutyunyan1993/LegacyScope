package resolver

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// owners are the tables that can own some columns of a statement.
type owners struct {
	named  []*table // as the code names them
	tables []*table // all that the names can mean, sorted by identifier; nil if this is not known yet
}

// ownersKey identifies a list of candidate tables. Many columns share one
// list, so its content is read only once.
type ownersKey struct {
	first *model.NameExpression
	count int
}

type columnOf struct {
	*owners
	name string
}

// columnIndex contains all columns of the project.
type columnIndex struct {
	owners   map[ownersKey]*owners
	outcomes map[columnOf]*outcome
	known    map[string]bool // identifiers
	all      []model.DatabaseColumn
}

func newColumnIndex() *columnIndex {
	return &columnIndex{owners: map[ownersKey]*owners{}, outcomes: map[columnOf]*outcome{}, known: map[string]bool{}}
}

// readColumn finds the candidate tables of a reference to a column.
func (r *databaseResolver) readColumn(from *scope, reference *model.Reference) databaseUse {
	candidates := reference.CandidateTables
	key := ownersKey{&candidates[0], len(candidates)}
	o := r.columns.owners[key]
	if o == nil {
		o = &owners{}
		for i := range candidates {
			o.named = append(o.named, r.tables.add(&candidates[i]))
		}
		r.columns.owners[key] = o
	}
	return databaseUse{Reference: reference, from: from, owners: o}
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
	slices.SortFunc(tables, func(a, b *table) int { return cmp.Compare(a.id, b.id) })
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
