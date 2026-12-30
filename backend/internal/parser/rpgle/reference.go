package rpgle

import (
	"cmp"
	"reflect"
	"slices"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

// foundReference is a reference together with the place of its name in the
// text. References are not found in the order of the source.
type foundReference struct {
	model.Reference
	offset int
}

// owner returns the scope of the references at the current place and the number
// of its declaration: the enclosing procedure, whatever is open inside it. If
// known is false, the procedure has no readable name, and the file is returned.
func (p *parser) owner() (scope []string, number int, known bool) {
	for _, b := range p.blocks {
		if b.kind == blockProcedure { // always the outermost block
			return append([]string{}, b.scope...), b.owner, !b.unknown
		}
	}
	return []string{}, 0, true
}

// refer adds a reference to the given target. Its owner must be known, except
// for an include.
func (p *parser) refer(at lexer.Token, r model.Reference) {
	r.CandidateTables = []model.NameExpression{}
	if r.PathPatterns == nil {
		r.PathPatterns = []string{}
	}
	p.references = append(p.references, foundReference{Reference: r, offset: at.Start.Offset})
}

// referToTables adds a reference to each table that a declaration names. A name
// that occurs twice counts once. Names that cannot be read are nil; together
// they get one diagnostic. The declaration is the number of a file or a data
// structure, or 0, and depth is the number of data structures up to this one.
func (p *parser) referToTables(at lexer.Token, location model.SourceLocation, declaration, depth int, names ...*model.NameExpression) {
	if slices.Contains(names, nil) {
		p.report(model.DiagnosticUnsupportedSyntax, location, unsupportedExternalName)
	}
	for i, name := range names {
		scope, owner, known := p.owner()
		if name == nil || !known || slices.ContainsFunc(names[:i], func(other *model.NameExpression) bool { return reflect.DeepEqual(name, other) }) {
			continue
		}
		p.refer(at, model.Reference{
			Type: model.DependencyReferences, TargetKind: model.TargetTable, Scope: scope, Owner: owner, Declaration: declaration, Depth: depth, Location: location, Name: *name, AllColumns: true,
		})
	}
}

// tableName reads the parameter of extdesc, extfile or extname: a literal, such
// as 'FILE', 'LIBRARY/FILE' or '*LIBL/FILE', or the name of a variable or
// constant. It returns nil for everything else.
func (p *parser) tableName(parameter []lexer.Token) *model.NameExpression {
	name := p.externalName(parameter)
	if name == nil || name.Kind != model.NameLiteral {
		return name
	}
	return model.FileName(name.Text)
}

// sortedReferences returns the references in the order of their names in the
// text. Their locations do not decide, because a location is a whole statement
// and can contain a directive with a reference of its own.
func (p *parser) sortedReferences() []model.Reference {
	slices.SortStableFunc(p.references, func(a, b foundReference) int {
		return cmp.Compare(a.offset, b.offset)
	})
	references := make([]model.Reference, len(p.references))
	for i, r := range p.references {
		references[i] = r.Reference
	}
	return references
}
