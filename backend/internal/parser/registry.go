package parser

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"legacyscope/internal/model"
)

// Func reads one source and returns its declarations and references. The text
// uses "\n" as line break. A parser accepts any text, reads no other files,
// resolves no names and does not number its diagnostics.
type Func func(file model.SourceFile, text string) model.ParsedUnit

// Registration describes a language.
type Registration struct {
	Language   model.Language
	Extensions []string // of its files, such as ".rpgle"; the case does not matter
	Parse      Func     // nil if there is no parser for the language
}

// Registry knows the languages of source files. It never changes, so it can be
// used by several goroutines.
type Registry struct {
	languages map[string]language // by extension, in lower case
}

type language struct {
	name  model.Language
	parse Func
}

// NewRegistry creates a registry. Every language and every extension can be
// registered only once, whatever the case of its letters.
func NewRegistry(registrations ...Registration) (*Registry, error) {
	r := &Registry{languages: map[string]language{}}
	isKnown := map[string]bool{} // by name, in lower case
	for _, registration := range registrations {
		name := registration.Language
		key := lower(string(name))
		switch {
		case name == "":
			return nil, errors.New("a registered language has no name")
		case isKnown[key]:
			return nil, fmt.Errorf("language %s is registered twice", name)
		case len(registration.Extensions) == 0:
			return nil, fmt.Errorf("language %s has no extensions", name)
		}
		isKnown[key] = true
		for _, extension := range registration.Extensions {
			if !isExtension(extension) {
				return nil, fmt.Errorf("language %s has the invalid extension %q", name, extension)
			}
			extension = lower(extension)
			if other, ok := r.languages[extension]; ok {
				return nil, fmt.Errorf("extension %q is registered for %s and %s", extension, other.name, name)
			}
			r.languages[extension] = language{name, registration.Parse}
		}
	}
	return r, nil
}

// Lookup returns the language of a file and the parser for it. The language is
// empty if the file is no source file. The parser is nil if there is none for
// the language. Only the last extension of the path matters; directories are
// separated by "/".
func (r *Registry) Lookup(file string) (model.Language, Func) {
	found := r.languages[lower(path.Ext(file))]
	return found.name, found.parse
}

// isExtension reports whether a file can have the extension: a dot, followed by
// ASCII letters and digits.
func isExtension(text string) bool {
	name, hasDot := strings.CutPrefix(text, ".")
	return hasDot && name != "" && strings.Trim(lower(name), "abcdefghijklmnopqrstuvwxyz0123456789") == ""
}

// lower changes only ASCII letters. Unicode has other letters whose lower case
// is an ASCII letter, and they must not match.
func lower(text string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, text)
}
