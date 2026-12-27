package sql

import (
	"strings"

	"legacyscope/internal/model"
)

// frame is something in an expression that was opened and not closed yet.
type frame struct {
	kind      frameKind
	function  string // name of the function; "" if it is qualified or delimited
	argument  int    // position of the current argument of the function, from 1
	afterFrom bool   // between FROM and FOR in SUBSTRING or OVERLAY
}

type frameKind uint8

const (
	frameGroup    frameKind = iota // parentheses around an expression or a list
	frameFunction                  // arguments of a function
	frameWindow                    // the parentheses after OVER or WITHIN GROUP

	// Parts of CASE. The word after which the part starts gives the name.
	frameCase
	frameWhen
	frameThen
	frameElse
)

// expression reads an expression or a condition and notes its columns. It
// ends before the first token that cannot continue it, such as a comma or
// FROM.
//
// An expression is a sequence in which operands and operators take turns. The
// open parentheses are kept in a list and not on the stack of the program, so
// that no nesting is too deep.
func (p *parser) expression(use model.DependencyType) {
	p.frames, p.additive = p.frames[:0], false
	for {
		for !p.operand(use) {
		}
		p.hasUnit = false
		more := true
		for wantsOperand := false; !wantsOperand; {
			operator := p.peek()
			if wantsOperand, more = p.operator(); !more {
				return
			}
			if wantsOperand && len(p.frames) == 0 {
				p.additive = operator.isSymbol("+") || operator.isSymbol("-")
			}
		}
	}
}

func (p *parser) open(kind frameKind, function string) {
	p.frames = append(p.frames, frame{kind: kind, function: function, argument: 1})
}

func (p *parser) close() {
	p.frames, p.hasUnit = p.frames[:len(p.frames)-1], false
}

// inside returns the innermost frame. If there is none, ok is false.
func (p *parser) inside() (f frame, ok bool) {
	if len(p.frames) == 0 {
		return frame{}, false
	}
	return p.frames[len(p.frames)-1], true
}

// operand reads an operand or a part before it, such as a sign or an opening
// parenthesis. It returns true after a complete operand, and after a problem.
func (p *parser) operand(use model.DependencyType) (complete bool) {
	t := p.peek()
	switch t.kind {
	case tokenString, tokenNumber:
		p.skip(1)
		return true
	case tokenDelimited:
		return p.named(use)
	case tokenWord:
		return p.wordOperand(use)
	case tokenSymbol:
		switch t.text {
		case "+", "-":
			p.skip(1)
			return false
		case "(":
			return p.group()
		case ":":
			p.hostVariable()
			return true
		case "?":
			p.skip(1)
			return true
		}
	}
	p.damaged()
	return true
}

// group reads an opening parenthesis.
func (p *parser) group() (complete bool) {
	if p.startsQuery(1) {
		p.unsupported(unsupportedQuery)
		return true
	}
	outer, _ := p.inside()
	p.skip(1)
	if outer.function == groupingSets && p.acceptSymbol(")") {
		return true
	}
	p.open(frameGroup, "")
	return false
}

// groupingSets is not the name of a function, but it is written like one.
const groupingSets = "GROUPING SETS"

// wordOperand reads an operand that starts with a word.
func (p *parser) wordOperand(use model.DependencyType) (complete bool) {
	word, next := p.peek(), p.peekAt(1)
	switch {
	case p.accept("NOT"):
		return false
	case p.accept("CASE"):
		p.open(frameCase, "")
		if p.accept("WHEN") {
			p.frames[len(p.frames)-1].kind = frameWhen
		}
		return false
	case p.accept("CURRENT"):
		p.specialRegister()
		return true
	case word.isOneOf(reservedWords):
		p.damaged()
		return true
	case next.kind == tokenString && word.isOneOf(literalTypes):
		p.skip(2)
		return true
	case word.isWord("GROUPING") && next.isWord("SETS") && p.peekAt(2).isSymbol("("):
		p.skip(3)
		p.open(frameFunction, groupingSets)
		return false
	case p.startsShortSequence(use):
		p.skip(2)
		p.sequence()
		return true
	case p.accept("NEXT", "VALUE", "FOR"), p.accept("PREVIOUS", "VALUE", "FOR"):
		p.sequence()
		return true
	case next.isSymbol("("), next.isSymbol("."):
		return p.named(use)
	case word.isOneOf(constants):
		p.skip(1)
		return true
	case word.isWord("CLIENT") && next.isOneOf(clientRegisters):
		p.skip(2)
		return true
	}
	return p.named(use)
}

// startsShortSequence reports whether NEXTVAL FOR or PREVVAL FOR comes next. A
// column can have the same name and stand before FOR UPDATE, FOR READ ONLY or
// the FOR in SUBSTRING(A FROM NEXTVAL FOR 2).
func (p *parser) startsShortSequence(use model.DependencyType) bool {
	if !p.isShortSequence(p.next) {
		return false
	}
	f, isInside := p.inside()
	switch name := p.peekAt(2); {
	case f.afterFrom:
		return p.hasLengthAfter(p.next)
	case use == references && !isInside:
		return !name.isWord("UPDATE") && !(name.isWord("READ") && p.peekAt(3).isWord("ONLY"))
	}
	return true
}

// isShortSequence reports whether the tokens at the index can be the short form
// of a sequence. The word before is not looked at.
func (p *parser) isShortSequence(index int) bool {
	word := p.tokens[index]
	return (word.isWord("NEXTVAL") || word.isWord("PREVVAL")) && p.tokens[index+1].isWord("FOR") && p.tokens[index+2].isName()
}

// hasLengthAfter reports whether a FOR that can only stand before the length of
// SUBSTRING or OVERLAY follows in the same parentheses. The possible sequence at
// the index then needs its own FOR.
//
// The answers for the whole statement are found in one pass from its end.
// Otherwise the text would be read again for each sequence.
func (p *parser) hasLengthAfter(index int) bool {
	if p.sequences == nil {
		p.sequences = map[int]bool{}
		found := []bool{false} // for each pair of parentheses around the token
		for i := len(p.tokens) - 1; i >= 0; i-- {
			inner := len(found) - 1
			switch t := p.tokens[i]; {
			case t.isSymbol(")"):
				found = append(found, false)
			case t.isSymbol("(") && inner > 0:
				found = found[:inner]
			case t.isWord("FOR") && !p.belongsToSequence(i):
				found[inner] = true
			case found[inner] && p.isShortSequence(i):
				p.sequences[i] = true
			}
		}
	}
	return p.sequences[index]
}

// belongsToSequence reports whether the FOR at the index can be a part of a
// sequence, in the short or in the full form.
func (p *parser) belongsToSequence(index int) bool {
	before := func(distance int) token { return p.tokens[max(index-distance, 0)] }
	return p.isShortSequence(max(index-1, 0)) && !before(2).isSymbol(".") || before(1).isWord("VALUE") && (before(2).isWord("NEXT") || before(2).isWord("PREVIOUS")) || before(1).isSymbol(".")
}

// sequence reads the name of a sequence.
func (p *parser) sequence() {
	p.name()
	if p.acceptSymbol(".") || p.acceptSymbol("/") {
		p.namePart()
	}
}

// constants are operands that look like names. Most of them are special
// registers.
var constants = wordSet(`NULL DEFAULT TRUE FALSE USER SESSION_USER SYSTEM_USER CURRENT_DATE CURRENT_PATH CURRENT_SCHEMA CURRENT_SERVER
	CURRENT_TIME CURRENT_TIMESTAMP CURRENT_TIMEZONE CURRENT_USER`)

var clientRegisters = wordSet("ACCTNG APPLNAME PROGRAMID USERID WRKSTNNAME")

// literalTypes can stand before a literal.
var literalTypes = wordSet("B BX DATE G GX N TIME TIMESTAMP UX X")

// registerWords are the words of the special registers after CURRENT.
var registerWords = wordSet(`CLIENT_ACCTNG CLIENT_APPLNAME CLIENT_PROGRAMID CLIENT_USERID CLIENT_WRKSTNNAME DATE DEBUG DECFLOAT DEGREE FUNCTION
	IMPLICIT PATH SCHEMA SERVER TEMPORAL TIME TIMESTAMP TIMEZONE USER`)

// specialRegister reads a special register after CURRENT.
func (p *parser) specialRegister() {
	first := p.peek()
	if !first.isOneOf(registerWords) {
		p.damaged()
	}
	p.skip(1)
	switch first.text {
	case "TIME":
		p.accept("ZONE")
	case "TIMESTAMP":
		p.precision()
	case "DEBUG":
		p.expect("MODE")
	case "DECFLOAT":
		p.expect("ROUNDING", "MODE")
	case "FUNCTION":
		p.expect("PATH")
	case "IMPLICIT":
		p.expect("XMLPARSE", "OPTION")
	case "TEMPORAL":
		p.expect("SYSTEM_TIME")
	}
}

// precision reads the digits of a timestamp, as in CURRENT TIMESTAMP(6). The
// form CURRENT_TIMESTAMP(6) is read like a function.
func (p *parser) precision() {
	if p.peek().isSymbol("(") && p.peekAt(1).kind == tokenNumber && p.peekAt(2).isSymbol(")") {
		p.skip(3)
	}
}

// qualifiedName reads a name with at most two qualifiers.
func (p *parser) qualifiedName() (parts [3]token, count int) {
	parts[0] = p.name()
	for count = 1; p.acceptSymbol("."); count++ {
		if count == len(parts) {
			p.unsupported(unsupportedExpression)
			break
		}
		parts[count] = p.namePart()
	}
	return parts, count
}

// column reads the name of a column where nothing else is possible.
func (p *parser) column(use model.DependencyType) {
	parts, count := p.qualifiedName()
	p.addColumn(use, parts, count)
}

func (p *parser) addColumn(use model.DependencyType, parts [3]token, count int) {
	if use == unused {
		return
	}
	c := column{use: use, name: parts[count-1]}
	if count > 1 {
		c.table = parts[count-2].text
	}
	if count > 2 {
		c.schema = parts[0].text
	}
	p.columns = append(p.columns, c)
}

// named reads a column, a sequence or the start of a function call.
func (p *parser) named(use model.DependencyType) (complete bool) {
	parts, count := p.qualifiedName()
	last := parts[count-1]
	if p.peek().isSymbol("(") {
		p.skip(1)
		function := ""
		if count == 1 && last.kind == tokenWord {
			function = last.text
		}
		return p.function(function)
	}
	if count == 1 || last.kind != tokenWord || last.text != "NEXTVAL" && last.text != "CURRVAL" {
		p.addColumn(use, parts, count)
	}
	return true
}

// function reads the start of the arguments of a function. Some functions
// have arguments that are neither columns nor other expressions.
func (p *parser) function(name string) (complete bool) {
	first, next := p.peek(), p.peekAt(1)
	switch {
	case p.startsQuery(0):
		p.unsupported(unsupportedQuery)
		return true
	case strings.HasPrefix(name, "XML"), strings.HasPrefix(name, "JSON_"):
		p.unsupported(unsupportedExpression) // they have a syntax of their own
		return true
	case tableFunctions[name]:
		p.name()
		p.expectSymbol(")")
		return true
	case p.acceptSymbol(")"):
		return true
	case (name == "COUNT" || name == "COUNT_BIG") && p.acceptSymbol("*"):
		p.expectSymbol(")")
		return true
	case name == "EXTRACT":
		p.namePart()
		p.expect("FROM")
	case name == "TRIM" && first.isOneOf(trimSides) && !next.isWord("CONCAT") && (next.kind == tokenString || next.isSymbol(":") || next.isWord("FROM") || next.isName()):
		p.skip(1)
		p.accept("FROM")
	default:
		if !p.accept("DISTINCT") {
			p.accept("ALL")
		}
	}
	p.open(frameFunction, name)
	return false
}

// tableFunctions have a table as argument.
var tableFunctions = wordSet("DATAPARTITIONNAME DATAPARTITIONNUM DBPARTITIONNAME DBPARTITIONNUM HASHED_VALUE NODENAME NODENUMBER PARTITION RID RRN")

var trimSides = wordSet("B BOTH L LEADING T TRAILING")

// position is a function together with the position of an argument, from 1.
type position struct {
	function string
	argument int
}

// argumentWords are the keywords that certain arguments can be. The same words
// are names of columns everywhere else.
//
// The units of strings belong to Db2 on other systems. They follow the last
// argument that the function has on IBM i, so no column of a program for IBM i
// is taken for a unit.
var argumentWords = map[position]map[string]bool{
	{"CHAR_LENGTH", 2}: stringUnits, {"CHARACTER_LENGTH", 2}: stringUnits, {"LENGTH", 2}: stringUnits,
	{"LEFT", 3}: stringUnits, {"RIGHT", 3}: stringUnits, {"STRLEFT", 3}: stringUnits, {"STRRIGHT", 3}: stringUnits, {"POSITION", 3}: stringUnits,
	{"SUBSTRING", 4}: stringUnits, {"LOCATE", 4}: stringUnits,
	{"LOCATE_IN_STRING", 5}: stringUnits, {"INSTR", 5}: stringUnits, {"INSERT", 5}: stringUnits, {"OVERLAY", 5}: stringUnits,
	{"REGEXP_COUNT", 5}: stringUnits, {"REGEXP_LIKE", 5}: stringUnits, {"REGEXP_REPLACE", 7}: stringUnits, {"REGEXP_SUBSTR", 7}: stringUnits, {"REGEXP_INSTR", 8}: stringUnits,
	{"CHAR", 2}: dateFormats, {"VARCHAR", 2}: dateFormats, {"GRAPHIC", 2}: dateFormats, {"VARGRAPHIC", 2}: dateFormats, {"NCHAR", 2}: dateFormats, {"NVARCHAR", 2}: dateFormats,
	{"STRIP", 2}: trimSides,
}

var dateFormats = wordSet("EUR ISO JIS LOCAL USA")

var stringUnits = wordSet("CODEUNITS16 CODEUNITS32 OCTETS")

// operator reads what can follow an operand: an operator, a closing
// parenthesis or a part of a larger construct. If an operand must come next,
// wantsOperand is true. If the expression has ended, more is false.
func (p *parser) operator() (wantsOperand, more bool) {
	t := p.peek()
	f, isInside := p.inside()
	switch t.kind {
	case tokenSymbol:
		switch {
		case binaryOperators[t.text]:
			p.skip(1)
			return true, true
		case t.text == "=>":
			p.unsupported(unsupportedExpression)
		case t.text == "," && isInside && f.kind <= frameWindow:
			p.skip(1)
			argument := &p.frames[len(p.frames)-1].argument
			*argument++
			if f.kind == frameFunction && p.peek().isOneOf(argumentWords[position{f.function, *argument}]) &&
				(p.peekAt(1).isSymbol(")") || p.peekAt(1).isSymbol(",")) {
				p.skip(1)
				return false, true
			}
			return true, true
		case t.text == ")" && isInside && f.kind <= frameWindow && f.function != "CAST" && f.function != "INTERPRET":
			p.skip(1)
			p.close()
			return false, true
		}
	case tokenWord:
		if wantsOperand, found := p.wordOperator(f); found {
			return wantsOperand, true
		}
	}
	if isInside {
		p.damaged()
	}
	return false, false
}

var binaryOperators = wordSet("+ - * / ** || !! = <> != ^= ¬= < > <= >= !< !> ¬< ¬>")

// wordOperator reads a word that can follow an operand in the given frame. If
// the word does not belong to the expression, found is false.
func (p *parser) wordOperator(f frame) (wantsOperand, found bool) {
	switch {
	case p.acceptOneOf("AND", "OR", "CONCAT", "LIKE", "ESCAPE", "BETWEEN", "IN"),
		p.accept("NOT", "LIKE"), p.accept("NOT", "BETWEEN"), p.accept("NOT", "IN"):
		return true, true
	case p.accept("IS"):
		p.accept("NOT")
		if p.accept("DISTINCT", "FROM") {
			return true, true
		}
		if p.peek().isWord("JSON") {
			p.unsupported(unsupportedExpression)
		}
		if !p.acceptOneOf("NULL", "TRUE", "FALSE", "UNKNOWN") {
			p.damaged()
		}
		return false, true
	case !p.hasUnit && p.peek().isOneOf(durations):
		p.skip(1)
		p.hasUnit = true
		return false, true
	case p.accept("IGNORE", "NULLS"), p.accept("RESPECT", "NULLS"):
		return false, true
	case p.peek().isWord("OVER") && p.peekAt(1).isSymbol("("):
		p.skip(2)
		return p.window(), true
	case p.accept("WITHIN", "GROUP"):
		p.expectSymbol("(")
		return p.window(), true
	}
	switch f.kind {
	case frameFunction:
		return p.argumentWord(f.function)
	case frameWindow:
		p.sortOrder()
		return p.windowPart()
	case frameCase, frameWhen, frameThen, frameElse:
		return p.caseWord(f.kind)
	}
	return false, false
}

// durations are units of time after a number, as in CURRENT DATE + 7 DAYS.
var durations = wordSet(`YEAR YEARS MONTH MONTHS DAY DAYS HOUR HOURS MINUTE MINUTES SECOND SECONDS MICROSECOND MICROSECONDS`)

// argumentWord reads a word that separates the arguments of a function.
func (p *parser) argumentWord(function string) (wantsOperand, found bool) {
	switch {
	case (function == "CAST" || function == "INTERPRET") && p.accept("AS"):
		p.dataType()
		p.frames[len(p.frames)-1].function = "" // complete
		return false, true
	case (function == "SUBSTRING" || function == "OVERLAY") && p.accept("FROM"):
		p.frames[len(p.frames)-1].afterFrom = true
		return true, true
	case (function == "TRIM" || function == "SUBSTRING" || function == "OVERLAY") && p.acceptOneOf("FROM", "FOR", "PLACING"):
		p.frames[len(p.frames)-1].afterFrom = false
		return true, true
	case p.accept("USING"):
		if !p.peek().isOneOf(stringUnits) {
			p.damaged()
		}
		p.skip(1)
		return false, true
	case p.accept("ORDER", "BY"):
		p.frames[len(p.frames)-1].kind = frameWindow
		return true, true
	case p.peek().isWord("ON"):
		p.unsupported(unsupportedExpression) // LISTAGG(... ON OVERFLOW ...)
	}
	return false, false
}

// dataType reads the type in CAST(A AS DECIMAL(9, 2)) up to the closing
// parenthesis.
func (p *parser) dataType() {
	if p.peek().kind != tokenWord && p.peek().kind != tokenDelimited {
		p.damaged()
	}
	for depth := 0; depth > 0 || !p.peek().isSymbol(")"); p.skip(1) {
		switch t := p.peek(); {
		case t.isSymbol("("):
			depth++
		case t.isSymbol(")"):
			depth--
		case t.kind == tokenSymbol && t.text != "," && t.text != ".", t.kind == tokenEnd, t.kind == tokenInvalid, t.kind == tokenString:
			p.damaged()
			return
		}
	}
}

// window reads the start of the parentheses after OVER or WITHIN GROUP.
func (p *parser) window() (wantsOperand bool) {
	p.open(frameWindow, "")
	if p.accept("PARTITION", "BY") {
		return true
	}
	wantsOperand, found := p.windowPart()
	if !found && !p.peek().isSymbol(")") {
		p.damaged()
	}
	return wantsOperand
}

// windowPart reads ORDER BY, or the limits of the window up to its closing
// parenthesis.
func (p *parser) windowPart() (wantsOperand, found bool) {
	switch {
	case p.accept("ORDER", "BY"):
		return true, true
	case p.acceptOneOf("ROWS", "RANGE", "GROUPS"):
		for !p.peek().isSymbol(")") && p.peek().kind != tokenEnd {
			p.skip(1)
		}
	}
	return false, p.peek().isSymbol(")") || p.peek().isSymbol(",")
}

// caseWord reads a word that ends a part of CASE.
func (p *parser) caseWord(part frameKind) (wantsOperand, found bool) {
	inner := &p.frames[len(p.frames)-1]
	switch {
	case (part == frameCase || part == frameThen) && p.accept("WHEN"):
		inner.kind = frameWhen
	case part == frameWhen && p.accept("THEN"):
		inner.kind = frameThen
	case part == frameThen && p.accept("ELSE"):
		inner.kind = frameElse
	case (part == frameThen || part == frameElse) && p.accept("END"):
		p.close()
		return false, true
	default:
		return false, false
	}
	return true, true
}
