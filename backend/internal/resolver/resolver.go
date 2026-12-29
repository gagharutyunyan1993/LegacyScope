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
