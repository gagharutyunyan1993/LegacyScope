package sql

import "legacyscope/internal/model"

const (
	reads      = model.DependencyReads
	writes     = model.DependencyWrites
	updates    = model.DependencyUpdates
	deletes    = model.DependencyDeletes
	references = model.DependencyReferences

	// unused is for expressions that cannot contain columns, such as the values
	// of INSERT. A name in them is a global variable.
	unused model.DependencyType = ""
)

// query reads a SELECT after its first word.
func (p *parser) query() {
	p.selectList()
	if p.accept("INTO") {
		p.list(p.hostVariable)
	}
	p.expect("FROM")
	p.from()
	if p.accept("WHERE") {
		p.expression(references)
	}
	if p.accept("GROUP") {
		p.expect("BY")
		p.expressions(references)
	}
	if p.accept("HAVING") {
		p.expression(references)
	}
	p.otherClauses()
	p.resolveColumns()
}

// list reads elements that are separated by commas.
func (p *parser) list(element func()) {
	for more := true; more; more = p.acceptSymbol(",") {
		element()
	}
}

func (p *parser) expressions(use model.DependencyType) {
	p.list(func() { p.expression(use) })
}

func (p *parser) selectList() {
	p.results = map[string]bool{}
	if !p.accept("ALL") {
		p.accept("DISTINCT")
	}
	p.list(func() {
		if p.allColumns() {
			return
		}
		p.expression(reads)
		switch last := p.tokens[p.next-1]; {
		case p.accept("AS"), p.peek().isName():
			p.results[p.name().text] = true
		case p.hasUnit && !p.additive:
			p.results[last.text] = true // A YEAR is no duration, but A AS YEAR
		}
	})
}

// allColumns reads "*", "TABLE.*" or "SCHEMA.TABLE.*". It returns false, and
// moves nowhere, if something else comes next.
func (p *parser) allColumns() bool {
	var parts [2]string
	count := 0
	for ; count < 2 && p.peekAt(2*count).isName() && p.peekAt(2*count+1).isSymbol("."); count++ {
		parts[count] = p.peekAt(2 * count).text
	}
	star := p.peekAt(2 * count)
	if !star.isSymbol("*") {
		return false
	}
	c := column{use: reads, table: parts[0], name: star}
	if count == 2 {
		c.schema, c.table = parts[0], parts[1]
	}
	p.columns = append(p.columns, c)
	p.skip(2*count + 1)
	return true
}

// from reads the tables of a query. Joins can stand in parentheses, and the
// conditions of nested joins can follow each other.
func (p *parser) from() {
	conditions := []int{0} // that are still to come, for each open parenthesis
	for more := true; more; {
		for p.peek().isSymbol("(") {
			if p.startsQuery(1) {
				p.unsupported(unsupportedQuery)
			}
			p.skip(1)
			conditions = append(conditions, 0)
		}
		p.table(reads)
		for after := true; after; {
			inner := len(conditions) - 1
			switch {
			case conditions[inner] > 0 && p.accept("ON"):
				conditions[inner]--
				p.expression(references)
			case conditions[inner] == 0 && inner > 0 && p.acceptSymbol(")"):
				conditions = conditions[:inner]
			default:
				after = false
			}
		}
		inner := len(conditions) - 1
		switch {
		case p.acceptSymbol(","), p.accept("CROSS", "JOIN"):
		case p.join():
			conditions[inner]++
		default:
			more = false
			if conditions[inner] > 0 || inner > 0 {
				if p.peek().isWord("USING") {
					p.unsupported(unsupportedTable)
				}
				p.damaged()
			}
		}
	}
}

// join reads the words of a join that needs a condition.
func (p *parser) join() bool {
	switch {
	case p.accept("JOIN"), p.accept("INNER", "JOIN"), p.accept("EXCEPTION", "JOIN"):
		return true
	}
	for _, side := range []string{"LEFT", "RIGHT", "FULL"} {
		if p.accept(side, "JOIN") || p.accept(side, "OUTER", "JOIN") || p.accept(side, "EXCEPTION", "JOIN") {
			return true
		}
	}
	return false
}

// table reads a table and its correlation name.
func (p *parser) table(use model.DependencyType) {
	p.addTable(use)
	switch next := p.peek(); {
	case next.isSymbol("(") && p.startsQuery(1):
		p.unsupported(unsupportedQuery)
	case next.isSymbol("("), next.isWord("FOR") && (p.peekAt(1).isWord("SYSTEM_TIME") || p.peekAt(1).isWord("BUSINESS_TIME")):
		p.unsupported(unsupportedTable) // a function, or a table at another time
	}
	if p.accept("AS") || p.peek().isName() && !p.peek().isOneOf(wordsAfterTable) {
		short := p.name()
		if p.peek().isSymbol("(") {
			p.unsupported(unsupportedTable) // it also renames the columns
		}
		p.tables[len(p.tables)-1].short = short.text
	}
}

// wordsAfterTable follow a table, so they are not its correlation name.
var wordsAfterTable = wordSet("CONNECT LEFT LIMIT MINUS NATURAL OFFSET OPTIMIZE OVERRIDING RIGHT SKIP START TABLESAMPLE USE WAIT")

// where reads the condition of UPDATE or DELETE.
func (p *parser) where() {
	if p.accept("WHERE") {
		if p.accept("CURRENT", "OF") {
			p.name()
		} else {
			p.expression(references)
		}
	}
	p.otherClauses()
}

// otherClauses reads what can follow the condition or the groups. The order
// is not checked.
func (p *parser) otherClauses() {
	for {
		switch {
		case p.accept("ORDER"):
			p.expect("BY")
			p.list(p.sortKey)
		case p.accept("OFFSET"):
			p.rowCount()
			p.acceptOneOf("ROWS", "ROW")
		case p.accept("FETCH"):
			if !p.acceptOneOf("FIRST", "NEXT") {
				p.damaged()
			}
			if !p.acceptOneOf("ROWS", "ROW") {
				p.rowCount()
				p.expectRows()
			}
			if !p.accept("WITH", "TIES") {
				p.expect("ONLY")
			}
		case p.accept("LIMIT"):
			p.rowCount()
		case p.accept("FOR", "UPDATE"):
			if p.accept("OF") {
				p.list(func() { p.column(references) })
			}
		case p.accept("OPTIMIZE", "FOR"):
			if !p.accept("ALL") {
				p.rowCount()
			}
			p.expectRows()
		case p.accept("WITH"):
			if !p.acceptOneOf("NC", "NONE", "UR", "CHG", "CS", "RS", "ALL", "RR") {
				p.damaged()
			}
			if !p.accept("KEEP", "LOCKS") {
				p.accept("USE", "AND", "KEEP", "EXCLUSIVE", "LOCKS")
			}
		case p.accept("FOR", "READ", "ONLY"), p.accept("FOR", "FETCH", "ONLY"),
			p.accept("SKIP", "LOCKED", "DATA"), p.accept("USE", "CURRENTLY", "COMMITTED"), p.accept("WAIT", "FOR", "OUTCOME"):
		default:
			return
		}
	}
}

func (p *parser) rowCount() {
	if p.peek().isWord("ROW") || p.peek().isWord("ROWS") {
		p.damaged()
	}
	p.expression(unused)
}

func (p *parser) expectRows() {
	if !p.acceptOneOf("ROWS", "ROW") {
		p.damaged()
	}
}

// sortKey reads an element of ORDER BY. A name that the select list gives to
// a result is not a column.
func (p *parser) sortKey() {
	first := len(p.columns)
	p.expression(references)
	kept := p.columns[:first]
	for _, c := range p.columns[first:] {
		if c.table != "" || !p.results[c.name.text] {
			kept = append(kept, c)
		}
	}
	p.columns = kept
	p.sortOrder()
}

func (p *parser) sortOrder() {
	p.acceptOneOf("ASC", "DESC")
	if p.accept("NULLS") && !p.acceptOneOf("FIRST", "LAST") {
		p.damaged()
	}
}

// insert reads INSERT after its first word. The columns of the query belong
// to its own tables, never to the table that is written.
func (p *parser) insert() {
	p.expect("INTO")
	p.addTable(writes)
	switch {
	case p.peek().isSymbol("(") && p.startsQuery(1):
		p.unsupported(unsupportedQuery)
	case p.acceptSymbol("("):
		p.list(func() { p.column(writes) })
		p.expectSymbol(")")
	default:
		p.addAllColumns(p.tables[0])
	}
	p.resolveColumns()
	if p.accept("OVERRIDING") {
		p.overriding()
	}
	switch {
	case p.accept("SELECT"):
		p.query()
		return
	case p.peek().isWord("WITH"), p.peek().isSymbol("("):
		p.unsupported(unsupportedQuery)
	case p.accept("DEFAULT", "VALUES"):
	case p.peek().isSymbol(":"), p.peek().kind == tokenNumber:
		p.rowCount()
		p.expect("ROWS")
		fallthrough
	default:
		p.expect("VALUES")
		p.expressions(unused)
	}
	p.otherClauses()
}

func (p *parser) overriding() {
	if !p.acceptOneOf("SYSTEM", "USER") {
		p.damaged()
	}
	p.expect("VALUE")
}

// update reads UPDATE after its first word.
func (p *parser) update() {
	p.table(updates)
	if p.accept("OVERRIDING") {
		p.overriding()
	}
	p.expect("SET")
	p.list(p.assignment)
	p.where()
	p.resolveColumns()
}

// assignment reads COLUMN = VALUE, (COLUMN, COLUMN) = (VALUE, VALUE) or
// ROW = VALUE.
func (p *parser) assignment() {
	switch {
	case p.acceptSymbol("("):
		p.list(func() { p.column(updates) })
		p.expectSymbol(")")
	case p.peek().isWord("ROW") && len(p.columns) == 0:
		p.skip(1)
		p.addAllColumns(p.tables[0])
	default:
		p.column(updates)
	}
	p.expectSymbol("=")
	p.expression(reads)
}

// delete reads DELETE after its first word.
func (p *parser) delete() {
	p.accept("FROM")
	p.table(deletes)
	p.where()
	p.resolveColumns()
}
