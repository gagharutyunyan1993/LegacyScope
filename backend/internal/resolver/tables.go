package resolver

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// table is a table that the code names, with or without a schema.
type table struct {
	id      string
	name    string
	schema  *string  // nil if there is none
	matches []*table // tables that the name can mean, sorted by identifier
	outcome *outcome // of a reference to the table; nil if there was none yet
}

// tableIndex contains all tables of the project.
type tableIndex struct {
	byID map[string]*table
	all  []*table
}

func newTableIndex() *tableIndex { return &tableIndex{byID: map[string]*table{}} }

// add returns the table with the given literal name.
func (x *tableIndex) add(name *model.NameExpression) *table {
	id := model.TableID(name.Qualifier, name.Text)
	t := x.byID[id]
	if t == nil {
		t = &table{id: id, name: name.Text}
		if name.Qualifier != nil {
			t.schema = new(*name.Qualifier)
		}
		x.byID[id] = t
		x.all = append(x.all, t)
	}
	return t
}

// complete finds out what each name can mean when all tables are known. With a
// schema, this is one table. Without one, it is the table with exactly this
// name and all tables that have the name in a schema: the code does not say
// where the name leads to at run time.
func (x *tableIndex) complete() {
	slices.SortFunc(x.all, func(a, b *table) int { return cmp.Compare(a.id, b.id) })
	inSchemas := map[string][]*table{}
	for _, t := range x.all {
		if t.schema != nil {
			inSchemas[t.name] = append(inSchemas[t.name], t)
		}
	}
	for _, t := range x.all {
		t.matches = []*table{t}
		if t.schema == nil && len(inSchemas[t.name]) > 0 {
			t.matches = append(t.matches, inSchemas[t.name]...)
			slices.SortFunc(t.matches, func(a, b *table) int { return cmp.Compare(a.id, b.id) })
		}
	}
}

// entities returns the tables in the order of their identifiers.
func (x *tableIndex) entities() []model.DatabaseTable {
	var tables []model.DatabaseTable
	for _, t := range x.all {
		tables = append(tables, model.DatabaseTable{ID: t.id, Name: t.name, Schema: t.schema})
	}
	return tables
}

// meaning returns the outcome of a reference to the table.
func (t *table) meaning() *outcome {
	if t.outcome == nil {
		t.outcome = &outcome{resolution: model.ResolutionExact}
		for _, match := range t.matches {
			t.outcome.targets = append(t.outcome.targets, match.id)
		}
		if len(t.matches) > 1 {
			t.outcome.resolution = model.ResolutionAmbiguous
			t.outcome.problems = []problem{{model.DiagnosticAmbiguousReference,
				fmt.Sprintf("\"%s\" is written without a schema and matches %d tables. All of them are taken as used.", t.name, len(t.matches))}}
		}
	}
	return t.outcome
}

// fileName returns the literal name of a file that is given by a constant. The
// name is looked up where the file is declared.
func (r *databaseResolver) fileName(from *scope, symbol string) (*model.NameExpression, *problem) {
	first, _, isField := strings.Cut(symbol, ".")
	start := fmt.Sprintf("The name of a file is in \"%s\"", symbol)
	holder, _ := r.find(from, first)
	switch {
	case holder == nil:
		return nil, &problem{model.DiagnosticUnknownSymbol, fmt.Sprintf("%s, but \"%s\" is not declared.", start, first)}
	case isField || holder.Value == nil:
		return nil, &problem{model.DiagnosticDynamicFile, start + ". It is known only at run time."}
	}
	name := model.FileName(holder.Value.Text)
	if name == nil {
		return nil, &problem{model.DiagnosticUnsupportedSyntax, start + ", but the text of this constant is not a supported file name."}
	}
	return name, nil
}
