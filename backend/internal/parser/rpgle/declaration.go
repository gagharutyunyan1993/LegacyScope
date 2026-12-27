package rpgle

import (
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// definition is the common part of all declarations: a name followed by
// keywords.
type definition struct {
	name       string        // as written; empty if there is none or it cannot be read
	attributes []lexer.Token // what follows the name, without the semicolon and an end keyword
	location   model.SourceLocation
	damaged    bool // reported; only the name may be used
	complete   bool // ends with its own end keyword, as in "dcl-pi *n end-pi;"
}

// nameRule says whether *n can stand in place of a name.
type nameRule bool

const (
	nameRequired nameRule = false
	nameOptional nameRule = true
)

// define reads the declaration at the start of s, whose name is token first,
// and returns the tokens of the statement after it. These exist only if the
// semicolon between them is missing. Problems are reported.
func (p *parser) define(s statement, first int, rule nameRule) (d definition, rest []lexer.Token) {
	d.damaged = s.Kind == statementInvalid
	isConstant := strings.EqualFold(s.Tokens[0].Lexeme, "dcl-c")
	tokens := s.Tokens
	if !d.damaged {
		end := declarationEnd(tokens, first, isConstant)
		tokens, rest = tokens[:end], tokens[end:]
	}
	d.location = p.locate(tokens)

	unnamed := false
	if first < len(tokens) {
		switch name := tokens[first]; {
		case name.Kind == lexer.TokenIdentifier && !isTorn(tokens, first):
			d.name = p.source.Name(name)
		case name.Kind == lexer.TokenSpecialValue:
			unnamed = bool(rule) && strings.EqualFold(name.Lexeme, "*n")
		}
		d.attributes = tokens[first+1:]
	}
	if n := len(d.attributes); n > 0 && d.attributes[n-1].Kind == lexer.TokenSemicolon {
		d.attributes = d.attributes[:n-1]
	}
	endKeyword := "" // members have none
	if first > 0 {
		endKeyword = "end-" + strings.ToLower(s.Tokens[0].Lexeme[len("dcl-"):])
	}
	for i, token := range d.attributes {
		if token.Kind == lexer.TokenKeyword && strings.EqualFold(token.Lexeme, endKeyword) {
			d.complete = true
			if i == len(d.attributes)-1 {
				d.attributes = d.attributes[:i]
			}
			break
		}
	}

	if d.damaged {
		return d, nil
	}
	problem := ""
	switch {
	case d.name == "" && !unnamed:
		problem = missingName
	case len(rest) > 0:
		problem = missingSemicolon
	case !isConstant && !areKeywords(d.attributes), isConstant && !isValue(d.attributes):
		problem = malformedDeclaration
	}
	if problem != "" {
		d.damaged = true
		p.report(model.DiagnosticSyntaxError, d.location, problem)
	}
	return d, rest
}

// declarationEnd returns the index of the first token that cannot belong to
// the declaration whose name is token name. Usually that is the end of the
// statement. If a semicolon is missing, the rest belongs to other statements.
func declarationEnd(tokens []lexer.Token, name int, isConstant bool) int {
	depth := 0
	for i := name + 1; i < len(tokens); i++ {
		switch tokens[i].Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			depth--
		case lexer.TokenMultiply:
			// After an operand the lexer reads "*inlr = *on;" as a multiplication.
			if depth == 0 && startsLine(tokens, i) && tokens[i+1].Kind == lexer.TokenIdentifier && isAssignment(tokens[i+2]) {
				return i
			}
		case lexer.TokenIdentifier, lexer.TokenSpecialValue, lexer.TokenBuiltin:
			if depth > 0 || !startsLine(tokens, i) {
				continue
			}
			if isConstant && startsAfterConstant(tokens, name, i) || !isConstant && startsAfterKeywords(tokens, i) {
				return i
			}
		}
	}
	return len(tokens)
}

// startsAfterKeywords reports whether token i, the first one of its line,
// starts another statement and is not a keyword of the declaration before it.
func startsAfterKeywords(tokens []lexer.Token, i int) bool {
	next := tokens[i+1] // at least the semicolon
	return !isDeclarationKeyword(tokens[i]) ||
		isAssignment(next) || isDataType(next) // a name that is also a keyword
}

// startsAfterConstant is the same for the declaration of a constant, whose
// name is followed by a value and not by keywords.
func startsAfterConstant(tokens []lexer.Token, name, i int) bool {
	if i > name+1 {
		return isOperand(tokens[i-1])
	}
	if tokens[i].Kind == lexer.TokenBuiltin {
		return false
	}
	word := strings.ToLower(tokens[i].Lexeme)
	return isAssignment(tokens[i+1]) || tokens[i+1].Kind == lexer.TokenLParen && word != "const" || operationCodes[word]
}

// startsLine reports whether token i is the first one of its line.
func startsLine(tokens []lexer.Token, i int) bool {
	return tokens[i].Start.Line > tokens[i-1].End.Line
}

// isTorn reports whether token i is only a part of a damaged name.
func isTorn(tokens []lexer.Token, i int) bool {
	return i+1 < len(tokens) && tokens[i+1].Start.Offset == tokens[i].End.Offset &&
		(tokens[i+1].Kind == lexer.TokenInvalid || tokens[i+1].Kind == lexer.TokenDot)
}

// isAssignment reports whether a token shows that the name before it is used
// and not declared.
func isAssignment(token lexer.Token) bool {
	switch token.Kind {
	case lexer.TokenEqual, lexer.TokenPlusAssign, lexer.TokenMinusAssign, lexer.TokenMultiplyAssign, lexer.TokenDivideAssign, lexer.TokenPowerAssign, lexer.TokenDot:
		return true
	}
	return false
}

// isOperand reports whether a token ends an operand of an expression.
func isOperand(token lexer.Token) bool {
	switch token.Kind {
	case lexer.TokenIdentifier, lexer.TokenNumber, lexer.TokenString, lexer.TokenSpecialValue, lexer.TokenBuiltin, lexer.TokenRParen:
		return true
	}
	return false
}

// areKeywords reports whether the tokens are keywords of declarations with or
// without parameters. Parameters are not checked. A data type can only be the
// first keyword.
func areKeywords(tokens []lexer.Token) bool {
	depth := 0
	for i, token := range tokens {
		switch {
		case token.Kind == lexer.TokenLParen:
			if depth == 0 && (i == 0 || tokens[i-1].Kind != lexer.TokenIdentifier) {
				return false
			}
			depth++
		case token.Kind == lexer.TokenRParen:
			depth--
		case depth > 0:
		case token.Kind != lexer.TokenIdentifier || !isDeclarationKeyword(token) || i > 0 && isDataType(token):
			return false
		}
	}
	return true
}

// isValue reports whether the tokens can be one value. Only operands without
// an operator between them are found.
func isValue(tokens []lexer.Token) bool {
	for i, token := range tokens {
		if token.Kind == lexer.TokenKeyword ||
			i > 0 && isOperand(tokens[i-1]) && isOperand(token) && token.Kind != lexer.TokenRParen {
			return false
		}
	}
	return true
}

// findKeyword looks for a keyword outside of parentheses. The parameters are
// nil if the keyword has no parentheses.
func findKeyword(attributes []lexer.Token, keyword string) (parameters []lexer.Token, found bool) {
	for i := 0; i < len(attributes); i++ {
		name := attributes[i]
		parameters = nil
		if i+1 < len(attributes) && attributes[i+1].Kind == lexer.TokenLParen {
			end := closingParenthesis(attributes, i+1)
			parameters = attributes[i+2 : end]
			i = end
		}
		if strings.EqualFold(name.Lexeme, keyword) {
			return parameters, true
		}
	}
	return nil, false
}

// closingParenthesis returns the index of the parenthesis that closes the one
// at index i, or the number of tokens if it is missing.
func closingParenthesis(tokens []lexer.Token, i int) int {
	depth := 0
	for ; i < len(tokens); i++ {
		switch tokens[i].Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return len(tokens)
}

func isDeclarationKeyword(token lexer.Token) bool {
	return declarationKeywords[strings.ToLower(token.Lexeme)] || isDataType(token)
}

// declarationKeywords are the keywords of definitions and procedures, without
// the data types.
var declarationKeywords = wordSet(`
	alias align alt altseq ascend based ccsid class const ctdata datfmt descend dft dim dtaara export ext extfld extfmt
	extname extpgm extproc fromfile import inz len like likeds likefile likerec noopt nullind occurs opdesc options overlay
	overload packeven perrcd pgminfo pos prefix procptr psds qualified reqproto rtnparm samepos serialize static template
	timfmt tofile value varying`)
