package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"legacyscope/internal/pipeline"
)

// showNotice writes a notice as one line.
func showNotice(stderr io.Writer, n pipeline.Notice) {
	// A backslash in the path can only be a part of a name on Unix. It must not
	// look like an escaped character.
	line := fmt.Sprintf("warning: %s: %s", strings.ReplaceAll(n.Path, `\`, `\\`), n.Code)
	if n.Detail != "" {
		line += ": " + n.Detail
	}
	fmt.Fprintln(stderr, printable(line))
}

// oneLine returns the text of an error. Several reasons, which errors.Join
// writes as lines, are separated by semicolons.
func oneLine(err error) string {
	return printable(strings.ReplaceAll(err.Error(), "\n", "; "))
}

// printable replaces everything in a text that could start a new line, control
// the terminal or change the order of the text: control characters, line and
// paragraph separators, characters for the text direction, and invalid bytes.
// Names of files can contain all of them. Other Unicode characters are kept.
func printable(text string) string {
	var b strings.Builder
	for len(text) > 0 {
		r, size := utf8.DecodeRuneInString(text)
		if r == utf8.RuneError && size == 1 || unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control) {
			b.WriteString(strings.Trim(strconv.QuoteToASCII(text[:size]), `"`))
		} else {
			b.WriteString(text[:size])
		}
		text = text[size:]
	}
	return b.String()
}
