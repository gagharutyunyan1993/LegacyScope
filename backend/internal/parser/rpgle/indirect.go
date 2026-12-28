package rpgle

import (
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

const indirectCalls = "Indirect calls and callback targets are not analyzed."

// indirectBuiltins are the built-in functions that pass a procedure or program
// on, so that something else can call it.
var indirectBuiltins = wordSet("%gen %handler %paddr %parser")

// reportIndirectCalls adds one warning if a statement passes procedures or
// programs on, however many there are. This proves no call, so it creates no
// references.
func (p *parser) reportIndirectCalls(tokens []lexer.Token, location model.SourceLocation) {
	if slices.ContainsFunc(tokens, func(token lexer.Token) bool {
		return token.Kind == lexer.TokenBuiltin && indirectBuiltins[strings.ToLower(token.Lexeme)]
	}) {
		p.report(model.DiagnosticUnsupportedSyntax, location, indirectCalls)
	}
}
