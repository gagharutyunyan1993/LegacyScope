package lexer

import (
	"slices"
	"strings"
)

// maxWastedSearch limits how many bytes are searched in vain for the end of
// comments. Real sources stay far below it; it only stops damaged text from
// taking quadratic time. After that, comments are treated as unterminated.
const maxWastedSearch = 32 << 20

// execSQLLength returns the length of EXEC SQL at the start of text, or 0. Both
// words must be on one line.
func execSQLLength(text string) int {
	exec := identifierLength(text)
	if !strings.EqualFold(text[:exec], "exec") {
		return 0
	}
	sql := trimLeft(text[exec:])
	length := identifierLength(sql)
	if !strings.EqualFold(sql[:length], "sql") {
		return 0
	}
	return len(text) - len(sql) + length
}

// scanSQL reads an embedded SQL statement up to its semicolon. The length is
// that of EXEC SQL. Semicolons in literals, delimited names and comments do not
// end the statement.
func (l *lexer) scanSQL(length int) {
	start := l.pos
	l.advance(length)
	end := l.pos // after the last character that is neither blank nor a comment
	for {
		for l.skipBlanks(); l.pos.Offset < l.end; l.skipBlanks() {
			rest := l.rest()
			switch {
			case rest[0] == ';':
				l.advance(1)
				l.emit(TokenSQLBlock, start, l.pos)
				return
			case strings.HasPrefix(rest, "--"), strings.HasPrefix(rest, "//"):
				l.advance(len(rest))
				continue
			case strings.HasPrefix(rest, "/*"):
				if l.skipSQLComment() {
					continue
				}
				l.fail(ErrorUnterminatedComment, l.pos, l.after(2))
				l.advance(2)
			case rest[0] == '\'':
				l.skipSQLQuoted("+")
			case rest[0] == '"':
				l.skipSQLQuoted("")
			default:
				l.advance(plainSQLLength(rest))
			}
			end = l.pos
		}
		saved := l.cursor
		if !l.nextSQLLine() || l.startsStatement() {
			l.cursor = saved
			break
		}
	}
	l.emit(TokenSQLBlock, start, end)
	l.fail(ErrorUnterminatedSQL, start, end)
}

// plainSQLLength returns how much of text has no special meaning. It is at
// least one character.
func plainSQLLength(text string) int {
	if i := strings.IndexAny(text[1:], " \t;'\"-/"); i >= 0 {
		return i + 1
	}
	return len(text)
}

// skipSQLQuoted moves over a literal or a delimited name. A quote without an
// end is reported and otherwise ignored, so that the next semicolon ends the
// statement.
func (l *lexer) skipSQLQuoted(continuations string) {
	if !l.skipQuoted(continuations) {
		l.fail(ErrorUnterminatedString, l.pos, l.after(len(trimRight(l.rest()))))
		l.advance(1)
	}
}

// skipSQLComment moves over a comment in /* and */, which can span lines and
// contain other comments. Quotes and hyphens have no meaning in it. If the
// comment has no end, skipSQLComment returns false and moves nowhere.
func (l *lexer) skipSQLComment() bool {
	start := l.pos.Offset
	if _, open := slices.BinarySearch(l.openComments, start); open || l.wastedSearch > maxWastedSearch {
		return false
	}
	saved := l.cursor
	open := make([]int, 0, 8) // offsets of the comments that have no end yet
	for {
		rest := l.rest()
		for i := 0; i+1 < len(rest); i++ {
			switch rest[i : i+2] {
			case "/*":
				open = append(open, l.pos.Offset+i)
				i++
			case "*/":
				open = open[:len(open)-1]
				i++
				if len(open) == 0 {
					l.advance(i + 1)
					return true
				}
			}
		}
		if !l.nextSQLLine() {
			// The comments inside this one are read again as part of the damaged
			// statement or of later ones. Remember which of them have no end, so that
			// the rest of the text is not searched for each of them.
			l.openComments = slices.Clone(open)
			l.wastedSearch += l.end - start
			l.cursor = saved
			return false
		}
	}
}

// nextSQLLine moves to the next line that can belong to an SQL statement. It
// returns false if there is none; the cursor is then undefined.
func (l *lexer) nextSQLLine() bool {
	for l.nextLine() {
		switch l.kind {
		case lineCode:
			return true
		case lineDirective:
			return l.format == FormatFree // the text only looks like a directive
		case lineFixed, lineData:
			return false
		}
	}
	return false
}

// after returns the position the given number of bytes further in this line.
func (l *lexer) after(length int) Position {
	saved := l.cursor
	l.advance(length)
	position := l.pos
	l.cursor = saved
	return position
}
