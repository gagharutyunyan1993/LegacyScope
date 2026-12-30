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
	unit := p.unit()
	// Another file can include this one inside a declaration. Only the resolver
	// knows that. A program contains no statement that means something else there.
	hasParts := p.hasMembers || p.hasStructures && p.outside == nil
	if hasParts {
		unit.AsSubfields = new(p.inside(blockDataStructure).unit())
		unit.AsParameters = new(p.inside(blockInterface).unit())
	}
	if hasParts || p.hasConstants {
		unit.AsConstants = new(p.inside(blockEnumeration).unit())
	}
	return unit
}

func (p *parser) unit() model.ParsedUnit {
	unit := model.ParsedUnit{
		Path:         p.file,
		Declarations: p.declarations,
		References:   p.sortedReferences(),
		Diagnostics:  p.diagnostics,
		CopybookOnly: p.limited,
		Structures:   p.structures,
		Branches:     p.branches,
	}
	if !p.isConditional {
		unit.Outside, unit.Nested = p.outside, p.nested
	}
	return unit
}

type parser struct {
	file    string
	text    string
	source  lexer.Result // with the original spelling; the statements contain logical names
	limited bool         // column-limited source, in which only some declarations are supported

	statements    []statement
	branches      []model.Branch     // ParsedUnit.Branches
	found         []model.Diagnostic // by the splitter
	isConditional bool               // directives decide which statements count

	problems []model.Diagnostic // of the damaged and fixed-format statements that are still to come
	blocks   []block            // open blocks, the innermost last
	lastLine int                // where the last statement that is not a directive ends

	declarations []model.Declaration
	diagnostics  []model.Diagnostic
	unsupported  int // index after the diagnostic of the last block of unsupported lines; 0 if there is none
	code         []scopedStatement
	references   []foundReference

	// These tell whether the file can stand inside a declaration of another one.
	hasMembers    bool                  // statements outside of all declarations that can be members of one
	hasStructures bool                  // the same for data structures
	hasConstants  bool                  // the same for dcl-c, which can also be a constant of an enumeration
	outside       *model.SourceLocation // first statement that cannot stand inside a declaration
	structures    []model.Structure     // outside of procedures
	nested        *model.SourceLocation // first data structure outside of all declarations of the file
}

// scopedStatement is an undamaged RPGLE statement that is not a declaration.
// These statements are searched for calls.
type scopedStatement struct {
	statement
	Scope []string // names of the enclosing declarations
	Owner int      // number of the enclosing declaration

	isDeclaration bool // has the form of a subfield or parameter
}

func parse(file, text string) *parser {
	source := lexer.Tokenize(text)
	statements, diagnostics := split(file, withLogicalNames(source))
	p := &parser{file: file, text: text, source: source, limited: source.Format == lexer.FormatColumnLimited, statements: statements, branches: setBranches(statements), found: diagnostics}
	return p.read()
}

// inside reads the same statements again as if they stood inside a declaration
// of the given kind.
func (p *parser) inside(kind blockKind) *parser {
	// The declaration begins and ends in another file, so nothing here ends it.
	around := block{kind: kind, isAround: true, canNest: true, scope: []string{}}
	again := &parser{file: p.file, text: p.text, source: p.source, limited: p.limited, statements: p.statements, branches: p.branches, found: p.found, blocks: []block{around}}
	return again.read()
}

// read reads all statements.
func (p *parser) read() *parser {
	p.declarations, p.diagnostics = []model.Declaration{}, []model.Diagnostic{}
	for _, d := range p.found {
		if d.Code == model.DiagnosticConditionalCompilation {
			p.isConditional = true
			p.diagnostics = append(p.diagnostics, d)
		} else {
			p.problems = append(p.problems, d)
		}
	}
	for _, s := range p.statements {
		p.add(s)
	}
	for len(p.blocks) > 0 && !p.blocks[len(p.blocks)-1].isAround {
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
	inside := blockNone
	if p.closeBefore(word, s) && len(p.blocks) > 0 {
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
		p.code = append(p.code, scopedStatement{statement: s, Scope: scope, Owner: owner, isDeclaration: hasFormOfMember(s)})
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
