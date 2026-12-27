package rpgle

import (
	"cmp"
	"strings"

	"legacyscope/internal/lexer"
)

const (
	missingSemicolon   = "The semicolon at the end of the statement is missing."
	missingParenthesis = "A closing parenthesis is missing."
	missingOpening     = "A closing parenthesis has no opening one."
)

var lexicalProblems = map[lexer.ErrorCode]string{
	lexer.ErrorUnexpectedCharacter: "The statement contains characters that are not allowed here.",
	lexer.ErrorUnterminatedString:  "A closing quote is missing.",
	lexer.ErrorUnterminatedComment: "An SQL comment has no end.",
	lexer.ErrorUnterminatedSQL:     missingSemicolon,
}

// lexicalProblem takes the lexical errors of the statement that ends at the
// given offset and describes the first one, or returns "". An error belongs to
// the statement in which it starts: its end can lie behind the statement. The
// missing end of an SQL statement is only named if there is nothing else,
// because it can be a consequence.
func (s *splitter) lexicalProblem(end int) string {
	problem, unterminated := "", ""
	for len(s.errors) > 0 && s.errors[0].Start.Offset < end {
		if code := s.errors[0].Code; code == lexer.ErrorUnterminatedSQL {
			unterminated = lexicalProblems[code]
		} else {
			problem = cmp.Or(problem, lexicalProblems[code])
		}
		s.errors = s.errors[1:]
	}
	return cmp.Or(problem, unterminated)
}

// statementEnd returns the index after the statement that starts at token
// first, and its structural problem, or "". A statement ends with its
// semicolon. If that is missing, it ends before the next token that can only
// belong to another statement.
func (s *splitter) statementEnd(first int) (end int, problem string) {
	depth := 0        // open parentheses
	previous := first // last token that is not a directive
	for i := first; ; i++ {
		token := s.tokens[i]
		if isDirective(token) {
			continue
		}
		if i > first && s.startsStatement(first, previous, i, depth) {
			if depth > 0 {
				problem = cmp.Or(problem, missingParenthesis)
			}
			return i, cmp.Or(problem, missingSemicolon)
		}
		previous = i
		switch token.Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			if depth == 0 {
				problem = missingOpening
			}
			depth--
		case lexer.TokenSemicolon:
			if depth > 0 {
				problem = cmp.Or(problem, missingParenthesis)
			}
			return i + 1, problem
		}
	}
}

// startsStatement reports whether token i cannot belong to the statement that
// starts at token first, contains depth open parentheses and has no semicolon
// yet. The last token before i that is not a directive is previous.
func (s *splitter) startsStatement(first, previous, i, depth int) bool {
	token := s.tokens[i]
	switch token.Kind {
	case lexer.TokenEOF, lexer.TokenSQLBlock, lexer.TokenFixedLine:
		return true
	}
	isNewLine := token.Start.Line > s.tokens[previous].End.Line
	if token.Kind == lexer.TokenKeyword {
		// On the same line, two keywords in a row are clear, and so is end-proc: it
		// is never a part of another statement, and nothing else ends a procedure.
		isClear := isNewLine || s.tokens[previous].Kind == lexer.TokenKeyword || strings.EqualFold(token.Lexeme, "end-proc")
		return isClear && !endsDeclaration(s.tokens[first], token)
	}
	if !isNewLine {
		return false
	}
	// Nobody knows what the lost end of a literal contained, so the next line is
	// taken as a new statement unless it clearly continues the damaged one.
	return isUnterminatedLiteral(s.tokens[previous]) && canStartStatement(token) && !(depth > 0 && s.closesParenthesis(i))
}

// endsDeclaration reports whether last is the end of the declaration that
// starts with first, as in "dcl-pi *n end-pi;". Procedures have no such form.
func endsDeclaration(first, last lexer.Token) bool {
	start, isStart := strings.CutPrefix(strings.ToLower(first.Lexeme), "dcl-")
	end, isEnd := strings.CutPrefix(strings.ToLower(last.Lexeme), "end-")
	return isStart && isEnd && start == end && start != "proc"
}

// isUnterminatedLiteral reports whether a token is a literal without an end.
// Other invalid tokens never contain a quote.
func isUnterminatedLiteral(token lexer.Token) bool {
	return token.Kind == lexer.TokenInvalid && strings.Contains(token.Lexeme, "'")
}

func canStartStatement(token lexer.Token) bool {
	switch token.Kind {
	case lexer.TokenIdentifier:
		return !strings.EqualFold(token.Lexeme, "and") && !strings.EqualFold(token.Lexeme, "or")
	case lexer.TokenSpecialValue, lexer.TokenBuiltin:
		return true
	}
	return false
}

// closesParenthesis reports whether the text from token i to the end of its
// statement closes a parenthesis that was opened before.
func (s *splitter) closesParenthesis(i int) bool {
	depth := 0
	for ; ; i++ {
		switch token := s.tokens[i]; token.Kind {
		case lexer.TokenLParen:
			depth++
		case lexer.TokenRParen:
			if depth == 0 {
				return true
			}
			depth--
		case lexer.TokenEOF, lexer.TokenSemicolon, lexer.TokenSQLBlock, lexer.TokenFixedLine, lexer.TokenKeyword:
			return false
		case lexer.TokenInvalid:
			if isUnterminatedLiteral(token) {
				return false
			}
		}
	}
}
