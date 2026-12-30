package rpgle

import (
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// normalize returns the form in which names are compared. The result does not
// keep the text of the whole file in memory.
func normalize(name string) string {
	return strings.Clone(strings.ToUpper(name))
}

func (p *parser) declareVariable(d definition, kind model.VariableKind, dataType *string, value *model.NameExpression) {
	p.declare(model.Declaration{
		Kind: model.DeclarationVariable, Name: normalize(d.name), Location: d.location,
		VariableKind: &kind, DataType: dataType, Value: value, MayBeCall: d.mayBeCall,
	})
}

func (p *parser) addVariable(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameRequired)
	if !d.damaged {
		p.reportIndirectCalls(d.attributes, d.location)
		p.declareVariable(d, model.VariableKindVariable, p.dataType(d.attributes), nil)
	}
	return rest
}

func (p *parser) addConstant(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameRequired)
	if !d.damaged {
		p.reportIndirectCalls(d.attributes, d.location)
		p.declareVariable(d, model.VariableKindConstant, nil, p.constantName(d.attributes))
	}
	return rest
}

// constantName returns the value of a constant if it is a character literal,
// because only that can be used as a name. An empty text is kept: it is no
// name, but it is known, unlike the value of an expression.
func (p *parser) constantName(value []lexer.Token) *model.NameExpression {
	if parameters, ok := findKeyword(value, "const"); ok {
		value = parameters
	}
	if len(value) != 1 {
		return nil
	}
	return p.literalName(value[0])
}

// literalName returns the text of a character literal, which can be empty, or
// nil for another token.
func (p *parser) literalName(token lexer.Token) *model.NameExpression {
	prefix, text := p.source.Literal(token)
	if token.Kind != lexer.TokenString || prefix != "" {
		return nil
	}
	return &model.NameExpression{Kind: model.NameLiteral, Text: strings.Clone(text)}
}

func (p *parser) addDataStructure(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameOptional)
	_, likeDS := findKeyword(d.attributes, "likeds")
	_, likeRecord := findKeyword(d.attributes, "likerec")
	hasSubfields := !d.complete && !likeDS && !likeRecord
	b := block{
		kind: blockDataStructure, start: d.location, reported: d.damaged, depth: 1,
		unknown: d.damaged && d.name == "",
	}
	_, b.canNest = findKeyword(d.attributes, "qualified")
	isQualified := b.canNest || likeDS || likeRecord // the last two imply it
	if len(p.blocks) > 0 {
		if parent := &p.blocks[len(p.blocks)-1]; parent.skipping {
			if hasSubfields {
				parent.skipped++
			}
			return rest
		} else if parent.kind == blockDataStructure {
			b.depth = parent.depth + 1
			b.canNest, isQualified = true, true // a nested structure always is
		}
	}
	b.qualified = isQualified
	if isOutermost := len(p.blocks) == 0 || p.blocks[len(p.blocks)-1].isAround; isOutermost && p.nested == nil && !d.damaged {
		p.nested = new(d.location)
	}
	declaration := 0
	if !d.damaged && !slices.ContainsFunc(p.blocks, func(b block) bool { return b.kind == blockProcedure }) {
		p.structures = append(p.structures, model.Structure{Location: d.location, Depth: b.depth})
	}
	if b.depth > model.MaxNesting {
		b.skipping, b.unknown = true, true
		if !d.damaged {
			p.report(model.DiagnosticUnsupportedSyntax, d.location, model.NestedTooDeep)
		}
	} else if d.name != "" && (!d.damaged || hasSubfields) {
		// A damaged structure is still declared if it owns subfields.
		declaration = 1 + p.declare(model.Declaration{
			Kind: model.DeclarationVariable, Name: normalize(d.name), Location: d.location, Depth: b.depth,
			VariableKind: new(model.VariableKindDataStructure), Qualified: isQualified,
		})
	}
	if !d.damaged && !b.skipping {
		p.addExternalStructure(d, s.Tokens[1], declaration, b.depth)
	}
	if hasSubfields {
		p.open(b, normalize(d.name))
	}
	return rest
}

// addMember processes a subfield or a parameter inside the given block.
func (p *parser) addMember(s statement, inside blockKind) (rest []lexer.Token) {
	name := 0
	if s.Tokens[0].Kind == lexer.TokenKeyword {
		name = 1
		if inside == blockNone || inside == blockProcedure { // closeBefore has closed blocks of a wrong kind
			if s.Kind != statementInvalid {
				p.report(model.DiagnosticSyntaxError, s.Location, memberOutside)
			}
			return nil
		}
	}
	kind, rule := model.VariableKindParameter, nameOptional
	if inside == blockDataStructure {
		kind, rule = model.VariableKindSubfield, nameOfSubfield
	}
	d, rest := p.define(s, name, rule)
	if !d.damaged && !(len(p.blocks) > 0 && p.blocks[len(p.blocks)-1].skipping) {
		p.reportIndirectCalls(d.attributes, d.location)
	}
	if d.damaged || d.name == "" {
		return rest
	}
	p.declareVariable(d, kind, p.dataType(d.attributes), nil)
	return rest
}

// addEnumeration skips an enumeration. Its constants are not analyzed.
func (p *parser) addEnumeration(s statement) (rest []lexer.Token) {
	isDamaged := s.Kind == statementInvalid
	if !isDamaged {
		p.report(model.DiagnosticUnsupportedSyntax, s.Location, unsupportedEnumeration)
	}
	for _, token := range s.Tokens {
		if token.Kind == lexer.TokenKeyword && strings.EqualFold(token.Lexeme, "end-enum") {
			return nil
		}
	}
	p.open(block{kind: blockEnumeration, start: s.Location, reported: isDamaged}, "")
	return nil
}
