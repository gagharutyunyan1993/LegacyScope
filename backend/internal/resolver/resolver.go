package resolver

import (
	"slices"

	"legacyscope/internal/model"
)

// Source is a recognized file with everything that is known about it before its
// references are resolved.
type Source struct {
	File        model.SourceFile   // the role is ignored
	Unit        *model.ParsedUnit  // nil if the file is FAILED or SKIPPED
	Diagnostics []model.Diagnostic // problems found before the file was parsed
}

// File is a file with its final role and status.
type File struct {
	model.SourceFile

	// Unit is nil if the declarations and references of the file do not count,
	// because it was not parsed or is a program in an unsupported format.
	// This is what the file means by itself; Result.Readings tells what it means
	// where it is included.
	Unit *model.ParsedUnit

	// Included are the indexes of the files that this one includes directly, in
	// the order of the directives and without repetitions. The files of one
	// directive are in the order of their paths.
	Included []int
}

// Reading is what the text of a file means at one place. A copybook that some
// files include inside a data structure and others outside of all declarations
// has a reading for each.
type Reading struct {
	File  int // index of the file
	Place model.Place
	Unit  *model.ParsedUnit // nil if File.Unit is nil. Readings can share it

	// Depth is the number of data structures around the text, where it is the
	// smallest one. What is nested too deep there is nested too deep everywhere,
	// so it does not count. It is model.MaxNesting+1 if the text always stands
	// inside of a structure that is skipped.
	Depth int
}

// isTooDeep reports whether something is nested too deep. The depth is that in
// its file.
func (r Reading) isTooDeep(depth int) bool {
	return r.Depth > 0 && r.Depth+depth > model.MaxNesting
}

// skipped tells for each declaration whether it is nested too deep. The result
// is nil if none is. Nothing in a procedure is nested in the data structures
// around the text.
func (r Reading) skipped() []bool {
	if r.Depth == 0 {
		return nil
	}
	var skipped []bool
	isApart := make([]bool, len(r.Unit.Declarations)+1)
	for i, d := range r.Unit.Declarations {
		isApart[i+1] = d.Kind == model.DeclarationProcedure || 0 < d.Owner && d.Owner <= i && isApart[d.Owner]
		if !isApart[i+1] && r.isTooDeep(d.Depth) && isField(&d) {
			if skipped == nil {
				skipped = make([]bool, len(r.Unit.Declarations))
			}
			skipped[i] = true
		}
	}
	return skipped
}

// diagnostics returns the problems that the parser found, without those of
// constructs that are not supported in something that is skipped anyway. If a
// line also contains something that is not skipped, its problems are kept.
func (r Reading) diagnostics() []model.Diagnostic {
	isSkipped := map[model.SourceLocation]bool{}
	for _, s := range r.Unit.Structures {
		if r.isTooDeep(s.Depth) {
			isSkipped[s.Location] = true
		}
	}
	skipped := r.skipped()
	for i, isSkippedToo := range skipped {
		if isSkippedToo {
			isSkipped[r.Unit.Declarations[i].Location] = true
		}
	}
	if len(isSkipped) == 0 {
		return r.Unit.Diagnostics
	}
	for _, s := range r.Unit.Structures {
		if !r.isTooDeep(s.Depth) {
			delete(isSkipped, s.Location)
		}
	}
	for i, d := range r.Unit.Declarations {
		if skipped == nil || !skipped[i] {
			delete(isSkipped, d.Location)
		}
	}
	return slices.DeleteFunc(slices.Clone(r.Unit.Diagnostics), func(d model.Diagnostic) bool {
		return d.Code == model.DiagnosticUnsupportedSyntax && d.Location != nil && isSkipped[*d.Location]
	})
}

// Include is a dependency on an included file that has no source entity yet.
type Include struct {
	File       int // index of the file with the directive
	Reading    int // index of the reading with the directive
	Target     int // index of the included file
	Included   int // index of the reading that the target has at the place of the directive
	Resolution model.Resolution
	Scope      []string // name of the procedure around the directive; empty if there is none
	Owner      int      // number of its declaration, from 1; 0 if there is none

	// UnknownOwner says that there is a procedure around the directive, but its
	// name cannot be read. Scope and Owner are empty then.
	UnknownOwner bool
	Structure    int // number of the data structure around the directive, from 1; 0 if there is none or if it has no name
	Location     model.SourceLocation
}

// Result is the result of ResolveIncludes. It shares data with the sources, so
// both must be treated as read-only.
type Result struct {
	Files    []File    // sorted by path
	Readings []Reading // at least one for each file, in their order
	Includes []Include // in the order of the readings and of their directives

	// Diagnostics contains the diagnostics of all sources that count and those
	// for includes. They are in the order of the files and not numbered yet.
	Diagnostics []model.Diagnostic
}
