package rpgle

import (
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// addCode keeps a statement that is not a declaration and returns the tokens
// after it. These exist only if the semicolon between them is missing. Then
// the statement is reported and left out.
func (p *parser) addCode(s statement) (rest []lexer.Token) {
	if s.Kind == statementInvalid {
		return nil
	}
	if end := codeEnd(s.Tokens); end < len(s.Tokens) {
		p.report(model.DiagnosticSyntaxError, p.locate(s.Tokens[:end]), missingSemicolon)
		return s.Tokens[end:]
	}
	p.reportIndirectCalls(s.Tokens, s.Location)
	p.keep(s)
	return nil
}

// operandForm says what can follow an operand of a statement.
type operandForm uint8

const (
	formExpression operandForm = iota // only an operator: x = a + b;
	formList                          // another operand: chain key FILE row;
	formNone                          // nothing, and there are no operands: endif;
)

// codeEnd returns the index of the first token that clearly belongs to
// another statement. It is always the first one of its line. Usually there is
// none, and the result is the number of tokens.
func codeEnd(tokens []lexer.Token) int {
	word := strings.ToLower(tokens[0].Lexeme)
	if word == "ctl-opt" {
		return declarationEnd(tokens, 0, false, nameRequired)
	}
	form, first := formExpression, 0 // first is the index of the first operand
	if (operationCodes[word] || tokens[0].Kind == lexer.TokenKeyword) && !isAssignment(tokens[1]) {
		first = 1
		if hasExtender(tokens) {
			first = 4
		}
		if codesWithoutOperands[word] {
			form = formNone
		} else if codesWithLists[word] {
			form = formList
		}
	}

	depth := 0
	for i := 1; i < len(tokens); i++ {
		switch tokens[i].Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			depth--
		case lexer.TokenIdentifier, lexer.TokenBuiltin, lexer.TokenSpecialValue, lexer.TokenMultiply:
			if depth > 0 || !startsLine(tokens, i) || i > first && !endsOperand(tokens, i-1) {
				continue
			}
			switch {
			case form == formNone:
				return i
			case i == first && !codesWithOptionalOperands[word]:
				// The statement needs an operand, so this is one.
			case form == formList && (startsOperation(tokens, i) || startsAssignment(tokens, i) || isEmptyCall(tokens, i)):
				return i
			case form == formExpression && i == first && startsOperation(tokens, i):
				return i
			case form == formExpression && i > first && startsAfterExpression(tokens, i):
				return i
			}
		}
	}
	return len(tokens)
}

// endsOperand reports whether token i ends an operand and is not a word such
// as "and", after which the expression goes on.
func endsOperand(tokens []lexer.Token, i int) bool {
	return isOperand(tokens[i]) && !(tokens[i].Kind == lexer.TokenIdentifier && isOperatorWord(tokens, i, strings.ToLower(tokens[i].Lexeme)))
}

// startsAfterExpression reports whether token i cannot continue the
// expression that ends before it.
func startsAfterExpression(tokens []lexer.Token, i int) bool {
	if tokens[i].Kind == lexer.TokenMultiply {
		return startsAssignment(tokens, i)
	}
	return !isOperatorWord(tokens, i, strings.ToLower(tokens[i].Lexeme))
}

// startsOperation reports whether token i is an operation code. Without
// anything after it, it is only taken as one if it can stand alone: "next" and
// "test" are also good names for data.
func startsOperation(tokens []lexer.Token, i int) bool {
	word := strings.ToLower(tokens[i].Lexeme)
	return operationCodes[word] &&
		(tokens[i+1].Kind != lexer.TokenSemicolon || codesWithoutOperands[word] || codesWithOptionalOperands[word])
}

// startsAssignment reports whether token i starts the target of an
// assignment: x = 1; or a(1).b += 1; or *inlr = *on;
func startsAssignment(tokens []lexer.Token, i int) bool {
	if tokens[i].Kind == lexer.TokenMultiply {
		// After an operand the lexer reads the asterisk as a multiplication.
		if name := strings.ToLower(tokens[i+1].Lexeme); tokens[i+1].Start != tokens[i].End || !strings.HasPrefix(name, "in") || len(name) != 2 && len(name) != 4 {
			return false
		}
		i++
	}
	i++
	for {
		switch {
		case tokens[i].Kind == lexer.TokenLParen:
			i = closingParenthesis(tokens, i) + 1
		case tokens[i].Kind == lexer.TokenDot && tokens[i+1].Kind == lexer.TokenIdentifier:
			i += 2
		default:
			return isAssignment(tokens[i])
		}
	}
}

// isEmptyCall reports whether token i starts a call without arguments. Its
// result cannot be the operand of an operation that stores something there.
func isEmptyCall(tokens []lexer.Token, i int) bool {
	return tokens[i].Kind == lexer.TokenIdentifier && tokens[i+1].Kind == lexer.TokenLParen && tokens[i+2].Kind == lexer.TokenRParen
}

// hasExtender reports whether an operation code is followed by its extender,
// as in "read(e) FILE;".
func hasExtender(tokens []lexer.Token) bool {
	return tokens[1].Kind == lexer.TokenLParen && tokens[1].Start == tokens[0].End &&
		tokens[3].Kind == lexer.TokenRParen && strings.Trim(strings.ToLower(tokens[2].Lexeme), "acdehkmnprtz") == ""
}

var (
	codesWithoutOperands = wordSet(`else enddo endfor endif endmon endsl iter leave leavesr monitor other`)

	codesWithOptionalOperands = wordSet(`commit dump endsr except on-error on-exit return rolbk select`)

	// codesWithLists are followed by operands without operators between them.
	codesWithLists = wordSet(`
		acq begsr chain clear close commit data-gen data-into dealloc delete dsply dump endsr except exfmt exsr feod force in
		next on-error on-excp on-exit open out post read readc reade readp readpe rel reset rolbk setgt setll snd-msg sorta
		test unlock update write xml-into xml-sax`)
)
