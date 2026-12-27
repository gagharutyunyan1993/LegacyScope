package resolver

import (
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

const (
	unsupportedProgram = "The program source is not fully free-form. Only copybooks are supported in this format."
	circularInclude    = "The file includes itself, directly or through other files."
)

// includeResolver holds the state of one run. All lists have one element for
// each file.
type includeResolver struct {
	sources    []Source // sorted by path
	index      *fileIndex
	isActive   []bool // the file counts: it is a starting point or included
	isIncluded []bool
	includes   [][]Include
	included   [][]int
	problems   [][]model.Diagnostic // found here
}

// ResolveIncludes finds the files that include directives refer to, and
// decides the final roles of all files. Their status takes only the problems
// into account that the parsers found; Resolve decides the final one. The
// order of the sources has no influence on the result.
//
// Problems in the analyzed code become diagnostics. An error means that the
// sources contradict each other, which is a mistake of the caller.
func ResolveIncludes(sources []Source) (*Result, error) {
	sources = slices.Clone(sources)
	slices.SortFunc(sources, func(a, b Source) int { return strings.Compare(a.File.Path, b.File.Path) })
	if err := checkSources(sources); err != nil {
		return nil, err
	}
	files := make([]model.SourceFile, len(sources))
	for i, source := range sources {
		files[i] = source.File
	}
	r := &includeResolver{
		sources:    sources,
		index:      newFileIndex(files),
		isActive:   make([]bool, len(sources)),
		isIncluded: make([]bool, len(sources)),
		includes:   make([][]Include, len(sources)),
		included:   make([][]int, len(sources)),
		problems:   make([][]model.Diagnostic, len(sources)),
	}
	r.followIncludes()
	r.findCycles()
	return r.result(), nil
}

// checkSources looks for contradictions in the sorted sources.
func checkSources(sources []Source) error {
	for i, source := range sources {
		path := source.File.Path
		isParsed := source.File.Status != model.SourceStatusFailed && source.File.Status != model.SourceStatusSkipped
		switch {
		case i > 0 && sources[i-1].File.Path == path:
			return fmt.Errorf("file %q is given twice", path)
		case isParsed != (source.Unit != nil):
			return fmt.Errorf("file %q has the status %s, but this does not fit the result of the parser", path, source.File.Status)
		case source.Unit != nil && source.Unit.Path != path:
			return fmt.Errorf("file %q has the result of %q", path, source.Unit.Path)
		case source.File.ID != model.FileID(path):
			return fmt.Errorf("file %q has the identifier %q", path, source.File.ID)
		}
		if err := checkDiagnostics(source.File, source.Diagnostics); err != nil {
			return err
		}
		if source.Unit != nil {
			if err := checkDiagnostics(source.File, source.Unit.Diagnostics); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkDiagnostics looks for diagnostics that do not belong to the file, or
// that contradict the catalog of codes.
func checkDiagnostics(file model.SourceFile, diagnostics []model.Diagnostic) error {
	for _, d := range diagnostics {
		severity, mayHide, isKnown := model.DiagnosticMetadata(d.Code)
		switch {
		case d.FileID != file.ID || d.Location != nil && !isPlaceIn(file.Path, *d.Location):
			return fmt.Errorf("file %q has a diagnostic (%s) for a place that is not in it", file.Path, d.Code)
		case !isKnown:
			return fmt.Errorf("file %q has a diagnostic with the unknown code %q", file.Path, d.Code)
		case d.Severity != severity || d.MayHideDependencies != mayHide:
			return fmt.Errorf("file %q has a diagnostic whose severity %q or influence %t does not fit its code %s", file.Path, d.Severity, d.MayHideDependencies, d.Code)
		case strings.TrimSpace(d.Message) == "":
			return fmt.Errorf("file %q has a diagnostic (%s) without a message", file.Path, d.Code)
		}
	}
	return nil
}

// isPlaceIn reports whether a location is a range of lines in a file. Without
// this, a dependency could have evidence that does not exist.
func isPlaceIn(path string, l model.SourceLocation) bool {
	return l.File == path && 1 <= l.StartLine && l.StartLine <= l.EndLine
}

// followIncludes starts with all files that count in any case and follows
// their directives. A file in a format for copybooks only counts as soon as
// another one includes it; until then it can be a program that is not
// supported, and its directives must not have an effect.
func (r *includeResolver) followIncludes() {
	var next []int
	activate := func(file int) {
		if !r.isActive[file] {
			r.isActive[file] = true
			next = append(next, file)
		}
	}
	for i, source := range r.sources {
		if source.Unit != nil && !source.Unit.CopybookOnly || hasCopybookExtension(source.File.Path) {
			activate(i)
		}
	}
	for len(next) > 0 {
		file := next[len(next)-1]
		next = next[:len(next)-1]
		r.resolveFile(file)
		for _, target := range r.included[file] {
			r.isIncluded[target] = true
			activate(target)
		}
	}
}

// resolveFile finds the targets of all directives in a file.
func (r *includeResolver) resolveFile(file int) {
	source := r.sources[file]
	if source.Unit == nil {
		return
	}
	seen := map[int]bool{}
	for _, reference := range source.Unit.References {
		if reference.Type != model.DependencyIncludes {
			continue
		}
		targets := r.index.find(source.File.Language, reference.PathPatterns)
		resolution := model.ResolutionExact
		switch {
		case len(targets) == 0:
			r.report(file, model.DiagnosticUnresolvedInclude, &reference.Location, fmt.Sprintf("No recognized file matches the include directive for \"%s\".", reference.Name.Text))
		case len(targets) > 1:
			resolution = model.ResolutionAmbiguous
			r.report(file, model.DiagnosticAmbiguousReference, &reference.Location, fmt.Sprintf("The include directive for \"%s\" matches %d files. All of them are taken as included.", reference.Name.Text, len(targets)))
		}
		for _, target := range targets {
			r.includes[file] = append(r.includes[file], Include{File: file, Target: target, Resolution: resolution, Scope: reference.Scope, Owner: reference.Owner, UnknownOwner: reference.UnknownOwner, Location: reference.Location})
			if !seen[target] {
				seen[target] = true
				r.included[file] = append(r.included[file], target)
			}
		}
	}
}

// findCycles reports each group of files that include each other once: at the
// first directive in its first file that leads into the group.
func (r *includeResolver) findCycles() {
	component := components(r.included)
	isKnown := make([]bool, len(component))
	for file, group := range component {
		if isKnown[group] {
			continue
		}
		isKnown[group] = true
		first := slices.IndexFunc(r.includes[file], func(i Include) bool { return component[i.Target] == group })
		if first >= 0 {
			r.report(file, model.DiagnosticCircularInclude, &r.includes[file][first].Location, circularInclude)
		}
	}
}

// report adds a diagnostic. The location is nil for the whole file.
func (r *includeResolver) report(file int, code model.DiagnosticCode, location *model.SourceLocation, message string) {
	if location != nil {
		location = new(*location) // independent of the input
	}
	// The only possible error is an unknown code, and all codes here are constants.
	diagnostic, _ := model.NewDiagnostic(code, model.FileID(r.sources[file].File.Path), location, message)
	r.problems[file] = append(r.problems[file], diagnostic)
}

// result puts everything together in the order of the files.
func (r *includeResolver) result() *Result {
	result := &Result{Files: make([]File, len(r.sources))}
	for i, source := range r.sources {
		file := File{SourceFile: source.File, Unit: source.Unit, Included: r.included[i]}
		file.Role = nil
		switch {
		case file.Unit == nil:
			result.Diagnostics = append(result.Diagnostics, source.Diagnostics...)
		case r.isActive[i]:
			file.Status = statusOf(file.Unit.Diagnostics)
			file.Role = new(model.SourceRoleProgramSource)
			result.Diagnostics = append(append(result.Diagnostics, source.Diagnostics...), file.Unit.Diagnostics...)
		default:
			file.Status, file.Unit = model.SourceStatusSkipped, nil
			r.report(i, model.DiagnosticUnsupportedFormat, nil, unsupportedProgram)
		}
		if r.isIncluded[i] || hasCopybookExtension(file.Path) {
			file.Role = new(model.SourceRoleCopybook)
		}
		result.Files[i] = file
		result.Includes = append(result.Includes, r.includes[i]...)
		result.Diagnostics = append(result.Diagnostics, r.problems[i]...)
	}
	return result
}
