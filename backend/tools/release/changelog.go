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
	isComment bool   // inside of <!-- -->
}

var (
	heading    = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*))?$`)
	fence      = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")
	indented   = regexp.MustCompile(`^ {0,3}(?: |\t)`)
	codeInLine = regexp.MustCompile("`+[^`]*`+")
)

// read returns the level and the title of a heading, or the level 0 and the
// part of the line that a reader sees. A heading has no such part.
func (v *visibleText) read(line string) (level int, title, content string) {
	mark := fence.FindStringSubmatch(line)
	if v.fence != "" {
		// The end has at least as many of the same characters, and nothing else.
		if mark != nil && strings.HasPrefix(mark[1], v.fence) && strings.TrimSpace(mark[2]) == "" {
			v.fence = ""
			return 0, "", ""
		}
		return 0, "", line
	}
	if !v.isComment {
		if mark != nil && (mark[1][0] == '~' || !strings.Contains(mark[2], "`")) {
			v.fence = mark[1]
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
