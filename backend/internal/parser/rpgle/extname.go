package rpgle

import (
	"slices"

	"legacyscope/internal/lexer"
)

// addExternalStructure adds a reference to the table that describes a data
// structure: dcl-ds row extname('LIB/FILE' : 'FORMAT' : *all);
func (p *parser) addExternalStructure(at lexer.Token, d definition) {
	parameters, found := findKeyword(d.attributes, "extname")
	if !found {
		return
	}
	if end := slices.IndexFunc(parameters, func(t lexer.Token) bool { return t.Kind == lexer.TokenColon }); end >= 0 {
		parameters = parameters[:end]
	}
	p.referToTables(at, d.location, p.tableName(parameters))
}
