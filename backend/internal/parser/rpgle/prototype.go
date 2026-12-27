package rpgle

import (
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

func (p *parser) addPrototype(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameRequired)
	if !d.damaged {
		if _, ok := findKeyword(d.attributes, "overload"); ok {
			// It only lists other prototypes and has no parameters and no end-pr.
			p.report(model.DiagnosticUnsupportedSyntax, d.location, unsupportedOverload)
			return rest
		}
		linkage, name := p.external(d.attributes, d.name)
		if name != nil {
			p.declare(model.Declaration{
				Kind: model.DeclarationPrototype, Name: normalize(d.name), Location: d.location, Linkage: &linkage, LinkageName: name,
			})
		} else {
			p.report(model.DiagnosticUnsupportedSyntax, d.location, unsupportedExternalName)
		}
	}
	if !d.complete {
		// The parameters of a prototype are not variables.
		p.open(block{kind: blockPrototype, start: d.location, unknown: true, reported: d.damaged}, "")
	}
	return rest
}

// external returns what the keywords of a prototype or procedure interface say
// about the program or procedure that is called. Without a name in extpgm or
// extproc it is the upper-case form of the declared name. The result is nil if
// the name cannot be read.
func (p *parser) external(attributes []lexer.Token, declared string) (model.Linkage, *model.NameExpression) {
	if parameters, _ := findKeyword(attributes, "extpgm"); parameters != nil {
		return model.LinkageProgram, p.objectName(parameters)
	}
	if parameters, _ := findKeyword(attributes, "extproc"); parameters != nil {
		return model.LinkageProcedure, p.procedureName(parameters, declared)
	}
	linkage := model.LinkageProcedure
	if _, ok := findKeyword(attributes, "extpgm"); ok {
		linkage = model.LinkageProgram
	}
	return linkage, &model.NameExpression{Kind: model.NameLiteral, Text: normalize(declared)}
}

// objectName reads the name of a program or file. A literal can contain a
// library: 'BILLING/INVOICE'.
func (p *parser) objectName(parameter []lexer.Token) *model.NameExpression {
	name := p.externalName(parameter)
	if name == nil || name.Kind != model.NameLiteral {
		return name
	}
	if i := strings.LastIndexByte(name.Text, '/'); i >= 0 {
		library := strings.TrimSpace(name.Text[:i])
		name.Text = name.Text[i+1:]
		if library != "" && !strings.EqualFold(library, "*LIBL") {
			name.Qualifier = &library
		}
	}
	name.Text = strings.TrimSpace(name.Text) // names are often padded to 10 characters
	if name.Text == "" {
		return nil
	}
	return name
}

// procedureName reads the parameters of extproc: a name, which can follow a
// calling convention, or *DCLCASE. Java methods are not supported.
func (p *parser) procedureName(parameters []lexer.Token, declared string) *model.NameExpression {
	if len(parameters) > 1 && parameters[1].Kind == lexer.TokenColon && callingConventions[strings.ToLower(parameters[0].Lexeme)] {
		parameters = parameters[2:]
	}
	if len(parameters) == 1 && strings.EqualFold(parameters[0].Lexeme, "*dclcase") {
		return &model.NameExpression{Kind: model.NameLiteral, Text: strings.Clone(declared)}
	}
	return p.externalName(parameters)
}

var callingConventions = wordSet("*cl *cwiden *cnowiden")

// externalName reads a character literal or the name of a variable or
// constant, which can be a subfield: names.report. It returns nil for
// everything else.
func (p *parser) externalName(tokens []lexer.Token) *model.NameExpression {
	if len(tokens) == 1 && tokens[0].Kind == lexer.TokenString {
		return p.literalName(tokens[0])
	}
	var name strings.Builder
	for i, token := range tokens {
		if want := []lexer.TokenKind{lexer.TokenIdentifier, lexer.TokenDot}[i%2]; token.Kind != want {
			return nil
		}
		name.WriteString(p.source.Name(token))
	}
	if len(tokens)%2 == 0 {
		return nil
	}
	return &model.NameExpression{Kind: model.NameSymbol, Text: normalize(name.String())}
}
