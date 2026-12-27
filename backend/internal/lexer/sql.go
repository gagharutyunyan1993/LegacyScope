package lexer

import "strings"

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

// skipSQLComment moves over a comment in /* and */, which can span lines. If
// it has no end, skipSQLComment returns false and moves nowhere.
func (l *lexer) skipSQLComment() bool {
	if l.pos.Offset < l.openComments {
		return false
	}
	saved := l.cursor
	l.advance(2)
	for {
		if i := strings.Index(l.rest(), "*/"); i >= 0 {
			l.advance(i + 2)
			return true
		}
		if !l.nextSQLLine() {
			l.openComments = l.end // later attempts would search the same text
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

// startsStatement reports whether the current line cannot belong to the SQL
// statement before it, so that the semicolon of that statement is missing.
func (l *lexer) startsStatement() bool {
	text := trimLeft(l.rest())
	return execSQLLength(text) > 0 || isDeclarationStart(text)
}

// after returns the position the given number of bytes further in this line.
func (l *lexer) after(length int) Position {
	saved := l.cursor
	l.advance(length)
	position := l.pos
	l.cursor = saved
	return position
}
