package lexer

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Result is the outcome of tokenizing one source.
type Result struct {
	Format Format
	Tokens []Token // ends with exactly one TokenEOF
	Errors []Error // sorted by position

	names map[int]string // see lexer.names
}

// Tokenize splits a source into tokens. The text must use "\n" as line break,
// as the source scanner returns it. Tokenize accepts any text: damaged places
// are reported in Errors, and the text after them is still tokenized.
func Tokenize(source string) Result {
	l := &lexer{
		source: source,
		format: DetectFormat(source),
		tokens: make([]Token, 0, len(source)/4+8),
	}
	l.run()
	// An error in an SQL statement is found before the end of the statement.
	slices.SortStableFunc(l.errors, func(a, b Error) int {
		return cmp.Compare(a.Start.Offset, b.Start.Offset)
	})
	return Result{Format: l.format, Tokens: l.tokens, Errors: l.errors, names: l.names}
}

// cursor is the reading position. Saving and restoring it undoes reading.
type cursor struct {
	pos  Position
	end  int // end of the readable part of the current line
	next int // start of the next line; -1 if there is none
	kind lineKind
}

type lexer struct {
	cursor
	source    string
	format    Format
	tokens    []Token
	errors    []Error
	statement int // index of the first token of the current statement
	depth     int // open parentheses since the last semicolon or keyword

	names map[int]string // joined names that are split with "...", by the offset of their tokens

	comments commentIndex // of the damaged SQL that was read last
}

func (l *lexer) run() {
	for l.nextLine() {
		switch l.kind {
		case lineCode:
			for l.skipBlanks(); l.pos.Offset < l.end; l.skipBlanks() {
				l.scanToken()
			}
		case lineDirective:
			l.skipBlanks()
			l.scanDirective()
		case lineFixed:
			l.take(TokenFixedLine, len(trimRight(l.rest())))
		case lineData:
			l.scanDirective()
			l.next = -1
		}
	}
	// Move over what was not read: ignored columns or compile-time data.
	rest := l.source[l.pos.Offset:]
	if i := strings.LastIndexByte(rest, '\n'); i >= 0 {
		l.pos = Position{Offset: l.pos.Offset + i + 1, Line: l.pos.Line + strings.Count(rest, "\n"), Column: 1}
	}
	l.advance(len(l.source) - l.pos.Offset)
	l.emit(TokenEOF, l.pos, l.pos)
}

// scanToken reads one token or a comment. The current character is not blank.
func (l *lexer) scanToken() {
	rest := l.rest()
	c := rest[0]
	switch {
	case strings.HasPrefix(rest, "//"):
		l.advance(len(rest))
	case identifierLength(rest) > 0:
		l.scanWord()
	case isDigit(c), c == '.' && len(rest) > 1 && isDigit(rest[1]):
		l.take(TokenNumber, numberLength(rest))
	case c == '\'':
		l.scanString(0)
	case c == '%' && identifierLength(rest[1:]) > 0:
		l.take(TokenBuiltin, 1+identifierLength(rest[1:]))
	case c == '*' && identifierLength(rest[1:]) > 0 && l.expectsSpecialValue():
		l.take(TokenSpecialValue, specialValueLength(rest))
	default:
		if kind, length := operator(rest); length > 0 {
			l.take(kind, length)
			return
		}
		l.scanInvalid()
	}
}

// scanWord reads a name, a keyword, a literal with a prefix or an SQL
// statement.
func (l *lexer) scanWord() {
	rest := l.rest()
	if len(rest) > 1 && rest[1] == '\'' && strings.IndexByte("xXgGuUdDtTzZ", rest[0]) >= 0 {
		l.scanString(1)
		return
	}
	if length := execSQLLength(rest); length > 0 {
		l.scanSQL(length)
		return
	}
	if length := keywordLength(rest); length > 0 && l.expectsKeyword(rest) {
		l.take(TokenKeyword, length)
		return
	}
	start := l.pos
	l.advance(identifierLength(rest))
	if l.continueName() {
		var name strings.Builder
		name.WriteString(l.source[start.Offset:][:identifierLength(rest)])
		for more := true; more; more = l.continueName() {
			part := l.rest()[:identifierLength(l.rest())]
			name.WriteString(part)
			l.advance(len(part))
		}
		if l.names == nil {
			l.names = map[int]string{}
		}
		l.names[start.Offset] = name.String()
	}
	l.emit(TokenIdentifier, start, l.pos)
}

// continueName moves to the rest of a name that is split with "..." at the end
// of the line.
func (l *lexer) continueName() bool {
	after, ok := strings.CutPrefix(l.rest(), "...")
	if !ok || !isBlankOrComment(after) {
		return false
	}
	saved := l.cursor
	if l.continueText() && !l.startsStatement() {
		l.skipBlanks()
		if identifierLength(l.rest()) > 0 {
			return true
		}
	}
	l.cursor = saved
	return false
}

// continueText moves to the line where a name or literal continues. Only blank
// lines and comments can come before it. A line that starts with "//" is
// therefore a comment, even between two parts of a literal.
func (l *lexer) continueText() bool {
	saved := l.cursor
	for l.nextLine() {
		switch {
		case l.kind == lineBlank, l.kind == lineComment, l.kind == lineCode && isBlankOrComment(l.rest()):
			continue
		case l.kind == lineCode, l.kind == lineDirective && l.format == FormatFree:
			return true // in a fully free source, a literal can look like a directive
		}
		break
	}
	l.cursor = saved
	return false
}

// isBlankOrComment reports whether the rest of a line contains no code.
func isBlankOrComment(text string) bool {
	text = trimLeft(text)
	return text == "" || strings.HasPrefix(text, "//")
}

// startsStatement reports whether the current line starts with EXEC SQL or a
// declaration, so that it cannot belong to the unfinished text before it.
func (l *lexer) startsStatement() bool {
	text := trimLeft(l.rest())
	return execSQLLength(text) > 0 || isDeclarationStart(text)
}

// scanInvalid reads a group of characters that cannot start a token.
func (l *lexer) scanInvalid() {
	rest := l.rest()
	length := 0
	for length < len(rest) {
		r, size := utf8.DecodeRuneInString(rest[length:])
		if length > 0 && (isBlank(r) || startsToken(rest[length:])) {
			break
		}
		length += size
	}
	start := l.pos
	l.take(TokenInvalid, length)
	l.fail(ErrorUnexpectedCharacter, start, l.pos)
}

// startsToken reports whether a valid token starts at the beginning of text.
func startsToken(text string) bool {
	_, operatorLength := operator(text)
	return operatorLength > 0 || isDigit(text[0]) || text[0] == '\'' || identifierLength(text) > 0 ||
		text[0] == '%' && identifierLength(text[1:]) > 0
}

var singleOperators = map[byte]TokenKind{
	'(': TokenLParen, ')': TokenRParen, ',': TokenComma, ':': TokenColon, ';': TokenSemicolon, '.': TokenDot,
	'+': TokenPlus, '-': TokenMinus, '*': TokenMultiply, '/': TokenDivide,
	'=': TokenEqual, '<': TokenLess, '>': TokenGreater,
}

var longOperators = map[string]TokenKind{
	"**": TokenPower, "<>": TokenNotEqual, "<=": TokenLessEqual, ">=": TokenGreaterEqual,
	"+=": TokenPlusAssign, "-=": TokenMinusAssign, "*=": TokenMultiplyAssign, "/=": TokenDivideAssign,
}

// operator returns the operator or punctuation mark at the start of text. The
// length is 0 if there is none.
func operator(text string) (kind TokenKind, length int) {
	if strings.HasPrefix(text, "**=") {
		return TokenPowerAssign, 3
	}
	if len(text) >= 2 {
		if kind, ok := longOperators[text[:2]]; ok {
			return kind, 2
		}
	}
	if kind, ok := singleOperators[text[0]]; ok {
		return kind, 1
	}
	return "", 0
}

// keywords are the words that contain a hyphen. Only these are told apart from
// names, because without a rule they would look like subtractions.
var keywords = map[string]bool{
	"ctl-opt": true, "dcl-s": true, "dcl-c": true, "dcl-ds": true, "dcl-pr": true, "dcl-pi": true, "dcl-f": true,
	"dcl-proc": true, "dcl-subf": true, "dcl-parm": true, "dcl-enum": true,
	"end-ds": true, "end-pr": true, "end-pi": true, "end-proc": true, "end-enum": true,
	"on-error": true, "on-excp": true, "on-exit": true, "eval-corr": true, "for-each": true,
	"data-into": true, "data-gen": true, "xml-into": true, "xml-sax": true, "snd-msg": true,
}

// keywordLength returns the length of the keyword at the start of text, or 0.
func keywordLength(text string) int {
	first := identifierLength(text)
	if first == 0 || first == len(text) || text[first] != '-' {
		return 0
	}
	length := first + 1 + identifierLength(text[first+1:])
	if !keywords[strings.ToLower(text[:length])] {
		return 0
	}
	return length
}

// isDeclarationStart reports whether text starts with a keyword that begins or
// ends a declaration.
func isDeclarationStart(text string) bool {
	return (hasPrefixFold(text, "dcl-") || hasPrefixFold(text, "end-")) && keywordLength(text) > 0
}

// startsNamedDeclaration reports whether a dcl keyword and a name start here,
// as in "dcl-s total int(10);". The keyword is then never a subtraction,
// because only an operator could follow that. The name can stand on the next
// line that contains code.
func (l *lexer) startsNamedDeclaration() bool {
	if !hasPrefixFold(l.rest(), "dcl-") {
		return false
	}
	saved := l.cursor
	defer func() { l.cursor = saved }()
	l.advance(keywordLength(l.rest()))
	if isBlankOrComment(l.rest()) && (!l.continueText() || l.startsStatement()) {
		return false
	}
	l.skipBlanks()
	name := l.rest()[:identifierLength(l.rest())]
	l.advance(len(name))
	// Only the start of a long name matters.
	for len(name) <= len("downto") && l.continueName() {
		part := l.rest()[:identifierLength(l.rest())]
		name += part
		l.advance(len(part))
	}
	switch strings.ToLower(name) {
	case "", "and", "or", "to", "downto", "by":
		return false
	}
	return true
}

// startsBlockEnd reports whether "end-proc;", "end-ds;" or one of them with a
// name starts here. After an open parenthesis this cannot be a subtraction,
// because the parenthesis would never be closed.
func (l *lexer) startsBlockEnd() bool {
	word := l.rest()[:keywordLength(l.rest())]
	if !strings.EqualFold(word, "end-proc") && !strings.EqualFold(word, "end-ds") {
		return false
	}
	saved := l.cursor
	defer func() { l.cursor = saved }()
	l.advance(len(word))
	l.skipToCode()
	l.advance(identifierLength(l.rest()))
	for l.continueName() {
		l.advance(identifierLength(l.rest()))
	}
	l.skipToCode()
	return strings.HasPrefix(l.rest(), ";")
}

// skipToCode moves over blanks, comments and blank lines.
func (l *lexer) skipToCode() {
	if isBlankOrComment(l.rest()) {
		l.continueText()
	}
	l.skipBlanks()
}

// expectsKeyword reports whether the keyword at the start of text is really a
// keyword here, and not a subtraction such as x = end-ds.
func (l *lexer) expectsKeyword(text string) bool {
	previous, ok := l.previous()
	if !ok {
		return true
	}
	// Only a name can follow, and never an expression.
	if isDeclarationStart(previous.Lexeme) || strings.EqualFold(previous.Lexeme, "ctl-opt") {
		return true
	}
	if l.damagedBefore() || previous.End.Line < l.pos.Line && l.startsNamedDeclaration() {
		return true
	}
	if previous.End.Line < l.pos.Line && l.depth > 0 && l.startsBlockEnd() {
		return true
	}
	if !endsOperand(previous) {
		return false
	}
	// Two operands in a row are not an expression, so the previous statement has
	// no semicolon.
	if previous.End.Line < l.pos.Line {
		return true
	}
	// dcl-pi *n end-pi;
	return hasPrefixFold(text, "end-") && isDeclarationStart(l.tokens[l.statement].Lexeme)
}

// damagedBefore reports whether a line before the current one ends with
// unexpected characters or with a name that does not continue. What comes next
// is then more likely a new statement than the rest of an expression.
func (l *lexer) damagedBefore() bool {
	i := len(l.tokens) - 1
	for l.tokens[i].Kind == TokenDirective {
		i--
	}
	last := l.tokens[i]
	return last.End.Line < l.pos.Line &&
		(last.Kind == TokenInvalid || last.Kind == TokenDot && i > l.statement && l.tokens[i-1].Kind == TokenDot)
}

// expectsSpecialValue reports whether an asterisk that is followed by a name
// starts a special value. Otherwise it is a multiplication.
func (l *lexer) expectsSpecialValue() bool {
	previous, ok := l.previous()
	if !ok || !endsOperand(previous) {
		return true
	}
	statement := l.tokens[l.statement:]
	first := statement[0]
	separated := previous.End.Offset < l.pos.Offset
	switch previous.Kind {
	case TokenIdentifier:
		switch strings.ToLower(l.name(previous)) {
		case "and", "or", "not":
			return true
		case "to", "downto", "by":
			return strings.EqualFold(l.name(first), "for")
		}
		// return *on; and dcl-c LOWEST *loval;
		return separated && (len(statement) == 1 || len(statement) == 2 && first.Kind == TokenKeyword)
	case TokenRParen:
		// test(de) *iso orderDate;
		return separated && len(statement) == 4 && statement[1].Kind == TokenLParen &&
			first.End == statement[1].Start && strings.Trim(strings.ToLower(l.name(statement[2])), "adehkmnprtz") == ""
	case TokenSpecialValue:
		// clear *nokey *all REC;
		return separated && (strings.EqualFold(l.name(first), "clear") || strings.EqualFold(l.name(first), "reset"))
	}
	return false
}

// name returns the logical name of a token that was read before.
func (l *lexer) name(token Token) string {
	return Result{names: l.names}.Name(token)
}

// previous returns the last token of the current statement that has a meaning
// for the tokens after it.
func (l *lexer) previous() (Token, bool) {
	for i := len(l.tokens) - 1; i >= l.statement; i-- {
		if !isNoise(l.tokens[i]) {
			return l.tokens[i], true
		}
	}
	return Token{}, false
}

// isNoise reports whether a token does not belong to the statement around it:
// a directive or a group of unexpected characters.
func isNoise(token Token) bool {
	return token.Kind == TokenDirective || token.Kind == TokenInvalid
}

// endsOperand reports whether an operator can follow the token.
func endsOperand(token Token) bool {
	switch token.Kind {
	case TokenIdentifier, TokenNumber, TokenString, TokenBuiltin, TokenSpecialValue, TokenRParen:
		return true
	}
	return false
}

// rest returns the unread part of the current line.
func (l *lexer) rest() string {
	return l.source[l.pos.Offset:l.end]
}

// advance moves over the given number of bytes in the current line.
func (l *lexer) advance(length int) {
	l.pos.Column += utf8.RuneCountInString(l.source[l.pos.Offset : l.pos.Offset+length])
	l.pos.Offset += length
}

func (l *lexer) skipBlanks() {
	rest := l.rest()
	l.advance(len(rest) - len(trimLeft(rest)))
}

// take reads a token of the given length.
func (l *lexer) take(kind TokenKind, length int) {
	start := l.pos
	l.advance(length)
	l.emit(kind, start, l.pos)
}

func (l *lexer) emit(kind TokenKind, start, end Position) {
	l.tokens = append(l.tokens, Token{Kind: kind, Lexeme: l.source[start.Offset:end.Offset], Start: start, End: end})
	switch kind {
	case TokenLParen:
		l.depth++
	case TokenRParen:
		l.depth = max(0, l.depth-1)
	case TokenKeyword:
		l.depth = 0
	case TokenSemicolon, TokenSQLBlock, TokenFixedLine:
		l.statement, l.depth = len(l.tokens), 0
	case TokenDirective, TokenInvalid:
		if l.statement == len(l.tokens)-1 {
			l.statement = len(l.tokens)
		}
	}
}

func (l *lexer) fail(code ErrorCode, start, end Position) {
	l.errors = append(l.errors, Error{Code: code, Start: start, End: end})
}

// identifierLength returns the length of the name at the start of text, or 0.
// It accepts more letters than the compiler, because source files that were
// converted from a national code page contain them in place of $, # and @.
func identifierLength(text string) int {
	for i, r := range text {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_', r == '$', r == '#', r == '@':
		case r >= '0' && r <= '9':
			if i == 0 {
				return 0
			}
		case r < utf8.RuneSelf:
			return i
		case unicode.IsLetter(r), r == '§', unicode.Is(unicode.Sc, r):
		case unicode.IsMark(r) && i > 0:
		default:
			return i
		}
	}
	return len(text)
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isBlank(r rune) bool {
	return unicode.IsSpace(r)
}

func trimLeft(s string) string   { return strings.TrimLeftFunc(s, isBlank) }
func trimRight(s string) string  { return strings.TrimRightFunc(s, isBlank) }
func trimBlanks(s string) string { return strings.TrimFunc(s, isBlank) }

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// NameLength returns the length of the name at the start of text, or 0. Names
// in embedded SQL consist of the same characters as names in RPGLE.
func NameLength(text string) int {
	return identifierLength(text)
}
