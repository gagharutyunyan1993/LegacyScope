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
// Text in single or double quotes contains no comment.
func (l *lexer) scanDirective() {
	text := l.rest()
	quote := byte(0) // the open one
	for i := range len(text) {
		switch {
		case quote != 0:
			if text[i] == quote {
				quote = 0
			}
		case text[i] == '\'' || text[i] == '"':
			quote = text[i]
		}
		if quote == 0 && strings.HasPrefix(text[i:], "//") && trimRight(text[:i]) != text[:i] {
			text = text[:i]
			break
		}
	}
	l.take(TokenDirective, len(trimRight(text)))
}
