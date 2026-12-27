package rpgle

import (
	"path"
	"slices"
	"strings"
	"unicode"

	"legacyscope/internal/model"
)

const (
	missingFile = "The directive does not name a file."

	// defaultSourceFile contains a member that is given without a file.
	defaultSourceFile = "QRPGLESRC"
)

// addInclude adds a reference for /copy and /include. Other directives are
// ignored.
func (p *parser) addInclude(s statement) {
	directive, argument := cutBlank(s.Tokens[0].Lexeme)
	if !strings.EqualFold(directive, "/copy") && !strings.EqualFold(directive, "/include") {
		return
	}
	name, isPath := includeName(argument)
	patterns := pathPatterns(path.Dir(p.file), name)
	if !isPath {
		patterns = memberPatterns(name)
	}
	if patterns == nil {
		p.report(model.DiagnosticSyntaxError, s.Location, missingFile)
		return
	}
	// In a procedure without a readable name, the program or the copybook is the
	// next owner that is known.
	scope, owner, _ := p.owner()
	p.refer(s.Tokens[0], model.Reference{
		Type: model.DependencyIncludes, TargetKind: model.TargetFile, Scope: scope, Owner: owner, Location: s.Location,
		Name: model.NameExpression{Kind: model.NameLiteral, Text: strings.Clone(name)}, PathPatterns: patterns,
	})
}

// includeName reads the name of a file from the text after a directive, and
// says whether it is a path or a member. The name ends at a blank, everything
// after that is a comment. A path can also be in quotes. It is then used as it
// is, and only a blank can follow the closing quote. The result is empty if
// there is no name.
func includeName(argument string) (name string, isPath bool) {
	if argument != "" && (argument[0] == '\'' || argument[0] == '"') {
		text, after, closed := strings.Cut(argument[1:], argument[:1])
		if comment := strings.TrimLeftFunc(after, unicode.IsSpace); !closed || after != "" && comment == after {
			return "", true
		}
		return text, true
	}
	name, _ = cutBlank(argument)
	return name, !strings.Contains(name, ",") && strings.ContainsAny(name, `./\`)
}

// memberPatterns returns the patterns for LIBRARY/FILE,MEMBER in order of
// preference. The library and the file can be left out. The result is nil if
// the name has another form.
func memberPatterns(name string) []string {
	source, member, found := strings.Cut(name, ",")
	if !found {
		source, member = defaultSourceFile, name
	}
	library, file, found := strings.Cut(strings.ReplaceAll(source, `\`, "/"), "/")
	if !found {
		library, file = "*LIBL", source
	}
	if !isFileName(file) || !isFileName(member) || strings.Contains(member, ",") {
		return nil
	}
	pattern := "**/" + file + "/" + member + ".*"
	if strings.EqualFold(library, "*LIBL") || strings.EqualFold(library, "*CURLIB") {
		return []string{pattern}
	}
	if !isFileName(library) {
		return nil
	}
	return []string{"**/" + library + "/" + file + "/" + member + ".*", pattern}
}

// pathPatterns returns the patterns for a path in order of preference. It is
// relative to the project root or to the given directory. Places outside of
// the project are left out, so the result can be empty. It is nil if the path
// does not end with the name of a file.
func pathPatterns(directory, name string) []string {
	name = strings.ReplaceAll(name, `\`, "/")
	if !isFileName(name[strings.LastIndexByte(name, '/')+1:]) || strings.Contains(name, "*") {
		return nil
	}
	directories := []string{"", directory}
	if path.IsAbs(name) {
		// The root of the project stands for the root of the file system.
		name, directories = path.Clean(name)[1:], directories[:1]
	}
	suffixes := []string{""}
	if path.Ext(name) == "" {
		suffixes = []string{"", ".rpgle", ".rpgleinc"}
	}
	patterns := []string{}
	for _, directory := range directories {
		full := path.Join(directory, name)
		if strings.HasPrefix(full, "../") {
			continue
		}
		for _, suffix := range suffixes {
			if pattern := full + suffix; !slices.Contains(patterns, pattern) {
				patterns = append(patterns, pattern)
			}
		}
	}
	return patterns
}

// isFileName reports whether a text can be the name of one file, member or
// library. Wildcards are not allowed, because the text becomes a part of a
// pattern.
func isFileName(text string) bool {
	return strings.TrimSpace(text) != "" && text != "." && text != ".." && !strings.ContainsAny(text, `/\*`)
}

// cutBlank splits a text at its first blank and removes the blanks around
// the second part.
func cutBlank(text string) (first, rest string) {
	end := strings.IndexFunc(text, unicode.IsSpace)
	if end < 0 {
		return text, ""
	}
	return text[:end], strings.TrimSpace(text[end:])
}
