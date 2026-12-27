package resolver

import "legacyscope/internal/model"

// findings collects dependencies and diagnostics without repetitions, in the
// order in which they are found. Those of one file must be added together:
// repetitions have the same location, so only the current file is remembered.
type findings struct {
	dependencies []model.Dependency
	diagnostics  []model.Diagnostic

	file     string                   // the current one
	written  map[model.Dependency]int // indexes, by dependency without resolution and allColumns
	reported map[problemAt]bool
}

type problem struct {
	code    model.DiagnosticCode
	message string
}

type problemAt struct {
	problem
	place model.SourceLocation
}

// enter forgets what was found in another file.
func (f *findings) enter(file string) {
	if f.written == nil || file != f.file {
		f.file, f.written, f.reported = file, map[model.Dependency]int{}, map[problemAt]bool{}
	}
}

// add adds a dependency. If the same place already depends on the target in
// the same way, the two become one: it is exact if one of them is, and it
// concerns all columns if one of them does.
func (f *findings) add(d model.Dependency) {
	f.enter(d.Evidence.File)
	key := d
	key.Resolution, key.AllColumns = "", false
	i, isKnown := f.written[key]
	if !isKnown {
		f.written[key] = len(f.dependencies)
		f.dependencies = append(f.dependencies, d)
		return
	}
	known := &f.dependencies[i]
	if d.Resolution == model.ResolutionExact {
		known.Resolution = d.Resolution
	}
	known.AllColumns = known.AllColumns || d.AllColumns
}

// report adds a diagnostic, unless there is the same one at this place.
func (f *findings) report(p problem, place model.SourceLocation) {
	f.enter(place.File)
	if at := (problemAt{p, place}); !f.reported[at] {
		f.reported[at] = true
		// The only possible error is an unknown code, and all codes here are constants.
		diagnostic, _ := model.NewDiagnostic(p.code, model.FileID(place.File), &place, p.message)
		f.diagnostics = append(f.diagnostics, diagnostic)
	}
}
