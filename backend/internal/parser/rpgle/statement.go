package rpgle

import (
	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// statementKind says how a statement is processed further.
type statementKind uint8

const (
	statementRPG       statementKind = iota
	statementSQL                     // one TokenSQLBlock
	statementDirective               // one TokenDirective, also **FREE and the start of compile-time data
	statementFixed                   // unbroken block of fixed-format lines
	statementInvalid                 // damaged; must not be interpreted
)

// statement is a part of the source that is interpreted as a whole. Its exact
// range in the text is from the start of its first token to the end of its
// last one.
type statement struct {
	Kind     statementKind
	Tokens   []lexer.Token // never empty; shared with the lexer result unless a directive had to be left out
	Location model.SourceLocation
}
