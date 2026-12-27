package lexer

import (
	"reflect"
	"strings"
	"testing"
)

func addSeeds(f *testing.F) {
	for _, source := range readSamples(f) {
		f.Add(source)
	}
	for _, code := range []string{
		"", "'", "'a+\n'", "'a+\nb", "a...\nb", "exec sql", "exec sql '\"/*--//;", "exec sql /*\n*/;", "exec sql 'a+\n';", "/copy '//", "** x", "%", "*", "**=",
		"exec sql /* a /* ; */ ' */ b;", "exec sql /* /* */ ;", "exec sql '/*' */* ;\nexec sql /* ; */ a;", "exec sql /* ;/*/*/ */*/* ; */*/;", "a...\n\n// b\nc", "'a+\n\n// b'\nc'", "'a-\ny = 'b'", "?%a ?*b ?", "a...\ndcl-s",
		"x = a *b*c ** *d;", "1.2E-3,4", "end-ds dcl-s", "\xff\x00\u2028", "\r\t\v",
	} {
		f.Add(freeLine + code)
		f.Add("       " + code)
	}
}

// FuzzLexer checks that any text is tokenized within its bounds and that
// nothing is dropped silently.
func FuzzLexer(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, source string) {
		result := Tokenize(source)
		checkInvariants(t, source, result)
		invalid := 0
		for _, token := range result.Tokens {
			if token.Kind == TokenInvalid {
				invalid++
			}
		}
		if invalid > len(result.Errors) {
			t.Errorf("%q: %d invalid tokens, but only %d errors", source, invalid, len(result.Errors))
		}
		if result.Format != FormatFree || len(result.Errors) != 0 {
			return
		}
		// Text without a token can only be blank or a comment.
		offset := 0
		for _, token := range result.Tokens {
			for line := range strings.Lines(source[offset:token.Start.Offset]) {
				if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "//") {
					t.Fatalf("%q: no token for %q", source, line)
				}
			}
			offset = token.End.Offset
			if token.Kind == TokenDirective && strings.HasPrefix(token.Lexeme, "**") && offset > len(freeLine) {
				return // compile-time data follows
			}
		}
	})
}

// FuzzTokenPositions checks the positions again after text was added before
// and after the code: tokens must not depend on their absolute position.
func FuzzTokenPositions(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, source string) {
		first := Tokenize(source)
		checkInvariants(t, source, first)
		if second := Tokenize(source); !reflect.DeepEqual(first, second) {
			t.Fatalf("%q: two runs differ\n%+v\n%+v", source, first, second)
		}
		code, ok := strings.CutPrefix(source, freeLine)
		if !ok {
			return
		}
		const added = "// é\n\n"
		moved := Tokenize(freeLine + added + code)
		if len(moved.Tokens) != len(first.Tokens) || len(moved.Errors) != len(first.Errors) {
			t.Fatalf("%q: adding a comment changes the tokens", source)
		}
		for i, token := range moved.Tokens[1:] {
			original := first.Tokens[i+1]
			for _, position := range []*Position{&token.Start, &token.End} {
				position.Offset -= len(added)
				position.Line -= 2
			}
			if token != original {
				t.Fatalf("%q: got %+v, want %+v", source, token, original)
			}
		}
	})
}
