package resolver

import (
	"legacyscope/internal/model"
)

// Database is the result of ResolveDatabase. Nothing in it is numbered yet.
type Database struct {
	Tables []model.DatabaseTable // sorted by identifier

	Dependencies []model.Dependency // in the order of the files and of the source
	Diagnostics  []model.Diagnostic // in the same order
}

// ResolveDatabase finds out which tables the references in the files mean. The
// arguments are the results of ResolveIncludes and of BuildEntities for the
// same project. They are not changed.
func ResolveDatabase(files *Result, entities *Entities) *Database {
	r := &databaseResolver{lookup: newLookup(files, entities.symbols), tables: newTableIndex(), found: &findings{}}
	// A name without a schema can mean a table in a later file, so all tables
	// must be known before the first reference is resolved.
	var uses []databaseUse
	for i, file := range files.Files {
		if file.Unit == nil {
			continue
		}
		for n := range file.Unit.References {
			reference := &file.Unit.References[n]
			if from := entities.symbols.scopeOf(i, *reference); from != nil && reference.TargetKind == model.TargetTable {
				uses = append(uses, r.readTable(from, reference))
			}
		}
	}
	r.tables.complete()
	for _, use := range uses {
		r.resolve(use)
	}
	return &Database{Tables: r.tables.entities(), Dependencies: r.found.dependencies, Diagnostics: r.found.diagnostics}
}

type databaseResolver struct {
	*lookup
	tables *tableIndex
	found  *findings
}

// databaseUse is a reference whose names have been read.
type databaseUse struct {
	*model.Reference
	from    *scope
	table   *table   // nil if there is a problem
	problem *problem // the name of the table cannot be found out
}

// readTable finds the name of the table that a reference contains.
func (r *databaseResolver) readTable(from *scope, reference *model.Reference) databaseUse {
	use := databaseUse{Reference: reference, from: from}
	name := &reference.Name
	if name.Kind == model.NameSymbol {
		name, use.problem = r.fileName(from, name.Text)
	}
	if use.problem == nil {
		use.table = r.tables.add(name)
	}
	return use
}

// resolve creates the dependencies and the diagnostic of a reference.
func (r *databaseResolver) resolve(use databaseUse) {
	if use.problem != nil {
		r.found.report(*use.problem, use.Location)
		return
	}
	outcome := use.table.meaning()
	for _, target := range outcome.targets {
		r.found.add(model.Dependency{
			Source: use.from.owner.ID(), Target: target, Type: use.Type, Resolution: outcome.resolution, AllColumns: use.AllColumns, Evidence: use.Location,
		})
	}
	for _, p := range outcome.problems {
		r.found.report(p, use.Location)
	}
}
