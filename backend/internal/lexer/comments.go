package lexer

import (
	"cmp"
	"slices"
	"sort"
)

// skipSQLComment moves over a comment in /* and */, which can span lines and
// contain other comments. Quotes and hyphens have no meaning in it. If the
// comment has no end, skipSQLComment returns false and moves nowhere.
func (l *lexer) skipSQLComment() bool {
	start := l.pos.Offset
	if start >= l.comments.end {
		saved := l.cursor
		if l.findCommentEnd() {
			return true
		}
		// The text after a comment without an end is read again, and it can contain
		// any number of other comments. The index answers for all of them, so that
		// the text is not searched for each one.
		l.cursor = saved
		l.comments = l.indexComments()
		l.cursor = saved
	}
	end, ok := l.comments.endOf(start)
	if !ok {
		return false
	}
	for l.end < end {
		l.nextSQLLine()
	}
	l.advance(end - l.pos.Offset)
	return true
}

// findCommentEnd moves behind the end of the comment that starts here. It
// returns false if there is none; the cursor is then undefined.
func (l *lexer) findCommentEnd() bool {
	depth := 0
	for {
		rest := l.rest()
		for i := 0; i+1 < len(rest); i++ {
			switch rest[i : i+2] {
			case "/*":
				depth++
				i++
			case "*/":
				depth--
				i++
				if depth == 0 {
					l.advance(i + 1)
					return true
				}
			}
		}
		if !l.nextSQLLine() {
			return false
		}
	}
}

// commentIndex knows the end of every SQL comment in a part of the source. It
// is only created if the source is damaged.
//
// Characters can be shared, as in "*/*": read from the left, this is the end of
// a comment, but the start of one if the asterisk before it was already read.
// Such a difference ends with the run of alternating slashes and asterisks.
type commentIndex struct {
	end   int // the index is valid for comments that start before this offset
	marks []commentMark
	ends  []commentMark // only those for "*/", sorted by depth and offset
}

// commentMark is "/*" or "*/", read from the start of its run.
type commentMark struct {
	offset int
	depth  int // number of open comments after it; relative, can be negative
	runEnd int
}

// indexComments reads the text from the current position up to the last line
// that an SQL statement starting here could reach.
func (l *lexer) indexComments() commentIndex {
	var index commentIndex
	depth := 0
	for more := true; more; more = l.nextSQLLine() {
		rest, offset := l.rest(), l.pos.Offset
		for i := 0; i < len(rest); {
			length := commentRunLength(rest[i:])
			for j := i; j+1 < i+length; j += 2 {
				if rest[j] == '/' {
					depth++
				} else {
					depth--
				}
				mark := commentMark{offset: offset + j, depth: depth, runEnd: offset + i + length}
				index.marks = append(index.marks, mark)
				if rest[j] == '*' {
					index.ends = append(index.ends, mark)
				}
			}
			i += max(length, 1)
		}
		index.end = l.end
	}
	slices.SortFunc(index.ends, compareMarks)
	return index
}

// commentRunLength returns how many slashes and asterisks alternate at the
// start of text.
func commentRunLength(text string) int {
	length := 0
	for length < len(text) && (text[length] == '/' || text[length] == '*') && (length == 0 || text[length] != text[length-1]) {
		length++
	}
	return length
}

func compareMarks(a, b commentMark) int {
	return cmp.Or(cmp.Compare(a.depth, b.depth), cmp.Compare(a.offset, b.offset))
}

// endOf returns the offset after the comment that starts at the given offset.
func (c *commentIndex) endOf(start int) (int, bool) {
	i := sort.Search(len(c.marks), func(i int) bool { return c.marks[i].offset > start }) - 1
	// The comment ends at the first "*/" that brings the depth down to the one
	// before the comment.
	mark := c.marks[i]
	wanted := commentMark{offset: start, depth: mark.depth - 1}
	if mark.offset != start {
		// The comment starts in the middle of a mark. Up to the end of the run, the
		// index has seen ends where there are starts of comments.
		seen, starts := (mark.runEnd-start-1)/2, (mark.runEnd-start)/2
		wanted.depth = mark.depth - seen - starts
	}
	i, _ = slices.BinarySearchFunc(c.ends, wanted, compareMarks)
	if i == len(c.ends) || c.ends[i].depth != wanted.depth {
		return 0, false
	}
	return c.ends[i].offset + 2, true
}
