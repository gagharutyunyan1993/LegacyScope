package rpgle

import (
	"slices"
	"strings"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// addFile adds a dcl-f declaration and references to its tables. Files without
// a table are declared, too, because they have a name that others cannot use.
func (p *parser) addFile(s statement) (rest []lexer.Token) {
	d, rest := p.define(s, 1, nameRequired)
	if d.damaged {
		return rest
	}
	declaration := 1 + p.declare(model.Declaration{Kind: model.DeclarationFile, Name: normalize(d.name), Location: d.location, Branch: s.Branch})
	hasOneOf := func(keywords ...string) bool {
		return slices.ContainsFunc(keywords, func(keyword string) bool {
			_, found := findKeyword(d.attributes, keyword)
			return found
		})
	}
	switch {
	case hasOneOf("seq", "special", "likefile", "template"):
		p.report(model.DiagnosticUnsupportedSyntax, d.location, unsupportedFile)
	case hasOneOf("workstn", "printer"):
		// Displays and printers are not tables.
		if hasOneOf("handler") {
			p.report(model.DiagnosticUnsupportedSyntax, d.location, indirectCalls)
		}
	default: // DISK
		p.report(model.DiagnosticUnsupportedNativeIO, d.location, nativeFile)
		p.referToTables(s.Tokens[1], d.location, declaration, 0, p.fileTables(d)...)
	}
	return rest
}

// fileTables returns the names of the file that describes the records when the
// program is compiled, and of the file that is opened when it runs. A name that
// cannot be read is nil.
func (p *parser) fileTables(d definition) []*model.NameExpression {
	declared := &model.NameExpression{Kind: model.NameLiteral, Text: normalize(d.name)}
	compileTime, runTime := declared, declared
	description, isDescribed := findKeyword(d.attributes, "extdesc")
	if isDescribed {
		compileTime = p.tableName(description)
	}
	if opened, found := findKeyword(d.attributes, "extfile"); found {
		if isOnly(opened, "*extdesc") {
			// Without extdesc there is nothing to refer to.
			runTime = p.tableName(description)
		} else {
			runTime = p.tableName(opened)
		}
	}
	if length, _ := findKeyword(d.attributes, "disk"); length != nil && !isOnly(length, "*ext") {
		return []*model.NameExpression{runTime} // the program itself describes the records
	}
	return []*model.NameExpression{compileTime, runTime}
}

func isOnly(tokens []lexer.Token, word string) bool {
	return len(tokens) == 1 && strings.EqualFold(tokens[0].Lexeme, word)
}

// fileKeywords are the keywords of dcl-f.
var fileKeywords = wordSet(`
	alias block charcount commit data datfmt devid disk extdesc extfile extind extmbr formlen formofl handler ignore include
	indds infds infsr keyed keyloc likefile maxdev oflind pass pgmname plist prefix printer prtctl qualified rafdata recno
	rename saveds saveind seq sfile sln special static template timfmt usage usropn workstn`)
