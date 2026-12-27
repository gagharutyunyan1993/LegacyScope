package resolver

import "legacyscope/internal/model"

// ResolvedProject is everything that the resolver finds out about a project.
// No list is nil, and all of them are in the order of the report. The result
// shares no data with the sources.
type ResolvedProject struct {
	Files        []model.SourceFile
	Programs     []model.Program   // also those that no analyzed file defines
	Procedures   []model.Procedure // the same
	Variables    []model.Variable
	Tables       []model.DatabaseTable
	Columns      []model.DatabaseColumn
	Dependencies []model.Dependency
	Diagnostics  []model.Diagnostic
}

// Resolve carries out all steps of the resolver. The order of the sources has
// no influence on the result.
//
// Problems in the analyzed code become diagnostics. An error means that the
// sources contradict each other or themselves, which is a mistake in the
// program and not in the analyzed code.
func Resolve(sources []Source, config Config) (*ResolvedProject, error) {
	files, err := ResolveIncludes(sources)
	if err != nil {
		return nil, err
	}
	entities, err := BuildEntities(files)
	if err != nil {
		return nil, err
	}
	p := merge(files, entities, ResolveCalls(files, entities, config), ResolveDatabase(files, entities))
	p.setStatuses()
	p.sort()
	p.number()
	return p, nil
}

// merge puts the results of all steps together. It does not change them.
func merge(files *Result, entities *Entities, calls *Calls, database *Database) *ResolvedProject {
	p := &ResolvedProject{
		Files:        make([]model.SourceFile, len(files.Files)),
		Programs:     concat(entities.Programs, calls.Programs),
		Procedures:   concat(entities.Procedures, calls.Procedures),
		Variables:    concat(entities.Variables),
		Tables:       concat(database.Tables),
		Columns:      concat(database.Columns),
		Dependencies: concat(entities.Includes, calls.Dependencies, database.Dependencies),
		// The diagnostics of the parsers are already among those of the files.
		Diagnostics: concat(files.Diagnostics, entities.Diagnostics, calls.Diagnostics, database.Diagnostics),
	}
	for i, file := range files.Files {
		p.Files[i] = file.SourceFile
		if file.SHA256 != nil {
			p.Files[i].SHA256 = new(*file.SHA256)
		}
	}
	for i := range p.Diagnostics {
		if d := &p.Diagnostics[i]; d.Location != nil {
			d.Location = new(*d.Location)
		}
	}

	names := make(map[string]string, len(calls.Exports))
	for _, export := range calls.Exports {
		names[export.ProcedureID] = export.ExternalName
	}
	for i := range p.Procedures {
		if name, isExported := names[p.Procedures[i].ID]; isExported {
			p.Procedures[i].ExternalName = &name
		}
	}
	return p
}

// concat returns a new list with the elements of all lists. Unlike the result
// of slices.Concat, it is never nil.
func concat[T any](lists ...[]T) []T {
	count := 0
	for _, list := range lists {
		count += len(list)
	}
	all := make([]T, 0, count)
	for _, list := range lists {
		all = append(all, list...)
	}
	return all
}
