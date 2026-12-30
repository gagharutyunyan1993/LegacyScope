package resolver

import (
	"cmp"
	"fmt"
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

// doubtful is a name of constants that can be calls, with all places where it
// is declared.
type doubtful struct {
	name      string
	constants []declarationAt
	places    []int // of the constants
	others    []declaredAt
}

// declaredAt is a place where something else than such a constant has the name.
type declaredAt struct {
	place   int
	meaning meaning
}

// judgeConstants returns the verdicts on the constants that can be calls.
//
// It does not search from every file, because most of them would go through
// the same files again. It goes the other way: from the declarations of a name
// to the files that include them.
func judgeConstants(files *Result) map[declarationAt]verdict {
	names, all := doubtfulNames(files)
	if len(names) == 0 {
		return nil
	}
	// What do the names mean without these constants?
	scopes := buildEntities(files, all).symbols.scopes
	p := newPlaces(scopes)
	for _, d := range names {
		d.constants = slices.DeleteFunc(d.constants, func(at declarationAt) bool {
			s := scopes[at.reading][files.Readings[at.reading].Unit.Declarations[at.declaration].Owner]
			if s != nil {
				d.places = append(d.places, p.add(s))
			}
			return s == nil // in a duplicate
		})
	}
	for i, s := range p.scopes {
		if s == nil {
			continue
		}
		for name := range s.names {
			names[name].addOther(i, s)
		}
		for name := range s.fields {
			names[name].addOther(i, s)
		}
	}
	// Whether a file is included where the name is callable depends only on the
	// other declarations, so names with the same ones can share a search.
	byOthers := map[string][]*doubtful{}
	for _, d := range names {
		key := fmt.Sprint(d.others)
		byOthers[key] = append(byOthers[key], d)
	}
	verdicts := map[declarationAt]verdict{}
	for _, group := range byOthers {
		others := group[0].others
		var from []int
		for _, d := range group {
			from = append(from, d.places...)
		}
		p.findMeanings(others)
		p.findConflicts(from)
		for _, d := range group {
			for i, at := range d.constants {
				place := d.places[i]
				_, isShared := slices.BinarySearchFunc(others, place, func(o declaredAt, place int) int { return cmp.Compare(o.place, place) })
				switch {
				case p.meaningAt(place) == callable:
					verdicts[at] = damaged
				case isShared:
					// A variable has the name in the same scope, so the first of the two
					// declarations counts for everybody.
				case p.hasConflict[place]:
					verdicts[at] = contextual
				}
			}
		}
	}
	return verdicts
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

// addOther enters what the name stands for in the scope with the given number.
func (d *doubtful) addOther(place int, s *scope) {
	if d == nil || len(d.others) > 0 && d.others[len(d.others)-1].place == place {
		return
	}
	if found := s.find(d.name); found != nil {
		m := callable
		if found.Kind == model.DeclarationVariable {
			m = variable
		}
		d.others = append(d.others, declaredAt{place, m})
	}
}
