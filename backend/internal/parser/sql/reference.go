package sql

import (
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// table is a table whose columns can be used in the current part of a
// statement.
type table struct {
	name      model.NameExpression
	short     string // correlation name; hides the name of the table
	reference int    // index of its reference
}

// column is a use of a column. Its table is only known after the end of the
// statement, because FROM comes after the select list.
type column struct {
	use    model.DependencyType
	schema string // "" if there is none
	table  string // "" if there is none
	name   token  // the symbol "*" stands for all columns
}

// refer adds a reference.
func (p *parser) refer(name token, r model.Reference) {
	r.Scope, r.Location = p.scope, p.location
	r.Name = model.NameExpression{Kind: model.NameLiteral, Text: strings.Clone(name.text), Qualifier: r.Name.Qualifier}
	if r.CandidateTables == nil {
		r.CandidateTables = []model.NameExpression{}
	}
	if r.PathPatterns == nil {
		r.PathPatterns = []string{}
	}
	p.references = append(p.references, Reference{Reference: r, Offset: name.offset})
}

// addTable reads the name of a table and adds a reference to it.
func (p *parser) addTable(use model.DependencyType) {
	name := p.name()
	var schema *string
	if p.acceptSymbol(".") || p.acceptSymbol("/") {
		text := strings.Clone(name.text)
		schema = &text
		name = p.namePart()
	}
	if p.peek().isSymbol(".") {
		p.unsupported(unsupportedTable) // on another system
	}
	p.refer(name, model.Reference{Type: use, TargetKind: model.TargetTable, Name: model.NameExpression{Qualifier: schema}})
	reference := len(p.references) - 1
	p.tables = append(p.tables, table{name: p.references[reference].Name, reference: reference})
}

// namePart reads a part of a name after a dot, where every word is allowed.
func (p *parser) namePart() token {
	name := p.peek()
	if name.kind != tokenWord && name.kind != tokenDelimited {
		p.damaged()
	}
	p.skip(1)
	return name
}

// addAllColumns notes that all columns of a table may be used.
func (p *parser) addAllColumns(t table) {
	p.references[t.reference].AllColumns = true
}

// qualifier is what can stand before a column. The zero value is a column
// without a qualifier.
type qualifier struct {
	schema, table string
	bare          bool // only tables that are written without a schema
}

// owners are the tables that a qualifier stands for.
type owners struct {
	tables     []table
	names      []model.NameExpression // without repetitions
	allColumns bool                   // all columns of the tables were noted
}

// resolveColumns finds the tables of the columns that were read so far, and
// then forgets the tables. All columns with the same candidates share one
// list, because otherwise its size would multiply with their number.
func (p *parser) resolveColumns() {
	type entry struct{ by, table qualifier }
	seen := map[entry]bool{}
	index := map[qualifier]*owners{}
	add := func(by qualifier, t table) {
		if index[by] == nil {
			index[by] = &owners{}
		}
		o := index[by]
		o.tables = append(o.tables, t)
		name := qualifier{table: t.name.Text}
		if t.name.Qualifier != nil {
			name.schema = *t.name.Qualifier
		}
		if !seen[entry{by, name}] {
			seen[entry{by, name}] = true
			o.names = append(o.names, t.name)
		}
	}
	for _, t := range p.tables {
		add(qualifier{}, t)
		switch {
		case t.short != "":
			add(qualifier{table: t.short}, t)
		case t.name.Qualifier != nil:
			add(qualifier{table: t.name.Text}, t)
			add(qualifier{schema: *t.name.Qualifier, table: t.name.Text}, t)
		default:
			add(qualifier{table: t.name.Text}, t)
			add(qualifier{table: t.name.Text, bare: true}, t)
		}
	}
	for _, c := range p.columns {
		o := index[qualifier{schema: c.schema, table: c.table}]
		if o == nil && c.schema != "" {
			// SALES.ORDERS.ID can belong to a table that is written as ORDERS.
			o = index[qualifier{table: c.table, bare: true}]
		}
		if o == nil {
			p.unsupported(unknownQualifier)
			return
		}
		if !c.name.isSymbol("*") {
			p.refer(c.name, model.Reference{Type: c.use, TargetKind: model.TargetColumn, CandidateTables: slices.Clip(o.names)})
			continue
		}
		if !o.allColumns {
			o.allColumns = true
			for _, t := range o.tables {
				p.addAllColumns(t)
			}
		}
	}
	p.tables, p.columns = nil, nil
}
