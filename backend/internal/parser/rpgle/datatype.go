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

// predefinedWords are the special values that stand in place of the data type
// of a subfield in the program status or a file information data structure. They
// are no data types: their types and lengths are not determined.
//
// https://www.ibm.com/docs/en/i/7.5.0?topic=exceptionerrors-program-status-data-structure
// https://www.ibm.com/docs/en/i/7.5.0?topic=structure-file-feedback-information
var predefinedWords = wordSet(`
	*file *inp *mode *opcode *out *parms *proc *record *routine *size *status`)

// predefinedWord returns the number of tokens of the predefined word at index
// i, or 0 if there is none. After a missing semicolon, and after *n, the lexer
// reads the asterisk as a multiplication.
func predefinedWord(tokens []lexer.Token, i int) int {
	switch {
	case i >= len(tokens):
	case tokens[i].Kind == lexer.TokenSpecialValue && predefinedWords[strings.ToLower(tokens[i].Lexeme)]:
		return 1
	case tokens[i].Kind == lexer.TokenMultiply && i+1 < len(tokens) && tokens[i].End == tokens[i+1].Start &&
		tokens[i+1].Kind == lexer.TokenIdentifier && predefinedWords["*"+strings.ToLower(tokens[i+1].Lexeme)]:
		return 2
	}
	return 0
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
		text.WriteString(token.Lexeme)
	}
	result := text.String()
	return &result
}
