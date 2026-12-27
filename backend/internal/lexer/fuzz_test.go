package lexer

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func addSeeds(f *testing.F) {
	for _, source := range readSamples(f) {
		f.Add(source)
	}
	for _, code := range []string{
		"", "'", "'a+\n'", "'a+\nb", "a...\nb", "exec sql", "exec sql '\"/*--//;", "exec sql /*\n*/;", "exec sql 'a+\n';", "/copy '//", "** x", "%", "*", "**=",
		"exec sql /* a /* ; */ ' */ b;", "exec sql /* /* */ ;", "exec sql '/*' */* ;\nexec sql /* ; */ a;", "exec sql /* ;/*/*/ */*/* ; */*/;", "a...\n\n// b\nc", "'a+\n\n// b'\nc'", "'a-\ny = 'b'", "?%a ?*b ?", "a...\ndcl-s", "x =\ndcl-s // a\n\ny ind;", "x =\ndcl-s\n/copy b\n", "x =\ndcl-s\n+ y;",
		"x = a *b*c ** *d;", "1.2E-3,4", "end-ds dcl-s", "dcl-proc\nend-proc;", "dcl-ds // a\n\n/copy b\nEnd-DS;", "ctl-opt ? dcl-pi *n end-pi;", "y = f(\nend-proc // a\n b...\n c;", "y = (\nend-proc\n/copy a\n;", "\xff\x00\u2028", "\r\t\v",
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

// FuzzLogicalValues writes a value as a literal that continues on another
// line, and checks that the lexer reads the same value back.
func FuzzLogicalValues(f *testing.F) {
	for _, value := range []string{"", "IBM", "O'Brien", "''", "a + b", "a  b-", "Größe 日本", "http://a", "/copy b", "dcl-s x", "a...b", "\xff'"} {
		for layout := range uint8(8) {
			f.Add(value, uint8(len(value)/2), layout)
		}
	}
	f.Fuzz(func(t *testing.T, value string, position, layout uint8) {
		value = strings.ReplaceAll(value, "\n", " ")
		at := int(position) % (len(value) + 1)
		for at < len(value) && !utf8.RuneStart(value[at]) {
			at++
		}
		first, second := value[:at], value[at:]
		sign, between := "+", "\n"
		if layout&1 != 0 {
			sign = "-"
		} else if second != trimLeft(second) {
			t.Skip("blanks after + are not part of the value")
		}
		if strings.HasPrefix(trimLeft(second), "//") {
			t.Skip("this line would be a comment")
		}
		source, indent, limited := freeLine, "", layout&4 != 0
		if layout&2 != 0 {
			between = "\n\n  // it's; +\n\n"
		}
		if limited {
			source, indent = "", "12345  "
			between = strings.ReplaceAll(between, "\n  ", "\n12345  ")
		}
		if sign == "+" {
			indent += "   "
		}
		escape := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
		start, end := "       '"+escape(first)+sign, indent+escape(second)+"'"
		if limited {
			if utf8.RuneCountInString(start) > 80 || utf8.RuneCountInString(end) > 80 {
				t.Skip("the line is too long")
			}
			if isDirective(trimLeft(end[len("12345  "):])) {
				t.Skip("a directive ends the literal")
			}
			start += strings.Repeat(" ", 80-utf8.RuneCountInString(start)) + "'ignored"
		} else if isDataMarker(end) {
			t.Skip("this line would end the code")
		}
		source += start + between + end + ";"

		result := Tokenize(source)
		checkInvariants(t, source, result)
		if len(result.Errors) != 0 {
			t.Fatalf("%q: %s", source, describeErrors(result.Errors))
		}
		prefix, got := result.Literal(firstToken(t, result, TokenString))
		if prefix != "" || got != value {
			t.Fatalf("%q: got %q, %q, want %q", source, prefix, got, value)
		}

		// The same text as a name, split wherever a name can be split.
		if identifierLength(value) != len(value) || identifierLength(second) == 0 || first == "" || limited && len(value) > 60 {
			return
		}
		source = strings.TrimSuffix(freeLine, strings.Repeat(freeLine, int(layout&4/4))) + "       " + first + "..." + between + "         " + second + ";"
		result = Tokenize(source)
		if token := result.Tokens[len(result.Tokens)-3]; result.Name(token) != value {
			t.Fatalf("%q: got %q, want %q", source, result.Name(token), value)
		}
	})
}
