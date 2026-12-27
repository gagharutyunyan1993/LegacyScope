package model

import "strings"

// ObjectName reads the name of an object on IBM i, such as a program or a
// file, from the text of a literal or constant: NAME or LIBRARY/NAME. The
// library *LIBL means that there is no fixed one. The blanks with which names
// are often padded are ignored. The result is nil if there is no name.
//
// Parsers use it for literals and the resolver for constants, so that both
// always mean the same object.
func ObjectName(text string) *NameExpression {
	name := &NameExpression{Kind: NameLiteral}
	if i := strings.LastIndexByte(text, '/'); i >= 0 {
		library := strings.TrimSpace(text[:i])
		text = text[i+1:]
		if library != "" && !strings.EqualFold(library, "*LIBL") {
			name.Qualifier = &library
		}
	}
	name.Text = strings.TrimSpace(text)
	if name.Text == "" {
		return nil
	}
	return name
}

// FileName reads the name of a database file in the same way. The result is
// also nil for a member, as in FILE(MEMBER), and for a longer path.
func FileName(text string) *NameExpression {
	name := ObjectName(text)
	if name != nil && (strings.ContainsAny(name.Text, "()") || name.Qualifier != nil && strings.Contains(*name.Qualifier, "/")) {
		return nil
	}
	return name
}
