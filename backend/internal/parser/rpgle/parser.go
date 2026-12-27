package rpgle

import (
	"cmp"
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

const (
	malformedDeclaration = "The declaration contains something that cannot belong to it."
	missingName          = "The declaration has no name."
	memberOutside        = "The statement is only allowed inside another declaration."

	unsupportedFreeForm     = "Only declarations in free form are supported in column-limited files."
	unsupportedEnumeration  = "Enumerations are not supported."
	unsupportedNesting      = "Data structures nested deeper than 30 levels are not supported."
	unsupportedOverload     = "Overloaded prototypes are not supported."
	unsupportedFile         = "The file has a device or keyword that is not supported."
	nativeFile              = "Record operations on this file are not analyzed."
	unsupportedExternalName = "The external name has a form that is not supported."
)

// Parse reads the declarations and references of one RPGLE source. The text
// must use "\n" as line break, as the source scanner returns it. Parse accepts
// any text, reads no other files and resolves no names. The diagnostics of the
// result are not numbered.
func Parse(file model.SourceFile, text string) model.ParsedUnit {
	p := parse(file.Path, text)
	return model.ParsedUnit{
		Path:         file.Path,
		Declarations: p.declarations,
		References:   p.sortedReferences(),
		Diagnostics:  p.diagnostics,
		CopybookOnly: p.limited,
	}
}

type parser struct {
	file    string
	text    string
	source  lexer.Result // with the original spelling; the statements contain logical names
	limited bool         // column-limited source, in which only some declarations are supported

	problems []model.Diagnostic // of the damaged and fixed-format statements that are still to come
	blocks   []block            // open blocks, the innermost last
	lastLine int                // where the last statement that is not a directive ends

	declarations []model.Declaration
	diagnostics  []model.Diagnostic
	unsupported  int // index after the diagnostic of the last block of unsupported lines; 0 if there is none
	code         []scopedStatement
	references   []foundReference
}

// scopedStatement is an undamaged RPGLE statement that is not a declaration.
// These statements are searched for calls.
type scopedStatement struct {
	statement
	Scope []string // names of the enclosing declarations
	Owner int      // number of the enclosing declaration
}

func parse(file, text string) *parser {
	source := lexer.Tokenize(text)
	statements, diagnostics := split(file, withLogicalNames(source))
	p := &parser{
		file: file, text: text, source: source, limited: source.Format == lexer.FormatColumnLimited,
		declarations: []model.Declaration{}, diagnostics: []model.Diagnostic{},
	}
	for _, d := range diagnostics {
		if d.Code == model.DiagnosticConditionalCompilation {
			p.diagnostics = append(p.diagnostics, d)
		} else {
			p.problems = append(p.problems, d)
		}
	}
	for _, s := range statements {
		p.add(s)
	}
	for len(p.blocks) > 0 {
		p.closeUnfinished()
	}
	for _, s := range p.code {
		p.addCalls(s)
	}
	slices.SortStableFunc(p.diagnostics, func(a, b model.Diagnostic) int {
		return cmp.Compare(a.Location.StartLine, b.Location.StartLine)
	})
	return p
}

// add processes the next statement of the file.
func (p *parser) add(s statement) {
	var problem []model.Diagnostic
	if s.Kind == statementInvalid || s.Kind == statementFixed {
		problem, p.problems = p.problems[:1], p.problems[1:]
	}
	switch s.Kind {
	case statementDirective:
		p.addInclude(s)
		return
	case statementRPG, statementInvalid:
		// A statement without a semicolon contains the one after it.
		for len(s.Tokens) > 0 {
			s.Location = p.locate(s.Tokens)
			s.Tokens = p.addRPG(s, problem)
		}
	default: // SQL and fixed-format lines
		p.closeBefore("", s)
		if p.limited {
			p.addUnsupported(s)
		} else {
			p.addSQL(s)
		}
	}
	p.lastLine = s.Location.EndLine
}

// addRPG processes the RPGLE statement at the start of s and returns the
// tokens after it. If the statement is damaged, problem describes that.
func (p *parser) addRPG(s statement, problem []model.Diagnostic) (rest []lexer.Token) {
	first := s.Tokens[0]
	if first.Kind == lexer.TokenSemicolon {
		return nil
	}
	word := ""
	if first.Kind == lexer.TokenKeyword {
		word = strings.ToLower(first.Lexeme)
	}
	p.closeBefore(word, s)
	inside := blockNone
	if len(p.blocks) > 0 {
		inside = p.blocks[len(p.blocks)-1].kind
	}
	isMember := word == "" && inside != blockNone && inside != blockProcedure
	if p.limited && !isMember && !limitedKeywords[word] {
		p.addUnsupported(s)
		return nil
	}
	p.diagnostics = append(p.diagnostics, problem...)

	if inside == blockEnumeration && (isMember || word == "dcl-c") {
		return nil
	}
	if kind, ok := endKeywords[word]; ok {
		return p.addEnd(s, kind)
	}
	switch word {
	case "dcl-s":
		return p.addVariable(s)
	case "dcl-c":
		return p.addConstant(s)
	case "dcl-f":
		return p.addFile(s)
	case "dcl-ds":
		return p.addDataStructure(s)
	case "dcl-pr":
		return p.addPrototype(s)
	case "dcl-pi":
		return p.addInterface(s)
	case "dcl-proc":
		return p.addProcedure(s)
	case "dcl-enum":
		return p.addEnumeration(s)
	case "dcl-subf", "dcl-parm":
		return p.addMember(s, inside)
	}
	if isMember {
		return p.addMember(s, inside)
	}
	return p.addCode(s)
}

// limitedKeywords start the statements that are supported in column-limited
// sources.
var limitedKeywords = map[string]bool{
	"dcl-s": true, "dcl-c": true, "dcl-ds": true, "dcl-subf": true, "end-ds": true, "dcl-pr": true, "dcl-parm": true, "end-pr": true,
}

// keep stores a statement that can contain calls.
func (p *parser) keep(s statement) {
	if scope, owner, known := p.scope(); known {
		p.code = append(p.code, scopedStatement{statement: s, Scope: scope, Owner: owner})
	}
}

// addUnsupported reports a statement of a column-limited source. Statements on
// consecutive lines get one diagnostic together.
func (p *parser) addUnsupported(s statement) {
	message := unsupportedFreeForm
	if s.Kind == statementFixed {
		message = unsupportedFixedFormat
	}
	if p.unsupported > 0 {
		last := &p.diagnostics[p.unsupported-1]
		if s.Location.StartLine <= last.Location.EndLine+1 {
			last.Location.EndLine = s.Location.EndLine
			if message == unsupportedFreeForm {
				last.Message = message
			}
			return
		}
	}
	p.report(model.DiagnosticUnsupportedSyntax, s.Location, message)
	p.unsupported = len(p.diagnostics)
}

func (p *parser) report(code model.DiagnosticCode, location model.SourceLocation, message string) {
	p.diagnostics = append(p.diagnostics, newDiagnostic(p.file, code, location, message))
}

func (p *parser) locate(tokens []lexer.Token) model.SourceLocation {
	return locate(p.file, tokens)
}
