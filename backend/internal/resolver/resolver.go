package resolver

import (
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
	Unit *model.ParsedUnit

	// Included are the indexes of the files that this one includes directly, in
	// the order of the directives and without repetitions. The files of one
	// directive are in the order of their paths.
	Included []int
}

// Include is a dependency on an included file that has no source entity yet.
type Include struct {
	File       int // index of the file with the directive
	Target     int // index of the included file
	Resolution model.Resolution
	Scope      []string // name of the procedure around the directive; empty if there is none
	Owner      int      // number of its declaration, from 1; 0 if there is none

	// UnknownOwner says that there is a procedure around the directive, but its
	// name cannot be read. Scope and Owner are empty then.
	UnknownOwner bool
	Location     model.SourceLocation
}

// Result is the result of ResolveIncludes. It shares data with the sources, so
// both must be treated as read-only.
type Result struct {
	Files    []File    // sorted by path
	Includes []Include // in the order of the files and of their directives

	// Diagnostics contains the diagnostics of all sources that count and those
	// for includes. They are in the order of the files and not numbered yet.
	Diagnostics []model.Diagnostic
}
