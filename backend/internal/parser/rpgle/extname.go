package rpgle

import (
	"slices"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// addExternalStructure adds a reference to the table that describes a data
// structure: dcl-ds row extname('LIB/FILE' : 'FORMAT' : *all); Without extname,
// a structure with ext has the name of its table: dcl-ds CUSTOMERS ext; The
// token after dcl-ds is name. The declaration is the number of the structure,
// or 0 if it has none.
func (p *parser) addExternalStructure(d definition, name lexer.Token, declaration, depth int) {
	parameters, hasName := findKeyword(d.attributes, "extname")
	_, isExternal := findKeyword(d.attributes, "ext")
	var at lexer.Token
	var table *model.NameExpression // nil if it cannot be read
	switch {
	case hasName:
		if end := slices.IndexFunc(parameters, func(t lexer.Token) bool { return t.Kind == lexer.TokenColon }); end >= 0 {
			parameters = parameters[:end]
		}
		at = d.attributes[0]
		if len(parameters) > 0 {
			at = parameters[0]
		}
		table = p.tableName(parameters)
	case isExternal:
		at = name
		if d.name != "" {
			table = &model.NameExpression{Kind: model.NameLiteral, Text: normalize(d.name)}
		}
	default:
		return
	}
	if _, owner, _ := p.scope(); declaration == 0 && owner > 0 && p.declarations[owner-1].Kind == model.DeclarationVariable {
		declaration = owner // without a name, it is a part of the structure around it
	}
	p.referToTables(at, d.location, declaration, depth, table)
}
