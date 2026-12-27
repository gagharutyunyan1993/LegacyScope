package rpgle

import (
	"cmp"
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// split groups the tokens of a file into statements, sorted by their start.
// Every token except TokenEOF belongs to exactly one statement. A directive is
// always a statement of its own, even if it lies inside another one, which
// then comes first.
//
// Every damaged statement gets one SYNTAX_ERROR, and every unbroken block of
// fixed-format lines one UNSUPPORTED_SYNTAX.
func split(file string, source lexer.Result) ([]statement, []model.Diagnostic) {
	s := splitter{file: file, tokens: source.Tokens, errors: source.Errors}
	for i := 0; s.tokens[i].Kind != lexer.TokenEOF; {
		i = s.next(i)
	}
	return s.statements, s.diagnostics
}

type splitter struct {
	file   string
	tokens []lexer.Token
	errors []lexer.Error // those that no statement contains yet

	statements  []statement
	diagnostics []model.Diagnostic
	conditional bool // CONDITIONAL_COMPILATION was reported
}

// next adds the statement that starts at token i, together with the directives
// inside it, and returns the index of the token after it.
func (s *splitter) next(i int) int {
	switch s.tokens[i].Kind {
	case lexer.TokenDirective:
		s.addDirective(i)
		return i + 1
	case lexer.TokenFixedLine:
		end := i + 1
		for s.tokens[end].Kind == lexer.TokenFixedLine && s.tokens[end].Start.Line == s.tokens[end-1].Start.Line+1 {
			end++
		}
		location := s.add(statementFixed, s.tokens[i:end:end])
		s.report(model.DiagnosticUnsupportedSyntax, location, unsupportedFixedFormat)
		return end
	}

	kind := statementRPG
	end, problem := i+1, ""
	if s.tokens[i].Kind == lexer.TokenSQLBlock {
		kind = statementSQL
	} else {
		end, problem = s.statementEnd(i)
	}
	if problem = cmp.Or(s.lexicalProblem(s.tokens[end-1].End.Offset), problem); problem != "" {
		kind = statementInvalid
	}

	tokens := s.tokens[i:end:end]
	mixed := slices.ContainsFunc(tokens, isDirective)
	if mixed {
		tokens = slices.DeleteFunc(slices.Clone(tokens), isDirective)
	}
	location := s.add(kind, tokens)
	if problem != "" {
		s.report(model.DiagnosticSyntaxError, location, problem)
	}
	for j := i; mixed && j < end; j++ {
		if isDirective(s.tokens[j]) {
			s.addDirective(j)
		}
	}
	return end
}

func (s *splitter) add(kind statementKind, tokens []lexer.Token) model.SourceLocation {
	location := locate(s.file, tokens)
	s.statements = append(s.statements, statement{Kind: kind, Tokens: tokens, Location: location})
	return location
}

func (s *splitter) addDirective(i int) {
	location := s.add(statementDirective, s.tokens[i:i+1:i+1])
	if !s.conditional && conditionalDirectives[strings.ToLower(strings.Fields(s.tokens[i].Lexeme)[0])] {
		s.conditional = true
		s.report(model.DiagnosticConditionalCompilation, location,
			"Conditional compilation directives are not evaluated. All branches are analyzed.")
	}
}

func (s *splitter) report(code model.DiagnosticCode, location model.SourceLocation, message string) {
	s.diagnostics = append(s.diagnostics, newDiagnostic(s.file, code, location, message))
}

const unsupportedFixedFormat = "Fixed-format code is not supported."

func newDiagnostic(file string, code model.DiagnosticCode, location model.SourceLocation, message string) model.Diagnostic {
	// The only possible error is an unknown code, and all codes here are constants.
	diagnostic, _ := model.NewDiagnostic(code, model.FileID(file), &location, message)
	return diagnostic
}

// locate returns the lines from the first to the last token.
func locate(file string, tokens []lexer.Token) model.SourceLocation {
	return model.SourceLocation{File: file, StartLine: tokens[0].Start.Line, EndLine: tokens[len(tokens)-1].End.Line}
}

func isDirective(token lexer.Token) bool {
	return token.Kind == lexer.TokenDirective
}

var conditionalDirectives = map[string]bool{
	"/if": true, "/elseif": true, "/else": true, "/endif": true, "/define": true, "/undefine": true, "/eof": true,
}
