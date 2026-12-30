package resolver

import (
	"cmp"
	"maps"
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

// doubtful is a name of constants that can be calls, or several names that stand
// for the same in all places apart from these constants. They are judged together.
type doubtful struct {
	names     []string
	number    int
	constants []placedConstant // in ascending order
}

type placedConstant struct {
	declarationAt
	place int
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
	placed := map[string][]placedConstant{}
	for name, constants := range names {
		for _, at := range constants {
			// A duplicate has no scope.
			if s := scopes[at.reading][files.Readings[at.reading].Unit.Declarations[at.declaration].Owner]; s != nil {
				placed[name] = append(placed[name], placedConstant{at, p.add(s)})
			}
		}
	}
	p.enter(p.joinNames(placed))
	return p.judge()
}

// joinNames puts names together that stand for the same in all places.
func (p *places) joinNames(names map[string][]placedConstant) []*doubtful {
	// The places of a name are compared one after the other. Names with the same
	// number have been the same so far.
	type oneMore struct {
		before, place int
		meaning       meaning
	}
	numbers, numberOf := map[oneMore]int{}, map[string]int{}
	p.eachDeclaration(func(place int, name string, m meaning) {
		if names[name] != nil {
			key := oneMore{numberOf[name], place, m}
			if numbers[key] == 0 {
				numbers[key] = len(numbers) + 1
			}
			numberOf[name] = numbers[key]
		}
	})
	groups := map[int]*doubtful{}
	for name, constants := range names {
		d := groups[numberOf[name]]
		if d == nil {
			d = &doubtful{}
			groups[numberOf[name]] = d
		}
		d.names, d.constants = append(d.names, name), append(d.constants, constants...)
	}
	// What is in the same file gets numbers next to each other, so that it is in
	// the same parts of the tables.
	compare := func(a, b placedConstant) int {
		return cmp.Or(cmp.Compare(a.reading, b.reading), cmp.Compare(a.declaration, b.declaration))
	}
	for _, d := range groups {
		slices.SortFunc(d.constants, compare)
	}
	return slices.SortedFunc(maps.Values(groups), func(a, b *doubtful) int { return compare(a.constants[0], b.constants[0]) })
}

// doubtfulNames returns the constants that can be calls, by name. Those whose
// name no procedure or prototype has are left out. The second result contains
// the same constants as damaged ones.
func doubtfulNames(files *Result) (map[string][]declarationAt, map[declarationAt]verdict) {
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
	names, all := map[string][]declarationAt{}, map[declarationAt]verdict{}
	for _, at := range candidates {
		name := files.Readings[at.reading].Unit.Declarations[at.declaration].Name
		if !isCalled[name] {
			continue
		}
		names[name] = append(names[name], at)
		all[at] = damaged
	}
	return names, all
}
