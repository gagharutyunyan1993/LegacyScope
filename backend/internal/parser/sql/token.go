package sql

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"legacyscope/internal/lexer"
)

// tokenKind is the category of an SQL token.
type tokenKind uint8

const (
	tokenEnd       tokenKind = iota
	tokenInvalid             // damaged text; only tokenEnd follows
	tokenWord                // name or keyword, in upper case
	tokenDelimited           // name in double quotes, without them
	tokenString              // literal; its text is not needed
	tokenNumber
	tokenSymbol // operator or punctuation mark
)

type token struct {
	kind   tokenKind
	text   string
	offset int // of the first character, in bytes
}

// tokenize splits an SQL statement into tokens and leaves out comments. The
// last token is always tokenEnd. Literals and comments end at the same places
// as in the lexer, which has already found the end of the statement.
func tokenize(text string) []token {
	tokens := make([]token, 0, len(text)/5+2)
	for offset := 0; ; {
		offset += skipNoise(text[offset:])
		if offset == len(text) {
			break
		}
		t, length := nextToken(text[offset:])
		t.offset = offset
		tokens = append(tokens, t)
		if t.kind == tokenInvalid {
			break
		}
		offset += length
	}
	return append(tokens, token{kind: tokenEnd, offset: len(text)})
}

// skipNoise returns the length of the blanks and comments at the start of
// text. A comment without an end is not skipped.
func skipNoise(text string) int {
	offset := 0
	for {
		offset = len(text) - len(strings.TrimLeftFunc(text[offset:], unicode.IsSpace))
		rest := text[offset:]
		switch {
		case strings.HasPrefix(rest, "--"), strings.HasPrefix(rest, "//"):
			offset += lineLength(rest)
		case strings.HasPrefix(rest, "/*"):
			length := commentLength(rest)
			if length == 0 {
				return offset
			}
			offset += length
		default:
			return offset
		}
	}
}

// lineLength returns the length of the first line of text without its end.
func lineLength(text string) int {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return i
	}
	return len(text)
}

// commentLength returns the length of the comment at the start of text, which
// can contain other comments. It is 0 if the comment has no end.
func commentLength(text string) int {
	depth := 0
	for i := 0; i+1 < len(text); i++ {
		switch text[i : i+2] {
		case "/*":
			depth++
			i++
		case "*/":
			depth--
			i++
			if depth == 0 {
				return i + 1
			}
		}
	}
	return 0
}

// nextToken reads the token at the start of text, which is not empty.
func nextToken(text string) (t token, length int) {
	if length := lexer.NameLength(text); length > 0 {
		return token{kind: tokenWord, text: strings.ToUpper(text[:length])}, length
	}
	if strings.HasPrefix(text, "/*") {
		return token{kind: tokenInvalid}, 0
	}
	switch text[0] {
	case '\'':
		if length := literalLength(text); length > 0 {
			return token{kind: tokenString}, length
		}
		return token{kind: tokenInvalid}, 0
	case '"':
		length := 1 + quoteEnd(text[1:], '"')
		if length <= len(`""`) {
			return token{kind: tokenInvalid}, 0
		}
		return token{kind: tokenDelimited, text: strings.ReplaceAll(text[1:length-1], `""`, `"`)}, length
	}
	if length := numberLength(text); length > 0 {
		return token{kind: tokenNumber, text: strings.ToUpper(text[:length])}, length
	}
	if length := symbolLength(text); length > 0 {
		return token{kind: tokenSymbol, text: text[:length]}, length
	}
	return token{kind: tokenInvalid}, 0
}

// quoteEnd returns the offset after the first single occurrence of a quote in
// the first line of text. A doubled quote stands for the quote itself. The
// result is 0 if there is none. Nothing after the quote is read, because a line
// can contain any number of quotes.
func quoteEnd(text string, quote byte) int {
	for i := 0; i < len(text) && text[i] != '\n'; i++ {
		if text[i] == quote {
			if i+1 == len(text) || text[i+1] != quote {
				return i + 1
			}
			i++
		}
	}
	return 0
}

// literalLength returns the length of the literal at the start of text, or 0
// if it has no end. A literal continues on the next line after "+". Blank lines
// and comments with "//" can stand between its parts.
func literalLength(text string) int {
	start := 1 // of the part of the literal on the current line
	for {
		if end := quoteEnd(text[start:], '\''); end > 0 {
			return start + end
		}
		line := text[start:][:lineLength(text[start:])]
		if !strings.HasSuffix(strings.TrimRightFunc(line, unicode.IsSpace), "+") {
			return 0
		}
		for blank := true; blank; {
			start += len(line) + 1
			if start >= len(text) {
				return 0
			}
			line = text[start:][:lineLength(text[start:])]
			code := strings.TrimSpace(line)
			blank = code == "" || strings.HasPrefix(code, "//")
		}
	}
}

// numberLength returns the length of the number at the start of text, or 0. A
// comma always separates two numbers.
func numberLength(text string) int {
	digits := func(offset int) int {
		for offset < len(text) && text[offset] >= '0' && text[offset] <= '9' {
			offset++
		}
		return offset
	}
	end := digits(0)
	if end < len(text) && text[end] == '.' && (end > 0 || digits(1) > 1) {
		end = digits(end + 1)
	}
	if end > 0 && end < len(text) && (text[end] == 'e' || text[end] == 'E') {
		exponent := end + 1
		if exponent < len(text) && (text[exponent] == '+' || text[exponent] == '-') {
			exponent++
		}
		if digits(exponent) > exponent {
			end = digits(exponent)
		}
	}
	return end
}

// symbolLength returns the length of the operator or punctuation mark at the
// start of text, or 0.
func symbolLength(text string) int {
	_, size := utf8.DecodeRuneInString(text)
	if len(text) > size {
		switch text[:size+1] {
		case "||", "!!", "**", "<>", "!=", "^=", "¬=", "<=", ">=", "!<", "!>", "¬<", "¬>", "=>":
			return size + 1
		}
	}
	if strings.IndexByte("()*,.:;+-/=<>?", text[0]) >= 0 {
		return 1
	}
	return 0
}
