package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// checkChangelog makes sure that the changelog has exactly one section for the
// version, with a date and a description. Examples and comments do not count.
func checkChangelog(version, changelog string) error {
	name := "[" + version + "]"
	found, date := 0, ""
	isInside, isDescribed := false, false
	var text visibleText
	for line := range strings.Lines(changelog) {
		level, title, content := text.read(strings.TrimRight(line, "\r\n"))
		if level == 1 || level == 2 {
			rest, isSection := strings.CutPrefix(title, name)
			if isInside = level == 2 && isSection; isInside {
				found++
				date = rest
			}
		} else if isInside && strings.TrimSpace(content) != "" {
			isDescribed = true
		}
	}
	heading := "## " + name
	day, hasDay := strings.CutPrefix(date, " - ")
	_, err := time.Parse(time.DateOnly, day)
	switch {
	case found == 0:
		return fmt.Errorf("CHANGELOG.md has no section %q", heading+" - YYYY-MM-DD")
	case found > 1:
		return fmt.Errorf("CHANGELOG.md has %d sections %q", found, heading)
	case !hasDay || err != nil:
		return fmt.Errorf("the section %q in CHANGELOG.md has no valid date: %q", heading, date)
	case !isDescribed:
		return fmt.Errorf("the section %q in CHANGELOG.md is empty", heading)
	}
	return nil
}

// visibleText reads Markdown line by line and knows what is an example or a
// comment. It is no complete parser: it knows what a changelog needs, and in
// doubt it does not see a heading, because then the release is refused.
type visibleText struct {
	fence     string // the characters that have opened a block of code
	column    int    // where this block begins if it is in a list item, otherwise 0
	isComment bool   // inside of <!-- -->
}

var (
	heading    = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)
	fence      = regexp.MustCompile("^(`{3,}|~{3,})(.*)$")
	listMarker = regexp.MustCompile(`^(?:[-+*]|[0-9]{1,9}[.)])`)
	indented   = regexp.MustCompile(`^ {0,3}(?: |\t)`)
	codeInLine = regexp.MustCompile("`+[^`]*`+")
)

// read returns the level and the title of a heading, or the level 0 and the
// part of the line that a reader sees. A heading has no such part.
func (v *visibleText) read(line string) (level int, title, content string) {
	if v.fence != "" {
		column, text := skipSpace(line, 0)
		if text == "" || column >= v.column {
			// The end has at least as many of the same characters, and nothing else.
			end := fence.FindStringSubmatch(text)
			if end != nil && column <= v.column+3 && strings.HasPrefix(end[1], v.fence) && strings.TrimSpace(end[2]) == "" {
				v.fence = ""
				return 0, "", ""
			}
			return 0, "", line
		}
		// The list item ends here, and the block with it. Another one can begin.
	}
	if !v.isComment {
		if v.fence, v.column = openFence(line); v.fence != "" {
			return 0, "", ""
		}
		if h := heading.FindStringSubmatch(line); h != nil {
			v.removeComments(line) // one can begin here and go on in the next line
			return len(h[1]), strings.TrimSpace(h[2]), ""
		}
		if indented.MatchString(line) {
			return 0, "", line // code
		}
	}
	return 0, "", v.removeComments(line)
}

// removeComments returns the line without comments. A comment can begin in one
// line and end in another one.
func (v *visibleText) removeComments(line string) string {
	var visible strings.Builder
	for {
		if v.isComment {
			_, rest, hasEnd := strings.Cut(line, "-->")
			if !hasEnd {
				return visible.String()
			}
			v.isComment = false
			line = rest
		}
		// In code, for example `<!--`, no comment begins.
		searched := codeInLine.ReplaceAllStringFunc(line, func(code string) string { return strings.Repeat("x", len(code)) })
		start := strings.Index(searched, "<!--")
		if start < 0 {
			visible.WriteString(line)
			return visible.String()
		}
		visible.WriteString(line[:start])
		line = line[start+len("<!"):] // "<!-->" is a complete comment
		v.isComment = true
	}
}

// openFence returns the characters that open a block of code in this line, or
// nothing. The block can begin directly behind the marks of list items; then its
// column is where it begins, and lines before this column do not belong to it.
func openFence(line string) (mark string, column int) {
	at, text := skipSpace(line, 0)
	for gap := at; gap <= 3; {
		if open := fence.FindStringSubmatch(text); open != nil {
			if open[1][0] == '`' && strings.Contains(open[2], "`") {
				return "", 0 // code in a line
			}
			return open[1], column
		}
		marker := listMarker.FindString(text)
		if marker == "" {
			return "", 0
		}
		end := at + len(marker)
		at, text = skipSpace(text[len(marker):], end)
		if at == end {
			return "", 0
		}
		gap, column = at-end-1, at // the first space belongs to the mark
	}
	return "", 0
}

// skipSpace returns the text without the space before it, and the column where
// it begins. A tab leads to the next multiple of four.
func skipSpace(text string, column int) (int, string) {
	for i, c := range []byte(text) {
		switch c {
		case ' ':
			column++
		case '\t':
			column += 4 - column%4
		default:
			return column, text[i:]
		}
	}
	return column, ""
}
