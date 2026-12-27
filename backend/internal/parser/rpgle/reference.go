package rpgle

import (
	"cmp"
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

// owner returns the scope of the references at the current place: the enclosing
// procedure, whatever is open inside it. If known is false, the procedure has
// no readable name.
func (p *parser) owner() (scope []string, known bool) {
	for _, b := range p.blocks {
		if b.kind == blockProcedure { // always the outermost block
			return slices.Clone(b.scope), !b.unknown
		}
	}
	return []string{}, true
}

// refer adds a reference to the given target. Its owner must be known.
func (p *parser) refer(at lexer.Token, r model.Reference) {
	r.CandidateTables = []model.NameExpression{}
	if r.PathPatterns == nil {
		r.PathPatterns = []string{}
	}
	p.references = append(p.references, foundReference{Reference: r, offset: at.Start.Offset})
}

// sortedReferences returns the references in the order of the source.
func (p *parser) sortedReferences() []model.Reference {
	slices.SortStableFunc(p.references, func(a, b foundReference) int {
		return cmp.Or(cmp.Compare(a.Location.StartLine, b.Location.StartLine), cmp.Compare(a.offset, b.offset))
	})
	references := make([]model.Reference, len(p.references))
	for i, r := range p.references {
		references[i] = r.Reference
	}
	return references
}
