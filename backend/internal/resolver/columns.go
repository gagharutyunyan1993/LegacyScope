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
	named []*table // as the code names them, sorted by identifier
	count int      // of all tables that the names can mean; 0 if this is not known yet
	first []*table // some of them, for the message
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
	outcomes map[columnOf]*columnOutcome
	ids      map[columnIn]string
	all      []model.DatabaseColumn
}

// columnIn is a column of a table that exists.
type columnIn struct {
	*table
	name string
}

// columnOutcome is what a reference to a column leads to. It contains no list of
// the columns: many statements can name the same tables besides one of their own,
// and then their lists would be nearly the same.
type columnOutcome struct {
	resolution model.Resolution
	problem    *problem // nil if there is only one table
}

func newColumnIndex() *columnIndex {
	return &columnIndex{lists: map[candidateList]*owners{}, owners: map[oneMore]*owners{}, outcomes: map[columnOf]*columnOutcome{}, ids: map[columnIn]string{}}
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
func (x *columnIndex) meaning(o *owners, name string) *columnOutcome {
	key := columnOf{o, name}
	found := x.outcomes[key]
	if found != nil {
		return found
	}
	if o.count == 0 {
		o.countTables()
	}
	found = &columnOutcome{resolution: model.ResolutionExact}
	if o.count > 1 {
		found.resolution = model.ResolutionAmbiguous
		found.problem = &problem{model.DiagnosticAmbiguousReference,
			fmt.Sprintf("Column \"%s\" can belong to %d tables: %s. All of them are taken as used.", name, o.count, listTables(o.first, o.count))}
	}
	x.outcomes[key] = found
	return found
}

// countTables finds out how many tables the names can mean, and which of them
// come first. It does not go through all of them.
func (o *owners) countTables() {
	// Two names can only mean the same table if one of them has no schema.
	withoutSchema := map[string]bool{}
	for _, t := range o.named {
		if t.schema == nil {
			withoutSchema[t.name] = true
		}
	}
	for _, t := range o.named {
		if t.schema == nil || !withoutSchema[t.name] {
			o.count += len(t.matches)
			o.first = append(o.first, t.matches[:min(mostListed, len(t.matches))]...)
		}
	}
	slices.SortFunc(o.first, byID)
	o.first = slices.Clone(o.first[:min(mostListed, len(o.first))])
}

// id returns the identifier of a column and creates the column if it is new.
func (x *columnIndex) id(t *table, name string) string {
	id, isKnown := x.ids[columnIn{t, name}]
	if !isKnown {
		id = model.ColumnID(t.schema, t.name, name)
		x.ids[columnIn{t, name}] = id
		x.all = append(x.all, model.DatabaseColumn{ID: id, Name: name, TableID: t.id})
	}
	return id
}

// matchesOf returns the tables that any of the given names can mean, without
// repetitions.
func matchesOf(named []*table) []*table {
	if len(named) == 1 {
		return named[0].matches
	}
	var tables []*table
	for _, t := range named {
		tables = append(tables, t.matches...)
	}
	slices.SortFunc(tables, byID)
	return slices.Compact(tables)
}

// mostListed is the number of tables that a message names.
const mostListed = 3

// listTables returns a text with the names of the first tables and the number of
// the others.
func listTables(first []*table, count int) string {
	var names []string
	for _, t := range first {
		names = append(names, strings.TrimPrefix(t.id, "table:"))
	}
	switch others := count - len(first); {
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
