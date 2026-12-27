package lexer

import (
	"strings"
	"unicode/utf8"
)

// Format is the source format of a file.
type Format string

const (
	FormatFree          Format = "FULLY_FREE"
	FormatColumnLimited Format = "COLUMN_LIMITED"
)

// DetectFormat returns the format of a source. It is fully free-form only if
// the first line consists of **FREE, starting in column 1.
func DetectFormat(source string) Format {
	line, _, _ := strings.Cut(source, "\n")
	if strings.EqualFold(trimBlanks(line), "**FREE") && strings.HasPrefix(line, "**") {
		return FormatFree
	}
	return FormatColumnLimited
}

// lineKind says how a physical line is read.
type lineKind int

const (
	lineCode lineKind = iota
	lineBlank
	lineComment
	lineDirective
	lineFixed // fixed-format line of a column-limited source
	lineData  // start of the compile-time data, which ends the code
)

// nextLine moves to the readable part of the next physical line, which ends at
// l.end. It returns false, and moves nowhere, if there is no other line.
func (l *lexer) nextLine() bool {
	if l.next < 0 {
		return false
	}
	start := Position{Offset: l.next, Line: l.pos.Line + 1, Column: 1}
	line := l.source[l.next:]
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
		l.next += i + 1
	} else {
		l.next = -1
	}
	l.pos = start
	l.end = start.Offset + len(line)

	switch {
	case start.Line == 1 && l.format == FormatFree:
		l.kind = lineDirective // **FREE
	case isDataMarker(line):
		l.kind = lineData
	case l.format == FormatFree:
		l.kind = lineCode
		if isDirective(trimLeft(line)) {
			l.kind = lineDirective // blanks before it can belong to a continued literal
		}
	default:
		l.classifyColumns(line)
	}
	return true
}

// classifyColumns reads a line of a column-limited source: columns 1 to 5 and
// everything after column 80 are ignored, and free-form code needs blanks in
// columns 6 and 7.
func (l *lexer) classifyColumns(line string) {
	column6, column7 := columnOffset(line, 6), columnOffset(line, 7)
	column8, column81 := columnOffset(line, 8), columnOffset(line, 81)
	text := line[column6:column81]
	from7 := trimLeft(line[column7:column81])

	l.end = l.pos.Offset + column81
	switch {
	case trimBlanks(text) == "":
		l.kind = lineBlank
	case strings.HasPrefix(line[column7:column81], "*"), strings.HasPrefix(trimLeft(text), "//"):
		l.kind = lineComment
	case isDirective(from7):
		l.kind = lineDirective
		l.advance(column7)
		l.skipBlanks()
	case trimBlanks(line[column6:column8]) == "":
		l.kind = lineCode
		l.advance(column8)
	default:
		l.kind = lineFixed
		l.advance(column6)
		l.skipBlanks()
	}
}

// columnOffset returns the byte offset of a column, or the length of the line
// if the line is shorter.
func columnOffset(line string, column int) int {
	offset := 0
	for range column - 1 {
		if offset == len(line) {
			break
		}
		_, size := utf8.DecodeRuneInString(line[offset:])
		offset += size
	}
	return offset
}

// isDataMarker reports whether a line starts compile-time data, a file
// translation table or an alternate collating sequence.
func isDataMarker(line string) bool {
	rest, ok := strings.CutPrefix(line, "**")
	if !ok {
		return false
	}
	word := rest[:identifierLength(rest)]
	if word == "" {
		return rest == "" || trimLeft(rest) != rest
	}
	return strings.EqualFold(word, "CTDATA") || strings.EqualFold(word, "FTRANS") || strings.EqualFold(word, "ALTSEQ")
}
