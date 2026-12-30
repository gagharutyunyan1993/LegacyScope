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
	mayBeCall  bool // constants only: see model.Declaration
}

// nameRule says what can stand at the start of a declaration.
type nameRule int

const (
	nameRequired   nameRule = iota
	nameOptional            // *n can stand in place of the name
	nameOfSubfield          // the same, and a predefined word such as *status can follow
)

// define reads the declaration at the start of s, whose name is token first,
// and returns the tokens of the statement after it. These exist only if the
// semicolon between them is missing. Problems are reported.
func (p *parser) define(s statement, first int, rule nameRule) (d definition, rest []lexer.Token) {
	d.damaged = s.Kind == statementInvalid
	isConstant := strings.EqualFold(s.Tokens[0].Lexeme, "dcl-c")
	tokens := s.Tokens
	if !d.damaged {
		end := declarationEnd(tokens, first, isConstant, rule)
		tokens, rest = tokens[:end], tokens[end:]
	}
	d.location = p.locate(tokens)

	unnamed := false
	if first < len(tokens) {
		isExpression := startsExpression(tokens, first)
		if isExpression && isConstant && !d.damaged {
			d.mayBeCall = hasValueInParentheses(tokens, first) && !startsAssignment(s.Tokens, first)
			isExpression = !d.mayBeCall
		}
		switch name := tokens[first]; {
		case name.Kind == lexer.TokenIdentifier && !isTorn(tokens, first) && !isExpression:
			d.name = name.Lexeme
		case name.Kind == lexer.TokenSpecialValue:
			unnamed = rule != nameRequired && strings.EqualFold(name.Lexeme, "*n")
		case name.Kind == lexer.TokenKeyword:
			d.complete = true // only the end of this declaration can stand here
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
	keywords := d.attributes
	if rule == nameOfSubfield {
		// The word stands in place of a data type, so none can follow.
		if n := predefinedWord(keywords, 0); n == len(keywords) || n > 0 && !isDataType(keywords[n]) {
			keywords = keywords[n:]
		}
	}
	problem := ""
	switch {
	case d.name == "" && !unnamed:
		problem = missingName
	case len(rest) > 0:
		problem = missingSemicolon
	case !isConstant && !areKeywords(keywords, keywordsAfter(s.Tokens[0])), isConstant && (isCall(tokens, first) || !isValue(d.attributes)):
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
func declarationEnd(tokens []lexer.Token, name int, isConstant bool, rule nameRule) int {
	keywords := keywordsAfter(tokens[0])
	depth := 0
	for i := name + 1; i < len(tokens); i++ {
		switch tokens[i].Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			depth--
		case lexer.TokenMultiply:
			// After an operand the lexer reads "*inlr = *on;" as a multiplication.
			if depth == 0 && startsLine(tokens, i) && startsAssignment(tokens, i) {
				return i
			}
		case lexer.TokenIdentifier, lexer.TokenSpecialValue, lexer.TokenBuiltin:
			if depth > 0 || !startsLine(tokens, i) || tokens[i-1].Kind == lexer.TokenDot ||
				rule == nameOfSubfield && i == name+1 && predefinedWord(tokens, i) > 0 {
				continue
			}
			if isConstant && startsAfterConstant(tokens, name, i) || !isConstant && startsAfterKeywords(tokens, i, keywords) {
				return i
			}
		}
	}
	return len(tokens)
}

// startsAfterKeywords reports whether token i, the first one of its line,
// starts another statement and is not a keyword of the declaration before it.
func startsAfterKeywords(tokens []lexer.Token, i int, keywords map[string]bool) bool {
	next := tokens[i+1] // at least the semicolon
	return !keywords[strings.ToLower(tokens[i].Lexeme)] ||
		isAssignment(next) || isDataType(next) || predefinedWord(tokens, i+1) > 0 // a name that is also a keyword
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

// startsExpression reports whether token i stands where the name of a
// declaration is expected, but is the start of a call or an assignment on the
// next line: the name is missing.
func startsExpression(tokens []lexer.Token, i int) bool {
	if i == 0 || !startsLine(tokens, i) {
		return false
	}
	for i++; i < len(tokens) && tokens[i].Kind == lexer.TokenInvalid; {
		i++
	}
	return i < len(tokens) && (tokens[i].Kind == lexer.TokenLParen || isAssignment(tokens[i]))
}

// hasValueInParentheses reports whether token i, the first one of its line, can
// be the name of a constant with a value such as (1). It can still be a call,
// but some things show that it is one, or another statement:
//
//   - a parenthesis directly after the name
//   - colons between several arguments
//   - a call inside, which would be lost
//   - an operation code instead of the name
func hasValueInParentheses(tokens []lexer.Token, i int) bool {
	value := tokens[i+1:]
	return value[0].Kind == lexer.TokenLParen && !isCall(tokens, i) && !operationCodes[strings.ToLower(tokens[i].Lexeme)] &&
		!hasLooseColon(value) && !containsCall(value)
}

// containsCall reports whether a value contains a name before a parenthesis.
// Built-in functions are no calls.
func containsCall(value []lexer.Token) bool {
	for i := range value {
		if value[i].Kind == lexer.TokenLParen && i > 1 && value[i-1].Kind == lexer.TokenIdentifier && canBeCalled(value, i-1) {
			return true
		}
	}
	return false
}

// hasLooseColon reports whether a value contains a colon that does not separate
// the arguments of a function in it.
func hasLooseColon(value []lexer.Token) bool {
	var inArguments []bool // for each open parenthesis
	for i, token := range value {
		switch token.Kind {
		case lexer.TokenLParen:
			inArguments = append(inArguments, hasArguments(value, i))
		case lexer.TokenRParen:
			inArguments = inArguments[:len(inArguments)-1]
		case lexer.TokenColon:
			if n := len(inArguments); n == 0 || !inArguments[n-1] {
				return true
			}
		}
	}
	return false
}

// isCall reports whether a parenthesis directly follows token i.
func isCall(tokens []lexer.Token, i int) bool {
	return i+1 < len(tokens) && tokens[i+1].Kind == lexer.TokenLParen && tokens[i+1].Start.Offset == tokens[i].End.Offset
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

// areKeywords reports whether the tokens are the given keywords with or without
// parameters. Parameters are not checked. A data type can only be the
// first keyword.
func areKeywords(tokens []lexer.Token, keywords map[string]bool) bool {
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
		case token.Kind != lexer.TokenIdentifier || !keywords[strings.ToLower(token.Lexeme)] || i > 0 && isDataType(token):
			return false
		}
	}
	return true
}

// isValue reports whether the tokens can be the value of a constant. Only
// operands without an operator between them, empty parentheses and colons
// outside of arguments are found.
func isValue(tokens []lexer.Token) bool {
	if hasLooseColon(tokens) {
		return false
	}
	for i, token := range tokens {
		switch {
		case token.Kind == lexer.TokenKeyword:
			return false
		case token.Kind == lexer.TokenRParen:
			if tokens[i-1].Kind == lexer.TokenLParen && !hasArguments(tokens, i-1) {
				return false
			}
		case i > 0 && isOperand(tokens[i-1]) && isOperand(token):
			return false
		}
	}
	return true
}

// hasArguments reports whether the parenthesis at index i starts a list of
// arguments, which can be empty, and not a value.
func hasArguments(tokens []lexer.Token, i int) bool {
	if i == 0 {
		return false
	}
	name := tokens[i-1]
	return name.Kind == lexer.TokenBuiltin || name.Kind == lexer.TokenIdentifier && !(i == 1 && strings.EqualFold(name.Lexeme, "const"))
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

// keywordsAfter returns the keywords that are allowed in the declaration that
// starts with the given token.
func keywordsAfter(first lexer.Token) map[string]bool {
	if first.Kind == lexer.TokenKeyword {
		switch strings.ToLower(first.Lexeme) {
		case "ctl-opt":
			return controlKeywords
		case "dcl-f":
			return fileKeywords
		}
	}
	return declarationKeywords
}

// controlKeywords are the keywords of ctl-opt.
var controlKeywords = wordSet(`
	actgrp alloc altseq alwnull alwupd assert aut bnddir ccsid ccsidcvt charcount charcounttypes copynest copyright cursym
	cvtopt datedit dateyy datfmt dclopt debug decedit decprec dftactgrp dftname enbpfrcol expropts extbinint fixnbr fltdiv
	formsalign ftrans genlvl indent intprec langid main nomain openopt optimize option pgminfo prfdta reqprexp srtseq
	stgmdl text thread timfmt truncnbr usrprf validate`)

// declarationKeywords are the keywords of definitions and procedures,
// including the data types.
var declarationKeywords = wordSet(`
	alias align alt altseq ascend based ccsid class const ctdata datfmt descend dft dim dtaara export ext extfld extfmt
	extname extpgm extproc fromfile import inz len like likeds likefile likerec noopt nullind occurs opdesc options overlay
	overload packeven perrcd pgminfo pos prefix procptr psds qualified reqproto rtnparm samepos serialize static template
	timfmt tofile value varying` + dataTypeNames)
