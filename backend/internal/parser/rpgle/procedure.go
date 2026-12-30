package rpgle

import (
	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

func (p *parser) addProcedure(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameRequired)
	index := -1
	// A damaged procedure is still declared, because it owns the code inside.
	if d.name != "" {
		declaration := model.Declaration{Kind: model.DeclarationProcedure, Name: normalize(d.name), Location: d.location}
		if _, ok := findKeyword(d.attributes, "export"); ok {
			linkage := model.LinkageProcedure
			declaration.Linkage = &linkage
			declaration.LinkageName = &model.NameExpression{Kind: model.NameLiteral, Text: declaration.Name}
		}
		index = p.declare(declaration)
	}
	p.open(block{kind: blockProcedure, start: d.location, unknown: d.name == "", reported: d.damaged, procedure: index, name: d.name}, normalize(d.name))
	return rest
}

// addInterface starts the parameters of a procedure or, outside of procedures,
// of the program. The interface itself is not a declaration, but it can change
// the external name of its procedure.
func (p *parser) addInterface(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameOptional)
	if parameters, _ := findKeyword(d.attributes, "extproc"); parameters != nil && len(p.blocks) > 0 {
		// Apart from the declaration around the file, only a procedure can contain
		// an interface.
		if procedure := p.blocks[len(p.blocks)-1]; procedure.kind == blockProcedure && procedure.procedure >= 0 && p.declarations[procedure.procedure].Linkage != nil {
			declaration := &p.declarations[procedure.procedure]
			declaration.LinkageName = p.procedureName(parameters, procedure.name)
			if declaration.LinkageName == nil {
				declaration.Linkage = nil
				if !d.damaged {
					p.report(model.DiagnosticUnsupportedSyntax, d.location, unsupportedExternalName)
				}
			}
		}
	}
	if !d.complete {
		p.open(block{kind: blockInterface, start: d.location, reported: d.damaged}, "")
	}
	return rest
}
