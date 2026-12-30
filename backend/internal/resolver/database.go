package resolver

import (
	"legacyscope/internal/model"
)

// Database is the result of ResolveDatabase. Nothing in it is numbered yet.
type Database struct {
	Tables  []model.DatabaseTable  // sorted by identifier
	Columns []model.DatabaseColumn // sorted by identifier

	Dependencies []model.Dependency // in the order of the files and of the source
	Diagnostics  []model.Diagnostic // in the same order
}

// ResolveDatabase finds out which tables and columns the references in the
// files mean. The arguments are the results of ResolveIncludes and of
// BuildEntities for the same project. They are not changed.
func ResolveDatabase(files *Result, entities *Entities) *Database {
	r := &databaseResolver{lookup: newLookup(entities.symbols, namesOfFiles(files)), tables: newTableIndex(), columns: newColumnIndex(), found: &findings{}, repeated: map[repetition]bool{}, repeatedTables: map[repeatedTable]bool{}}
	// A name without a schema can mean a table in a later file, so all tables
	// must be known before the first reference is resolved.
	var uses []databaseUse
	for i, reading := range files.Readings {
		if reading.Unit == nil {
			continue
		}
		for n := range reading.Unit.References {
			reference := &reading.Unit.References[n]
			from := entities.symbols.scopeOf(i, *reference)
			switch {
			case from == nil: // in a declaration that is not used
			case reference.Depth > 0 && reference.Owner == 0 && reading.isTooDeep(reference.Depth):
			case reference.TargetKind == model.TargetTable:
				uses = append(uses, r.readTable(from, reference))
			case reference.TargetKind == model.TargetColumn:
				uses = append(uses, r.readColumn(from, reference))
			}
		}
	}
	r.tables.complete()
	for _, use := range uses {
		r.resolve(use)
	}
	return &Database{Tables: r.tables.entities(), Columns: r.columns.entities(), Dependencies: r.found.dependencies, Diagnostics: r.found.diagnostics}
}

// namesOfFiles returns the names that contain the name of a file.
func namesOfFiles(files *Result) map[string]bool {
	names := map[string]bool{}
	for _, reading := range files.Readings {
		if reading.Unit == nil {
			continue
		}
		for i := range reading.Unit.References {
			if r := &reading.Unit.References[i]; r.TargetKind == model.TargetTable && r.Name.Kind == model.NameSymbol {
				names[firstPart(r.Name.Text)] = true
			}
		}
	}
	return names
}

type databaseResolver struct {
	*lookup
	tables  *tableIndex
	columns *columnIndex
	found   *findings

	repeated       map[repetition]bool
	repeatedTables map[repeatedTable]bool
}

// databaseUse is a reference whose names have been read.
type databaseUse struct {
	*model.Reference
	from    *scope
	owners  *owners  // columns only
	table   *table   // tables only; nil if there is a problem
	problem *problem // the name of the table cannot be found out
}

// useAt is a use at one place in the code.
type useAt struct {
	from       *scope
	use        model.DependencyType
	allColumns bool
	place      model.SourceLocation
}

// repetition is what references have in common if the second one adds nothing.
type repetition struct {
	useAt
	table  *outcome       // of a reference to a table
	column *columnOutcome // of a reference to a column
}

// repeatedTable is a name of several tables in one or more statements in one
// line. For a column of them, the second statement adds nothing, whatever other
// tables it names.
type repeatedTable struct {
	useAt
	columnIn
	resolution model.Resolution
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
	at := useAt{use.from, use.Type, use.AllColumns, use.Location}
	switch {
	case use.problem != nil:
		r.found.report(*use.problem, use.Location)
	case use.owners != nil:
		r.resolveColumn(at, use.owners, use.Name.Text)
	default:
		outcome := use.table.meaning()
		if len(outcome.targets) > 1 && r.isRepeated(repetition{useAt: at, table: outcome}) {
			return
		}
		for _, target := range outcome.targets {
			r.add(at, target, outcome.resolution)
		}
		for _, p := range outcome.problems {
			r.found.report(p, use.Location)
		}
	}
}

func (r *databaseResolver) resolveColumn(at useAt, o *owners, name string) {
	outcome := r.columns.meaning(o, name)
	if outcome.problem == nil {
		r.add(at, r.columns.id(o.named[0].matches[0], name), outcome.resolution)
		return
	}
	if r.isRepeated(repetition{useAt: at, column: outcome}) {
		return
	}
	var added []*table // as the code names them
	for _, t := range o.named {
		if len(t.matches) > 1 {
			key := repeatedTable{at, columnIn{t, name}, outcome.resolution}
			if r.repeatedTables[key] {
				continue
			}
			r.repeatedTables[key] = true
		}
		added = append(added, t)
	}
	for _, t := range matchesOf(added) {
		r.add(at, r.columns.id(t, name), outcome.resolution)
	}
	r.found.report(*outcome.problem, at.place)
}

// isRepeated reports whether there was the same reference before. A statement can
// name the same column very often.
func (r *databaseResolver) isRepeated(this repetition) bool {
	if r.repeated[this] {
		return true
	}
	r.repeated[this] = true
	return false
}

func (r *databaseResolver) add(at useAt, target string, resolution model.Resolution) {
	r.found.add(model.Dependency{Source: at.from.owner.ID(), Target: target, Type: at.use, Resolution: resolution, AllColumns: at.allColumns, Evidence: at.place})
}
