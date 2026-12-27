package rpgle

import (
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// blockKind is the kind of a declaration that contains other statements.
type blockKind uint8

const (
	blockNone blockKind = iota
	blockProcedure
	blockInterface
	blockPrototype
	blockDataStructure
	blockEnumeration
)

var endKeywords = map[string]blockKind{
	"end-proc": blockProcedure, "end-pi": blockInterface, "end-pr": blockPrototype, "end-ds": blockDataStructure, "end-enum": blockEnumeration,
}

var blockNames = map[blockKind]struct{ name, end string }{
	blockProcedure:     {"procedure", "end-proc"},
	blockInterface:     {"procedure interface", "end-pi"},
	blockPrototype:     {"prototype", "end-pr"},
	blockDataStructure: {"data structure", "end-ds"},
	blockEnumeration:   {"enumeration", "end-enum"},
}

// block is a declaration whose end was not reached yet.
type block struct {
	kind      blockKind
	start     model.SourceLocation // the statement that starts it
	scope     []string             // of the declarations inside
	unknown   bool                 // the declarations inside have no known owner or are not wanted
	procedure int                  // procedures: index of the declaration; -1 if it has none
	name      string               // procedures: name as written
	canNest   bool                 // data structures: another one can be inside
	reported  bool                 // the start is damaged and already has a diagnostic
}

// maxNesting is the number of blocks inside each other from which on a data
// structure ends before the next one. Real code never comes close to it. If
// many end-ds are missing, it keeps the scopes short.
const maxNesting = 30

// open starts a block. If name is not empty, it is added to the scope of the
// declarations inside.
func (p *parser) open(b block, name string) {
	scope, known := p.scope()
	if name != "" {
		scope = append(scope, name)
	}
	b.scope = scope
	b.unknown = b.unknown || !known
	p.blocks = append(p.blocks, b)
}

// scope returns the current scope. The result is always a new slice, so
// nobody can change the scope of a declaration through another one. If known
// is false, the owner has no readable name.
func (p *parser) scope() (scope []string, known bool) {
	if len(p.blocks) == 0 {
		return []string{}, true
	}
	b := p.blocks[len(p.blocks)-1]
	return append([]string{}, b.scope...), !b.unknown
}

// declare adds a declaration to the current scope and returns its index, or -1
// if the scope is unknown.
func (p *parser) declare(d model.Declaration) int {
	scope, known := p.scope()
	if !known {
		return -1
	}
	d.Scope = scope
	p.declarations = append(p.declarations, d)
	return len(p.declarations) - 1
}

// closeBefore closes the blocks that cannot contain the statement that starts
// with the given keyword, or with another token if word is empty. An end
// keyword closes its blocks itself.
func (p *parser) closeBefore(word string, tokens []lexer.Token) {
	if strings.HasPrefix(word, "end-") {
		return
	}
	for len(p.blocks) > 0 && !p.blocks[len(p.blocks)-1].canContain(word, tokens) {
		p.closeUnfinished()
	}
}

func (b block) canContain(word string, tokens []lexer.Token) bool {
	if b.kind == blockProcedure {
		return word != "dcl-proc"
	}
	if word == "" {
		return canBeMember(tokens)
	}
	switch b.kind {
	case blockDataStructure:
		return word == "dcl-subf" || word == "dcl-ds" && b.canNest
	case blockEnumeration:
		return word == "dcl-c"
	default:
		return word == "dcl-parm"
	}
}

// canBeMember reports whether a statement can declare a subfield, a parameter
// or a constant of an enumeration. It is only false for statements that are
// clearly something else, so a damaged subfield does not end its structure.
func canBeMember(tokens []lexer.Token) bool {
	switch tokens[0].Kind {
	case lexer.TokenIdentifier:
		if operationCodes[strings.ToLower(tokens[0].Lexeme)] {
			return false // such names need dcl-subf or dcl-parm
		}
	case lexer.TokenSpecialValue:
		// *n
	default:
		return false
	}
	return len(tokens) == 1 || tokens[1].Kind != lexer.TokenLParen && !isAssignment(tokens[1])
}

// addEnd processes an end-* statement. It ends the innermost block of its kind
// together with everything that is still open inside.
func (p *parser) addEnd(s statement, kind blockKind) (rest []lexer.Token) {
	damaged := s.Kind == statementInvalid
	if !damaged {
		end := 1
		// The name can be repeated: end-proc calculate;
		if s.Tokens[1].Kind == lexer.TokenIdentifier && (!startsLine(s.Tokens, 1) || s.Tokens[2].Kind == lexer.TokenSemicolon) {
			end = 2
		}
		if s.Tokens[end].Kind != lexer.TokenSemicolon {
			damaged = true
			problem := malformedDeclaration
			if startsLine(s.Tokens, end) {
				problem = missingSemicolon
				s.Tokens, rest = s.Tokens[:end], s.Tokens[end:]
				s.Location = p.locate(s.Tokens)
			}
			p.report(model.DiagnosticSyntaxError, s.Location, problem)
		}
	}
	if !slices.ContainsFunc(p.blocks, func(b block) bool { return b.kind == kind }) {
		if !damaged {
			p.report(model.DiagnosticSyntaxError, s.Location, "The "+blockNames[kind].name+" has no start.")
		}
		return rest
	}
	for p.blocks[len(p.blocks)-1].kind != kind {
		p.closeUnfinished()
	}
	p.lastLine = s.Location.EndLine
	p.closeLast()
	return rest
}

// closeUnfinished closes the innermost block, which has no end statement.
func (p *parser) closeUnfinished() {
	b := p.blocks[len(p.blocks)-1]
	if !b.reported {
		names := blockNames[b.kind]
		p.report(model.DiagnosticSyntaxError, b.start, "The "+names.name+" has no "+names.end+".")
	}
	p.closeLast()
}

// closeLast closes the innermost block. Procedures end at the last line that
// was read.
func (p *parser) closeLast() {
	b := p.blocks[len(p.blocks)-1]
	p.blocks = p.blocks[:len(p.blocks)-1]
	if b.kind == blockProcedure && b.procedure >= 0 {
		p.declarations[b.procedure].Location.EndLine = p.lastLine
	}
}

// operationCodes are the operation codes of free-form calculations that
// contain no hyphen.
var operationCodes = wordSet(`
	acq begsr callp chain clear close commit dealloc delete dou dow dsply dump else elseif enddo endfor endif endmon endsl
	endsr eval evalr except exfmt exsr feod for force if in iter leave leavesr monitor next open other out post read readc
	reade readp readpe rel reset return rolbk select setgt setll sorta test unlock update when write`)

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(words) {
		set[word] = true
	}
	return set
}
