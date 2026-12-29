package rpgle

import (
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// addCalls adds a reference for every name in a statement that can be a call:
// a name before a parenthesis. It can also be an array, which only the
// resolver can tell, because the name may be declared in a copybook.
func (p *parser) addCalls(s scopedStatement) {
	if strings.EqualFold(s.Tokens[0].Lexeme, "ctl-opt") {
		return
	}
	for i, token := range s.Tokens {
		if token.Kind != lexer.TokenIdentifier || s.Tokens[i+1].Kind != lexer.TokenLParen || !canBeCalled(s.Tokens, i) {
			continue
		}
		p.refer(token, model.Reference{
			Type: model.DependencyCalls, TargetKind: model.TargetCallable, Scope: slices.Clone(s.Scope), Owner: s.Owner, IsDeclaration: s.isDeclaration, Location: s.Location,
			Name: model.NameExpression{Kind: model.NameLiteral, Text: normalize(token.Lexeme)},
		})
	}
}

// canBeCalled reports whether token i, a name before a parenthesis, is not a
// word of the language at this place and not a part of a qualified name.
func canBeCalled(tokens []lexer.Token, i int) bool {
	word := strings.ToLower(tokens[i].Lexeme)
	if i == 0 {
		return !operationCodes[word] // chain (id) CUSTOMERS;
	}
	previous := tokens[i-1]
	return previous.Kind != lexer.TokenDot &&
		!(i == 1 && previous.Kind == lexer.TokenMultiply) && // *in(5) = *on; after a missing semicolon
		!isOperatorWord(tokens, i, word)
}

// isOperatorWord reports whether token i, which is not the first one, connects
// two parts of an expression or of a loop header.
func isOperatorWord(tokens []lexer.Token, i int, word string) bool {
	afterOperand := i > 1 && isOperand(tokens[i-1])
	switch word {
	case "and", "or", "not":
		return true
	case "in":
		return afterOperand
	case "to", "downto", "by":
		return afterOperand && strings.EqualFold(tokens[0].Lexeme, "for")
	}
	return false
}
