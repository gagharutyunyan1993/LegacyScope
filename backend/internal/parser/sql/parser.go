package sql

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

const (
	damagedStatement      = "The SQL statement is not complete or contains something that cannot belong to it."
	dynamicStatement      = "The text of the SQL statement is known only when the program runs."
	unsupportedStatement  = "The SQL statement is not supported."
	unsupportedQuery      = "Subqueries, common table expressions and set operations such as UNION are not supported."
	unsupportedTable      = "The SQL statement refers to a table in a form that is not supported."
	unsupportedExpression = "The SQL statement contains an expression that is not supported."
	unsupportedInclude    = "Only the name of a member is supported in EXEC SQL INCLUDE."
	unknownQualifier      = "A name in the SQL statement is qualified with something that is not one of its tables."
)

// Reference is a reference together with the place of its name.
type Reference struct {
	model.Reference
	Offset int // of the name in the text of the statement, in bytes
}

// Parse reads one embedded SQL statement and returns its references in the
// order of their names. The text can start with EXEC SQL and end with a
// semicolon. The location and the scope are those of the statement; all
// references share them.
//
// Parse accepts any text. If the statement cannot be analyzed, it returns one
// diagnostic, which is not numbered, and no references.
func Parse(text string, location model.SourceLocation, scope []string) ([]Reference, *model.Diagnostic) {
	p := &parser{tokens: tokenize(text), location: location, scope: scope}
	p.statement()
	if p.code != "" {
		// The only possible error is an unknown code, and all codes here are constants.
		diagnostic, _ := model.NewDiagnostic(p.code, model.FileID(location.File), &location, p.message)
		return nil, &diagnostic
	}
	slices.SortStableFunc(p.references, func(a, b Reference) int { return cmp.Compare(a.Offset, b.Offset) })
	return p.references, nil
}

type parser struct {
	tokens   []token
	next     int // index of the next token; the last token is never passed
	location model.SourceLocation
	scope    []string

	references []Reference
	tables     []table              // that can own the columns of the current query or change
	columns    []column             // not resolved yet
	results    map[string]bool      // names that the select list gives to its results
	frames     []frame              // of the current expression
	additive   bool                 // the last operator outside of all frames was + or -
	hasUnit    bool                 // a unit of time follows the last operand
	sequences  map[int]bool         // see hasLengthAfter; nil if it is not known yet
	code       model.DiagnosticCode // of the first problem; "" if there is none
	message    string
}

// fail reports a problem. Only the first one counts. The parser is then at the
// end of the text, so that every loop comes to its end.
func (p *parser) fail(code model.DiagnosticCode, message string) {
	if p.code == "" {
		p.code, p.message = code, message
	}
	p.next = len(p.tokens) - 1
}

func (p *parser) damaged() {
	p.fail(model.DiagnosticSyntaxError, damagedStatement)
}

func (p *parser) unsupported(message string) {
	p.fail(model.DiagnosticUnsupportedSQL, message)
}

func (p *parser) peek() token {
	return p.tokens[p.next]
}

// peekAt returns the token at the given distance from the next one.
func (p *parser) peekAt(distance int) token {
	return p.tokens[min(p.next+distance, len(p.tokens)-1)]
}

func (p *parser) skip(count int) {
	p.next = min(p.next+count, len(p.tokens)-1)
}

func (t token) isWord(word string) bool {
	return t.kind == tokenWord && t.text == word
}

// isOneOf reports whether the token is one of the given words. All sets of
// words are used through it, because a name in quotes is never a keyword.
func (t token) isOneOf(words map[string]bool) bool {
	return t.kind == tokenWord && words[t.text]
}

func (t token) isSymbol(symbol string) bool {
	return t.kind == tokenSymbol && t.text == symbol
}

func (t token) isName() bool {
	return t.kind == tokenDelimited || t.kind == tokenWord && !t.isOneOf(reservedWords)
}

// accept skips the given words if they come next, and only then.
func (p *parser) accept(words ...string) bool {
	for i, word := range words {
		if !p.peekAt(i).isWord(word) {
			return false
		}
	}
	p.skip(len(words))
	return true
}

func (p *parser) acceptSymbol(symbol string) bool {
	if !p.peek().isSymbol(symbol) {
		return false
	}
	p.skip(1)
	return true
}

// acceptOneOf skips the next word if it is one of the given ones.
func (p *parser) acceptOneOf(words ...string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return p.accept(word) })
}

func (p *parser) expect(words ...string) {
	if !p.accept(words...) {
		p.damaged()
	}
}

func (p *parser) expectSymbol(symbol string) {
	if !p.acceptSymbol(symbol) {
		p.damaged()
	}
}

// name reads a name without a qualifier.
func (p *parser) name() token {
	name := p.peek()
	if !name.isName() {
		p.damaged()
	}
	p.skip(1)
	return name
}

// startsQuery reports whether a query, and not an expression, starts at the
// given distance.
func (p *parser) startsQuery(distance int) bool {
	t := p.peekAt(distance)
	return t.isWord("SELECT") || t.isWord("WITH") || t.isWord("VALUES")
}

// statement reads the whole text.
func (p *parser) statement() {
	p.accept("EXEC", "SQL")
	switch first := p.peek(); {
	case p.accept("SELECT"):
		p.query()
	case p.accept("INSERT"):
		p.insert()
	case p.accept("UPDATE"):
		p.update()
	case p.accept("DELETE"):
		p.delete()
	case p.accept("DECLARE"):
		p.declare()
	case p.accept("INCLUDE"):
		p.include()
	case p.accept("PREPARE"), p.accept("EXECUTE", "IMMEDIATE"):
		p.fail(model.DiagnosticDynamicSQL, dynamicStatement)
	case first.isWord("WITH"), first.isSymbol("("):
		p.unsupported(unsupportedQuery)
	case first.kind == tokenWord:
		p.other(first)
	default:
		p.damaged()
	}
	p.end()
}

// end checks that nothing is left but a semicolon.
func (p *parser) end() {
	switch word := p.peek(); {
	case word.isOneOf(setOperations):
		p.unsupported(unsupportedQuery)
	case word.isWord("TABLESAMPLE"), word.isWord("NATURAL"):
		p.unsupported(unsupportedTable)
	}
	p.acceptSymbol(";")
	if p.peek().kind != tokenEnd {
		p.damaged()
	}
}

// setOperations are the words after which another query, or a condition for
// hierarchical queries, follows.
var setOperations = wordSet("UNION EXCEPT INTERSECT MINUS START CONNECT")

// other reads a statement that is not analyzed. Most of those that name no
// table are ignored.
func (p *parser) other(first token) {
	second, isPlain := p.peekAt(1), first.isOneOf(plainStatements)
	if !first.isOneOf(ignoredStatements) && !isPlain || first.isWord("BEGIN") && !second.isWord("DECLARE") || first.isWord("DESCRIBE") && second.isWord("TABLE") {
		p.unsupported(unsupportedStatement)
		return
	}
	for !p.peek().isSymbol(";") && p.peek().kind != tokenEnd {
		switch t := p.peek(); {
		case t.isWord("SELECT"):
			p.unsupported(unsupportedQuery)
		case t.kind == tokenInvalid,
			// This finds most of the statements that have no semicolon and contain
			// RPGLE code. Otherwise its calls would be lost without a diagnostic.
			isPlain && (t.kind == tokenString || t.kind == tokenSymbol && !strings.Contains(",:.+-", t.text)):
			p.damaged()
		}
		p.skip(1)
	}
}

// plainStatements are ignored statements that consist of words, numbers and
// host variables.
var plainStatements = wordSet("CLOSE COMMIT EXECUTE FETCH OPEN ROLLBACK")

var ignoredStatements = wordSet(`ALLOCATE ASSOCIATE BEGIN CONNECT DEALLOCATE DESCRIBE DISCONNECT END FREE GET HOLD RELEASE RESIGNAL
	SAVEPOINT SET SIGNAL VALUES WHENEVER`)

// include reads INCLUDE after its first word. SQLCA and SQLDA are structures
// that the precompiler knows, not files.
func (p *parser) include() {
	name, after := p.peek(), p.peekAt(1)
	if name.kind == tokenString || name.kind == tokenDelimited || name.isSymbol("*") || after.isSymbol("/") || after.isSymbol("(") {
		p.unsupported(unsupportedInclude)
		return
	}
	if name.kind != tokenWord {
		p.damaged()
		return
	}
	p.skip(1)
	if name.isWord("SQLCA") || name.isWord("SQLDA") {
		return
	}
	p.refer(name, model.Reference{
		Type: model.DependencyIncludes, TargetKind: model.TargetFile, PathPatterns: []string{path.Join(path.Dir(p.location.File), name.text+".*")},
	})
}

// declare reads DECLARE after its first word. Only cursors can contain a
// query. The query of a cursor for a prepared statement is reported at PREPARE.
func (p *parser) declare() {
	if p.accept("GLOBAL") {
		p.unsupported(unsupportedStatement)
	}
	if p.peek().isSymbol(":") {
		p.hostVariable()
		p.expect("VARIABLE")
		for !p.peek().isSymbol(";") && p.peek().kind != tokenEnd {
			p.skip(1)
		}
		return
	}
	p.name()
	for p.acceptSymbol(",") {
		p.name()
	}
	if p.accept("STATEMENT") {
		return
	}
	for p.acceptOneOf("ASENSITIVE", "INSENSITIVE", "SENSITIVE", "STATIC", "DYNAMIC", "NO", "SCROLL") {
	}
	if p.peek().kind == tokenWord && !p.peek().isWord("CURSOR") {
		p.unsupported(unsupportedStatement)
	}
	p.expect("CURSOR")
	for p.acceptOneOf("WITH", "WITHOUT", "HOLD", "RETURN", "TO", "CALLER", "CLIENT", "EXTENDED", "INDICATORS", "ROWSET", "POSITIONING") {
	}
	p.expect("FOR")
	switch {
	case p.accept("SELECT"):
		p.query()
	case p.startsQuery(0), p.peek().isSymbol("("):
		p.unsupported(unsupportedQuery)
	default:
		p.name()
	}
}

// hostVariable reads a variable of the program and its indicator, such as
// :customer.id:nulls.
func (p *parser) hostVariable() {
	variable := func() {
		p.expectSymbol(":")
		for more := true; more; more = p.acceptSymbol(".") {
			if p.peek().kind != tokenWord {
				p.damaged()
			}
			p.skip(1)
		}
	}
	variable()
	if p.accept("INDICATOR") || p.peek().isSymbol(":") {
		variable()
	}
}

// wordSet returns the set of the words in a text.
func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(words) {
		set[word] = true
	}
	return set
}

// reservedWords have a fixed meaning in the supported statements, so they
// cannot be names without quotes. Words that only have a meaning at certain
// places, such as LIMIT, are not among them.
var reservedWords = wordSet(`AND AS BETWEEN BY CASE CROSS CURRENT ELSE END ESCAPE EXCEPT EXCEPTION FETCH FOR FROM FULL GROUP HAVING IN INNER
	INTERSECT INTO IS JOIN LIKE NOT ON OR ORDER SELECT SET THEN UNION USING VALUES WHEN WHERE WITH`)
