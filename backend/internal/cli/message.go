package cli

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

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
