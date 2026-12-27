package lexer

import "strings"

// scanString reads a literal after a prefix of the given length. If it has no
// end, the rest of the line becomes an invalid token, except for a semicolon
// at the end of the line, which most likely ends the statement.
func (l *lexer) scanString(prefix int) {
	start := l.pos
	l.advance(prefix)
	if l.skipQuoted("+-") {
		l.emit(TokenString, start, l.pos)
		return
	}
	text := trimRight(strings.TrimSuffix(trimRight(l.rest()), ";"))
	l.advance(len(text))
	l.emit(TokenInvalid, start, l.pos)
	l.fail(ErrorUnterminatedString, start, l.pos)
}

// skipQuoted moves over text in quotes; the current character is the opening
// quote. Text can only continue on the next line after one of the characters
// in continuations. If there is no closing quote, skipQuoted returns false and
// moves nowhere.
func (l *lexer) skipQuoted(continuations string) bool {
	saved := l.cursor
	quote := l.source[l.pos.Offset]
	l.advance(1)
	for {
		rest := l.rest()
		if i := strings.IndexByte(rest, quote); i >= 0 {
			l.advance(i + 1)
			if rest = rest[i+1:]; rest == "" || rest[0] != quote {
				return true
			}
			l.advance(1) // a doubled quote stands for the character itself
			continue
		}
		rest = trimRight(rest)
		if rest == "" || strings.IndexByte(continuations, rest[len(rest)-1]) < 0 || !l.continueText() {
			l.cursor = saved
			return false
		}
	}
}

// numberLength returns the length of the numeric literal at the start of text.
// The decimal separator can be a point or, between two digits, a comma.
func numberLength(text string) int {
	i := digits(text, 0)
	if i < len(text) && (text[i] == '.' || text[i] == ',' && digits(text, i+1) > i+1) {
		i = digits(text, i+1)
	}
	if i < len(text) && (text[i] == 'e' || text[i] == 'E') {
		exponent := i + 1
		if exponent < len(text) && (text[exponent] == '+' || text[exponent] == '-') {
			exponent++
		}
		if end := digits(text, exponent); end > exponent {
			i = end
		}
	}
	return i
}

// digits returns the offset after the digits that start at the given offset.
func digits(text string, offset int) int {
	for offset < len(text) && isDigit(text[offset]) {
		offset++
	}
	return offset
}

// specialValueLength returns the length of the special value at the start of
// text. A date or time format can include its separator, as in *ymd&.
func specialValueLength(text string) int {
	length := 1 + identifierLength(text[1:])
	switch strings.ToLower(text[1:length]) {
	case "mdy", "dmy", "ymd", "jul", "longjul", "cymd", "cmdy", "cdmy", "hms":
		if length < len(text) && strings.IndexByte("/-.,:&", text[length]) >= 0 && strings.HasPrefix(trimLeft(text[length+1:]), ")") {
			length++
		}
	}
	return length
}
