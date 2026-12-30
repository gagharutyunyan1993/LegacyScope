package rpgle

import (
	"slices"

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

// withLogicalNames returns a result in which the lexeme of every name that is
// split with "..." is the joined name. The parser compares lexemes with the
// words of the language, and "an...", "d" means the same as "and". Positions
// stay the ones of the original text.
func withLogicalNames(source lexer.Result) lexer.Result {
	isShared := true
	for i, token := range source.Tokens {
		if name := source.Name(token); len(name) != len(token.Lexeme) {
			if isShared {
				source.Tokens = slices.Clone(source.Tokens)
				isShared = false
			}
			source.Tokens[i].Lexeme = name
		}
	}
	return source
}

// statement is a part of the source that is interpreted as a whole. Its exact
// range in the text is from the start of its first token to the end of its
// last one.
type statement struct {
	Kind     statementKind
	Tokens   []lexer.Token // never empty; a part of the tokens that were split, unless a directive had to be left out
	Location model.SourceLocation
	Branch   int // number of the conditional branch in which it starts, from 1; 0 outside of all branches
}
