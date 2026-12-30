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
	isAround  bool                 // the declaration belongs to the file that includes this one
	start     model.SourceLocation // the statement that starts it
	scope     []string             // of the declarations inside
	owner     int                  // of the declarations inside: number of the declaration, 0 for the file
	unknown   bool                 // the declarations inside have no known owner or are not wanted
	procedure int                  // procedures: index of the declaration; -1 if it has none
	name      string               // procedures: name as written
	canNest   bool                 // data structures: another one can be inside
	qualified bool                 // data structures: the subfields can only be used together with its name
	depth     int                  // data structures: 1 for the outermost, 2 for one inside it, and so on
	skipping  bool                 // data structures: nested too deep, so the content is skipped
	skipped   int                  // open data structures inside one that is skipped; they have no block
	reported  bool                 // the start is damaged and already has a diagnostic
	confirmed int                  // number of references before the last member; includes after it can stand behind a missing end keyword
}

// open starts a block. If name is not empty, it is added to the scope of the
// declarations inside, and the block belongs to the declaration that was added
// last.
func (p *parser) open(b block, name string) {
	scope, owner, known := p.scope()
	if name != "" {
		scope, owner = append(scope, name), len(p.declarations)
	}
	b.scope, b.owner = scope, owner
	b.unknown = b.unknown || !known
	b.confirmed = len(p.references)
	p.blocks = append(p.blocks, b)
}

// scope returns the current scope and the number of the declaration it belongs
// to. The scope is always a new slice, so nobody can change the scope of a
// declaration through another one. If known is false, the owner has no
// readable name.
func (p *parser) scope() (scope []string, owner int, known bool) {
	if len(p.blocks) == 0 {
		return []string{}, 0, true
	}
	b := p.blocks[len(p.blocks)-1]
	if b.unknown {
		return nil, 0, false
	}
	return append([]string{}, b.scope...), b.owner, true
}

// declare adds a declaration to the current scope and returns its index, or -1
// if the scope is unknown.
func (p *parser) declare(d model.Declaration) int {
	scope, owner, known := p.scope()
	if !known {
		return -1
	}
	d.Scope, d.Owner = scope, owner
	if d.Depth == 0 {
		d.Depth = p.depth()
	}
	p.declarations = append(p.declarations, d)
	return len(p.declarations) - 1
}

// depth returns the number of open data structures of this file.
func (p *parser) depth() int {
	if len(p.blocks) == 0 {
		return 0
	}
	return p.blocks[len(p.blocks)-1].depth // 0 for all other blocks, which contain none of them
}

// closeBefore closes the blocks that cannot contain the statement s, which
// starts with the given keyword, or with another token if word is empty. An
// end keyword closes its blocks itself.
//
// The result is false if the statement cannot stand inside the declaration
// around the whole file. That one stays open: its end is in the other file.
func (p *parser) closeBefore(word string, s statement) bool {
	if strings.HasPrefix(word, "end-") {
		return true
	}
	for len(p.blocks) > 0 {
		b := &p.blocks[len(p.blocks)-1]
		if b.canContain(word, s) {
			b.confirmed = len(p.references)
			return true
		}
		if b.isAround {
			p.noteOutside(word, s)
			return false
		}
		p.closeUnfinished()
	}
	switch {
	case s.Kind == statementInvalid && !p.limited: // left out in any case
	case word == "" && canBeMember(s), word == "dcl-subf", word == "dcl-parm":
		p.hasMembers = true
	case word == "dcl-ds":
		p.hasStructures = true
	case word == "dcl-c":
		p.hasConstants = true
		p.noteOutside(word, s) // of a data structure, an interface and a prototype
	default:
		p.noteOutside(word, s)
	}
	return true
}

// noteOutside remembers the first statement that cannot stand inside another
// declaration. Those that have a diagnostic anyway do not count.
func (p *parser) noteOutside(word string, s statement) {
	if p.outside == nil && s.Kind != statementInvalid && word != "dcl-subf" && word != "dcl-parm" {
		p.outside = new(s.Location)
	}
}

// setPlace enters the declaration, other than a procedure, that an include
// directive at the current place is in.
func (p *parser) setPlace(r *model.Reference) {
	r.Place, r.Declaration, r.UnknownStructure, r.Depth = model.PlaceCode, 0, false, p.depth()
	if len(p.blocks) == 0 || p.blocks[len(p.blocks)-1].isAround {
		return
	}
	switch b := p.blocks[len(p.blocks)-1]; b.kind {
	case blockInterface:
		r.Place = model.PlaceInterface
	case blockPrototype:
		r.Place = model.PlacePrototype
	case blockEnumeration:
		r.Place = model.PlaceEnumeration
	case blockDataStructure:
		r.Place = model.PlaceStructure
		if b.unknown || b.qualified {
			r.Place = model.PlaceQualified
		}
		switch {
		case b.unknown:
			r.UnknownStructure = b.reported
		case b.owner > 0 && p.declarations[b.owner-1].Kind == model.DeclarationVariable:
			r.Declaration = b.owner
		}
	}
}

func (b block) canContain(word string, s statement) bool {
	if b.kind == blockProcedure {
		return word != "dcl-proc"
	}
	if word == "" {
		return canBeMember(s)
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

// canBeMember reports whether a statement without a keyword can be a subfield,
// a parameter or a constant of an enumeration, even a damaged one. It is only
// false if the statement is clearly something else: SQL, a fixed-format line,
// an operation code, a call or an assignment. Otherwise a damaged subfield
// would end its structure, and those after it would be lost.
func canBeMember(s statement) bool {
	tokens := s.Tokens
	switch {
	case tokens[0].Kind == lexer.TokenSQLBlock, tokens[0].Kind == lexer.TokenFixedLine:
		return false
	case s.Kind == statementInvalid:
		return true // nothing is clear in it
	case operationCodes[strings.ToLower(tokens[0].Lexeme)]:
		return false // such names need dcl-subf or dcl-parm
	}
	next := 1
	switch tokens[0].Kind {
	case lexer.TokenIdentifier, lexer.TokenSpecialValue, lexer.TokenBuiltin:
	case lexer.TokenMultiply: // *inlr = *on; after a missing semicolon
		if tokens[1].Kind == lexer.TokenIdentifier {
			next = 2
		}
	default:
		return true // no statement starts like this
	}
	// Skip the rest of a qualified name. In "id. int(10);" the dot is an error.
	for tokens[next].Kind == lexer.TokenDot && tokens[next+1].Kind == lexer.TokenIdentifier &&
		(tokens[next].End == tokens[next+1].Start || !isDataType(tokens[next+1])) {
		next += 2
	}
	return tokens[next].Kind == lexer.TokenDot || tokens[next].Kind != lexer.TokenLParen && !isAssignment(tokens[next])
}

// hasFormOfMember reports whether a statement is a name with keywords of
// declarations, such as "total packed(11:2);". That is no calculation.
func hasFormOfMember(s statement) bool {
	last := len(s.Tokens) - 1 // the semicolon
	return last > 1 && s.Tokens[0].Kind != lexer.TokenKeyword && canBeMember(s) && areKeywords(s.Tokens[1:last], declarationKeywords)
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
	if !slices.ContainsFunc(p.blocks, func(b block) bool { return b.kind == kind && !b.isAround }) {
		if !damaged {
			p.report(model.DiagnosticSyntaxError, s.Location, "The "+blockNames[kind].name+" has no start.")
		}
		return rest
	}
	for p.blocks[len(p.blocks)-1].kind != kind {
		p.closeUnfinished()
	}
	if last := &p.blocks[len(p.blocks)-1]; last.skipped > 0 {
		last.skipped--
		return rest
	}
	p.lastLine = s.Location.EndLine
	p.closeLast()
	if len(p.blocks) > 0 { // what ends here is a member of the declaration around it
		p.blocks[len(p.blocks)-1].confirmed = len(p.references)
	}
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
	if b.kind == blockProcedure {
		return
	}
	if len(p.blocks) > 0 { // a member of this one belongs to the declaration around it, too
		p.blocks[len(p.blocks)-1].confirmed = b.confirmed
	}
	// Nothing shows that the last includes still belong to the declaration.
	for i := b.confirmed; i < len(p.references); i++ {
		if r := &p.references[i]; r.Type == model.DependencyIncludes {
			p.setPlace(&r.Reference)
		}
	}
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
