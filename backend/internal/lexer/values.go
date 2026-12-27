package lexer

import "strings"

// Name returns the name that an identifier of this result stands for. The
// parts of a name that is split with "..." are joined; everything between them
// is left out. The case is kept. For other tokens, Name returns the lexeme.
func (r Result) Name(token Token) string {
	if name, isSplit := r.names[token.Start.Offset]; isSplit {
		return name
	}
	return token.Lexeme
}

// Literal returns the prefix of a literal in upper case, or "" if it has none,
// and the text between its quotes. Continued parts are joined and doubled
// quotes are replaced with single ones. The text is not interpreted: X'F1' has
// the text F1. For tokens that are not a TokenString, both results are empty.
func (r Result) Literal(token Token) (prefix, text string) {
	if token.Kind != TokenString {
		return "", ""
	}
	quote := strings.IndexByte(token.Lexeme, '\'')
	prefix = strings.ToUpper(token.Lexeme[:quote])
	// Hexadecimal, UCS-2 and graphic literals have no significant blanks, so
	// both signs mean the same in them.
	ignoreBlanks := prefix == "X" || prefix == "U" || prefix == "G"

	var value strings.Builder
	l := r.reader(token)
	l.advance(quote + 1)
	for {
		rest := l.rest()
		if i := strings.IndexByte(rest, '\''); i >= 0 {
			value.WriteString(rest[:i])
			l.advance(i + 1)
			if l.rest() == "" {
				return prefix, value.String()
			}
			value.WriteByte('\'') // the token goes on, so the quote is doubled
			l.advance(1)
			continue
		}
		rest = trimRight(rest)
		sign := len(rest) - 1
		value.WriteString(rest[:sign])
		l.continueText()
		if rest[sign] == '+' || ignoreBlanks {
			l.skipBlanks()
		}
	}
}

// reader returns a lexer at the start of a token. It reads the lines of the
// lexeme by the same rules as the lexer that created the token, so that both
// always agree on where a literal continues.
func (r Result) reader(token Token) *lexer {
	line, _, continued := strings.Cut(token.Lexeme, "\n")
	l := &lexer{source: token.Lexeme, format: r.Format}
	l.pos.Line = token.Start.Line
	l.end, l.next = len(line), -1
	if continued {
		l.next = len(line) + 1
	}
	if r.Format == FormatColumnLimited {
		l.end = columnOffset(line, 82-token.Start.Column) // column 81 of the source
	}
	return l
}
