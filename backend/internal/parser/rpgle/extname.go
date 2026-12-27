package rpgle

import (
	"slices"

	"legacyscope/internal/lexer"
)

// addExternalStructure adds a reference to the table that describes a data
// structure: dcl-ds row extname('LIB/FILE' : 'FORMAT' : *all);
func (p *parser) addExternalStructure(d definition) {
	parameters, found := findKeyword(d.attributes, "extname")
	if !found {
		return
	}
	if end := slices.IndexFunc(parameters, func(t lexer.Token) bool { return t.Kind == lexer.TokenColon }); end >= 0 {
		parameters = parameters[:end]
	}
	at := d.attributes[0]
	if len(parameters) > 0 {
		at = parameters[0]
	}
	p.referToTables(at, d.location, p.tableName(parameters))
}
