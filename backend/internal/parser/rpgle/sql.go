package rpgle

import (
	"legacyscope/internal/model"
	"legacyscope/internal/parser/sql"
)

// addSQL adds the references and the diagnostic of an SQL statement.
func (p *parser) addSQL(s statement) {
	scope, owner, known := p.owner()
	references, diagnostic := sql.Parse(s.Tokens[0].Lexeme, s.Location, scope)
	if diagnostic != nil {
		p.diagnostics = append(p.diagnostics, *diagnostic)
	}
	for _, r := range references {
		if known || r.Type == model.DependencyIncludes { // as for /copy
			r.Owner, r.UnknownOwner = owner, !known
			if r.Type == model.DependencyIncludes {
				r.Place = model.PlaceCode // an SQL statement ends all other declarations
			}
			p.references = append(p.references, foundReference{Reference: r.Reference, offset: s.Tokens[0].Start.Offset + r.Offset})
		}
	}
}
