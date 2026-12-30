package resolver

import (
	"cmp"
	"slices"

	"legacyscope/internal/model"
)

// declarationAt is a declaration in a reading, by the indexes of both.
type declarationAt struct{ reading, declaration int }

// verdict says what a constant is that can also be a call after a damaged
// "dcl-c". A constant without a verdict is one wherever its name is visible.
type verdict int

const (
	// contextual is a constant whose file is included where the name stands for
	// a procedure or prototype. It is no constant there, but everywhere else.
	// lookup.find makes the difference.
	contextual verdict = iota + 1

	// damaged is no constant anywhere: the name stands for a procedure or
	// prototype even where the constant itself is.
	damaged
)

// doubtful is a name of constants that can be calls, with all places where they
// are declared.
type doubtful struct {
	name      string
	number    int
	constants []declarationAt // in ascending order
	places    []int           // of the constants
}

// judgeConstants returns the verdicts on the constants that can be calls.
//
// It does not search from every file or for every name, because most searches
// would go through the same files again. See places.
func judgeConstants(files *Result) map[declarationAt]verdict {
	names, all := doubtfulNames(files)
	if len(names) == 0 {
		return nil
	}
	// What do the names mean without these constants?
	scopes := buildEntities(files, all).symbols.scopes
	p := newPlaces(scopes)
	var used []*doubtful
	for _, d := range names {
		d.constants = slices.DeleteFunc(d.constants, func(at declarationAt) bool {
			s := scopes[at.reading][files.Readings[at.reading].Unit.Declarations[at.declaration].Owner]
			if s != nil {
				d.places = append(d.places, p.add(s))
			}
			return s == nil // in a duplicate
		})
		if len(d.constants) > 0 {
			used = append(used, d)
		}
	}
	// Names from the same file get numbers next to each other, so that they are
	// in the same parts of the tables.
	slices.SortFunc(used, func(a, b *doubtful) int {
		return cmp.Or(cmp.Compare(a.constants[0].reading, b.constants[0].reading), cmp.Compare(a.constants[0].declaration, b.constants[0].declaration))
	})
	p.enter(used)
	return p.judge()
}

// doubtfulNames returns the constants that can be calls, by name. Those whose
// name no procedure or prototype has are left out. The second result contains
// the same constants as damaged ones.
func doubtfulNames(files *Result) (map[string]*doubtful, map[declarationAt]verdict) {
	isCalled := map[string]bool{}
	var candidates []declarationAt
	for i, reading := range files.Readings {
		if reading.Unit == nil {
			continue
		}
		for n, d := range reading.Unit.Declarations {
			switch {
			case d.MayBeCall:
				candidates = append(candidates, declarationAt{i, n})
			case d.Kind == model.DeclarationProcedure || d.Kind == model.DeclarationPrototype:
				isCalled[d.Name] = true
			}
		}
	}
	names, all := map[string]*doubtful{}, map[declarationAt]verdict{}
	for _, at := range candidates {
		name := files.Readings[at.reading].Unit.Declarations[at.declaration].Name
		if !isCalled[name] {
			continue
		}
		if names[name] == nil {
			names[name] = &doubtful{name: name}
		}
		names[name].constants = append(names[name].constants, at)
		all[at] = damaged
	}
	return names, all
}
