package resolver

import (
	"maps"
	"slices"

	"legacyscope/internal/model"
)

// declarationAt is a declaration in a reading, by the indexes of both.
type declarationAt struct{ reading, declaration int }

// damagedConstants returns the constants that are none. The parser marks those
// that can also be a call after a damaged "dcl-c". They are damaged if a
// procedure or a prototype with this name is visible where they stand, or where
// their file is included: otherwise the constant would hide it, and the calls
// after it would be lost.
func damagedConstants(files *Result) map[declarationAt]bool {
	isCalled := map[string]bool{}
	hasCandidates := false
	for _, reading := range files.Readings {
		if reading.Unit == nil {
			continue
		}
		for _, d := range reading.Unit.Declarations {
			hasCandidates = hasCandidates || d.MayBeCall
			if d.Kind == model.DeclarationProcedure || d.Kind == model.DeclarationPrototype {
				isCalled[d.Name] = true
			}
		}
	}
	if !hasCandidates {
		return nil
	}
	candidates := map[declarationAt]bool{}
	atFileLevel := map[int][]int{} // the indexes of the candidates, by reading
	for i, reading := range files.Readings {
		if reading.Unit == nil {
			continue
		}
		for n, d := range reading.Unit.Declarations {
			if d.MayBeCall && isCalled[d.Name] {
				candidates[declarationAt{i, n}] = true
				if d.Owner == 0 {
					atFileLevel[i] = append(atFileLevel[i], n)
				}
			}
		}
	}
	if len(candidates) == 0 {
		return nil
	}

	// What do the names mean without these constants?
	scopes := buildEntities(files, candidates).symbols.scopes
	l := newLookup(files, &symbolTable{scopes: scopes})
	damaged := map[declarationAt]bool{}
	check := func(from *scope, c declarationAt) {
		if s, _ := l.find(from, files.Readings[c.reading].Unit.Declarations[c.declaration].Name); s != nil && s.Kind != model.DeclarationVariable {
			damaged[c] = true
		}
	}
	for c := range candidates {
		owner := files.Readings[c.reading].Unit.Declarations[c.declaration].Owner
		if from := scopes[c.reading][owner]; from != nil {
			check(from, c)
		}
	}
	leads := leadingTo(scopes, atFileLevel)
	seenBy := make([]*scope, len(scopes)) // the last scope whose search came here
	for _, inFile := range scopes {
		for _, from := range inFile {
			if from == nil {
				continue
			}
			open := slices.Clone(from.included)
			for len(open) > 0 {
				next := open[len(open)-1]
				open = open[:len(open)-1]
				if !leads[next] || seenBy[next] == from {
					continue
				}
				seenBy[next] = from
				for _, n := range atFileLevel[next] {
					if c := (declarationAt{next, n}); !damaged[c] {
						check(from, c)
					}
				}
				if scopes[next] != nil {
					open = append(open, scopes[next][0].included...)
				}
			}
		}
	}
	return damaged
}

// leadingTo returns the given readings and all that include them, directly or
// not. The includes of procedures do not count: their names are not visible
// outside.
func leadingTo(scopes [][]*scope, readings map[int][]int) []bool {
	includedBy := make([][]int, len(scopes))
	for i, inFile := range scopes {
		if inFile != nil {
			for _, next := range inFile[0].included {
				includedBy[next] = append(includedBy[next], i)
			}
		}
	}
	leads := make([]bool, len(scopes))
	open := slices.Collect(maps.Keys(readings))
	for len(open) > 0 {
		next := open[len(open)-1]
		open = open[:len(open)-1]
		if !leads[next] {
			leads[next] = true
			open = append(open, includedBy[next]...)
		}
	}
	return leads
}
