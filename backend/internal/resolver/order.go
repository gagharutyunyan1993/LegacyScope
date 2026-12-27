package resolver

import (
	"cmp"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// setStatuses gives the parsed files their final status. ResolveIncludes could
// only know the diagnostics of the parser.
func (p *ResolvedProject) setStatuses() {
	incomplete := map[string]bool{} // identifiers of files
	for _, d := range p.Diagnostics {
		if isIncomplete(d) {
			incomplete[d.FileID] = true
		}
	}
	for i := range p.Files {
		if f := &p.Files[i]; f.Status == model.SourceStatusParsed && incomplete[f.ID] {
			f.Status = model.SourceStatusPartial
		}
	}
}

// sort puts all lists in the order of the report and removes repeated
// diagnostics. The tables and columns come sorted from ResolveDatabase.
func (p *ResolvedProject) sort() {
	sortByID(p.Files, func(f *model.SourceFile) string { return f.ID })
	sortByID(p.Programs, func(x *model.Program) string { return x.ID })
	sortByID(p.Procedures, func(x *model.Procedure) string { return x.ID })
	sortByID(p.Variables, func(v *model.Variable) string { return v.ID })
	slices.SortFunc(p.Dependencies, compareDependencies)
	slices.SortFunc(p.Diagnostics, compareDiagnostics)
	p.Diagnostics = slices.CompactFunc(p.Diagnostics, func(a, b model.Diagnostic) bool { return compareDiagnostics(a, b) == 0 })
}

func sortByID[T any](entities []T, id func(*T) string) {
	slices.SortFunc(entities, func(a, b T) int { return strings.Compare(id(&a), id(&b)) })
}

// compareDependencies returns 0 only for the same dependency.
func compareDependencies(a, b model.Dependency) int {
	return cmp.Or(
		strings.Compare(a.Source, b.Source), strings.Compare(string(a.Type), string(b.Type)), strings.Compare(a.Target, b.Target),
		strings.Compare(a.Evidence.File, b.Evidence.File), compareLines(&a.Evidence, &b.Evidence),
	)
}

// compareDiagnostics returns 0 only for diagnostics that are equal in all
// fields: the code determines those that are not compared, which
// checkDiagnostics makes sure of.
func compareDiagnostics(a, b model.Diagnostic) int {
	return cmp.Or(
		strings.Compare(a.FileID, b.FileID), compareLines(a.Location, b.Location),
		strings.Compare(string(a.Code), string(b.Code)), strings.Compare(a.Message, b.Message),
	)
}

// compareLines puts the whole file, which has no location, before its lines.
func compareLines(a, b *model.SourceLocation) int {
	whole := model.SourceLocation{}
	a, b = cmp.Or(a, &whole), cmp.Or(b, &whole)
	return cmp.Or(cmp.Compare(a.StartLine, b.StartLine), cmp.Compare(a.EndLine, b.EndLine))
}

// number gives the dependencies and diagnostics their identifiers. Paths in
// the impact analysis refer to them, so this cannot wait for the report.
func (p *ResolvedProject) number() {
	for i := range p.Dependencies {
		p.Dependencies[i].ID = model.DependencyID(i + 1)
	}
	for i := range p.Diagnostics {
		p.Diagnostics[i].ID = model.DiagnosticID(i + 1)
	}
}
