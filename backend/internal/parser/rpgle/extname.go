package rpgle

import (
	"slices"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// addExternalStructure adds a reference to the table that describes a data
// structure: dcl-ds row extname('LIB/FILE' : 'FORMAT' : *all); The declaration
// is the number of the structure, or 0 if it has none.
func (p *parser) addExternalStructure(d definition, declaration int) {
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
	if _, owner, _ := p.scope(); declaration == 0 && owner > 0 && p.declarations[owner-1].Kind == model.DeclarationVariable {
		declaration = owner // without a name, it is a part of the structure around it
	}
	p.referToTables(at, d.location, declaration, p.tableName(parameters))
}
