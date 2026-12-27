package lexer

import (
	"strings"
	"testing"
)

// The index must give the same end for every comment as a search from its
// start. This is checked for all texts of a small size.
func TestCommentIndex(t *testing.T) {
	const size = 9
	for _, layout := range []struct{ name, start, lineBreak string }{
		{"fully free", freeLine, "\n"},
		{"column-limited", "       ", "\n       "},
		{"fixed-format lines in between", "       ", "\n     C x\n       "},
	} {
		t.Run(layout.name, func(t *testing.T) {
			for n := range 19683 { // 3 to the power of size
				var text strings.Builder
				for range size {
					text.WriteString([]string{"/", "*", layout.lineBreak}[n%3])
					n /= 3
				}
				checkCommentIndex(t, layout.start+text.String())
			}
		})
	}
}

func checkCommentIndex(t *testing.T, source string) {
	t.Helper()
	l := &lexer{source: source, format: DetectFormat(source)}
	if l.format == FormatFree {
		l.nextLine()
	}
	for l.nextLine() {
		if l.kind == lineData {
			return
		}
		line, text := l.cursor, l.rest()
		for i := range text {
			if l.kind != lineCode || !strings.HasPrefix(text[i:], "/*") {
				continue
			}
			l.advance(i)
			start := l.cursor
			found := l.findCommentEnd()
			want := l.cursor
			if !found {
				want = start
			}
			l.cursor = start
			if start.pos.Offset >= l.comments.end {
				l.comments = l.indexComments() // also if the first comment has an end
				l.cursor = start
			}
			if got := l.skipSQLComment(); got != found || l.cursor != want {
				t.Fatalf("%q, offset %d: got %v and %+v, want %v and %+v", source, start.pos.Offset, got, l.cursor, found, want)
			}
			l.cursor = line
		}
	}
}
