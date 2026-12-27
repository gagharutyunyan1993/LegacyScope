package rpgle

import (
	"strings"

	"legacyscope/internal/lexer"
)

// dataTypes are the keywords that name a data type. LIKE and LIKEDS are not
// among them, because they name another declaration. SQLTYPE belongs to the
// SQL precompiler.
const dataTypeNames = `
	bindec char date float graph ind int object packed pointer sqltype time timestamp ucs2 uns varchar vargraph varucs2 zoned`

var dataTypes = wordSet(dataTypeNames)

func isDataType(token lexer.Token) bool {
	return dataTypes[strings.ToLower(token.Lexeme)]
}

// dataType returns the data type with its parameters as written in the source,
// but on one line. It is nil if the declaration has none.
func (p *parser) dataType(attributes []lexer.Token) *string {
	if len(attributes) == 0 || !isDataType(attributes[0]) {
		return nil
	}
	tokens := attributes[:1]
	if len(attributes) > 1 && attributes[1].Kind == lexer.TokenLParen {
		tokens = attributes[:closingParenthesis(attributes, 1)+1]
	}
	var text strings.Builder
	for i, token := range tokens {
		if i > 0 && !startsLine(tokens, i) {
			text.WriteString(p.text[tokens[i-1].End.Offset:token.Start.Offset])
		}
		text.WriteString(p.source.Name(token))
	}
	result := text.String()
	return &result
}
