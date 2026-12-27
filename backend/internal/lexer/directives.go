package lexer

import "strings"

var directiveNames = map[string]bool{
	"copy": true, "include": true,
	"if": true, "elseif": true, "else": true, "endif": true, "define": true, "undefine": true, "eof": true,
	"free": true, "end-free": true, "set": true, "restore": true, "overload": true, "charcount": true,
	"title": true, "eject": true, "space": true,
}

// isDirective reports whether text, the beginning of a line without leading
// blanks, is a compiler directive.
func isDirective(text string) bool {
	if !strings.HasPrefix(text, "/") {
		return false
	}
	name := text[1:]
	if i := strings.IndexFunc(name, isBlank); i >= 0 {
		name = name[:i]
	}
	return directiveNames[strings.ToLower(name)]
}

// scanDirective reads a directive up to the end of its line or to a comment.
func (l *lexer) scanDirective() {
	text := l.rest()
	quoted := false
	for i := range len(text) {
		if text[i] == '\'' {
			quoted = !quoted
		}
		if !quoted && strings.HasPrefix(text[i:], "//") && trimRight(text[:i]) != text[:i] {
			text = text[:i]
			break
		}
	}
	l.take(TokenDirective, len(trimRight(text)))
}
