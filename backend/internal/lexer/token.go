package lexer

// TokenKind is the lexical category of a token.
type TokenKind string

const (
	TokenEOF     TokenKind = "EOF"
	TokenInvalid TokenKind = "INVALID" // damaged text; every such token has an Error

	TokenIdentifier   TokenKind = "IDENTIFIER"    // also operation codes, types and keywords without a hyphen
	TokenKeyword      TokenKind = "KEYWORD"       // word with a hyphen, such as dcl-s or on-error
	TokenNumber       TokenKind = "NUMBER"        // without a sign
	TokenString       TokenKind = "STRING"        // with its quotes and prefix, such as 'a' or D'2025-01-31'
	TokenBuiltin      TokenKind = "BUILTIN"       // such as %char
	TokenSpecialValue TokenKind = "SPECIAL_VALUE" // such as *on
	TokenDirective    TokenKind = "DIRECTIVE"     // whole directive, such as /copy LIB/FILE,MEMBER
	TokenSQLBlock     TokenKind = "SQL_BLOCK"     // whole statement from EXEC SQL to its semicolon
	TokenFixedLine    TokenKind = "FIXED_LINE"    // unsupported line of a column-limited source

	TokenLParen    TokenKind = "LPAREN"
	TokenRParen    TokenKind = "RPAREN"
	TokenComma     TokenKind = "COMMA"
	TokenColon     TokenKind = "COLON"
	TokenSemicolon TokenKind = "SEMICOLON"
	TokenDot       TokenKind = "DOT"

	TokenPlus     TokenKind = "PLUS"
	TokenMinus    TokenKind = "MINUS"
	TokenMultiply TokenKind = "MULTIPLY"
	TokenDivide   TokenKind = "DIVIDE"
	TokenPower    TokenKind = "POWER"

	TokenEqual        TokenKind = "EQUAL"
	TokenNotEqual     TokenKind = "NOT_EQUAL"
	TokenLess         TokenKind = "LESS"
	TokenGreater      TokenKind = "GREATER"
	TokenLessEqual    TokenKind = "LESS_EQUAL"
	TokenGreaterEqual TokenKind = "GREATER_EQUAL"

	TokenPlusAssign     TokenKind = "PLUS_ASSIGN"
	TokenMinusAssign    TokenKind = "MINUS_ASSIGN"
	TokenMultiplyAssign TokenKind = "MULTIPLY_ASSIGN"
	TokenDivideAssign   TokenKind = "DIVIDE_ASSIGN"
	TokenPowerAssign    TokenKind = "POWER_ASSIGN"
)

// Position is a place in the source text.
type Position struct {
	Offset int // in bytes, starting at 0
	Line   int // physical line, starting at 1
	Column int // in Unicode characters, starting at 1; a tab is one character
}

// Token is a lexical element of the source. Lexeme is its original spelling:
// source[Start.Offset:End.Offset] == Lexeme.
type Token struct {
	Kind   TokenKind
	Lexeme string
	Start  Position // of the first character
	End    Position // after the last character
}

// ErrorCode is the kind of a lexical error.
type ErrorCode string

const (
	ErrorUnexpectedCharacter ErrorCode = "UNEXPECTED_CHARACTER"
	ErrorUnterminatedString  ErrorCode = "UNTERMINATED_STRING" // also a delimited SQL name
	ErrorUnterminatedComment ErrorCode = "UNTERMINATED_COMMENT"
	ErrorUnterminatedSQL     ErrorCode = "UNTERMINATED_SQL"
)

// Error is a place where the source breaks the lexical rules. Tokenizing
// always continues after it.
type Error struct {
	Code  ErrorCode
	Start Position
	End   Position // after the last character
}
