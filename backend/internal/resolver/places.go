package resolver

import (
	"cmp"
	"slices"
)

// meaning is what a name can stand for in a place. It is 0 if the name is not
// declared.
type meaning uint8

const (
	variable meaning = 1 << iota
	callable         // a procedure or prototype
)

// places finds out what one name after the other means in all files and
// procedures, without a search from each of them. The number of a file is the
// index of its reading. The numbers of the procedures follow.
//
// The meaning in files that include each other depends on the file in which a
// search starts. Trying all of them would take too long, so such a file can
// have both meanings.
type places struct {
	scopes     []*scope // nil if nothing is declared in a file
	procedures map[*scope]int
	includedBy [][]include

	// groups contains a number for each place. It is the same for files that
	// include each other. All others have a larger one than what they include.
	groups []int

	// These are the results for the current name.
	meanings    []meaning // of the place and what it includes; what stands around a procedure does not count
	hasConflict []bool    // the name is callable in the place, or where it is included

	// first is the first file that leads to a place where the last search has
	// started, for each place that it has reached. Files in the same group do not
	// count, and the place is -1 if there is no other.
	first     []include
	isReached []bool

	// These places have results.
	withMeaning, withConflict []int
}

// include says that a place includes a file or is included by one.
type include struct{ place, position int }

func newPlaces(scopes [][]*scope) *places {
	p := &places{procedures: map[*scope]int{}, includedBy: make([][]include, len(scopes))}
	edges := make([][]int, len(scopes))
	for i, inFile := range scopes {
		var file *scope
		if inFile != nil {
			file = inFile[0]
			edges[i] = file.included
		}
		p.scopes = append(p.scopes, file)
	}
	p.groups = components(edges)
	for _, inFile := range scopes {
		for _, s := range inFile {
			if s != nil && len(s.included) > 0 {
				p.add(s)
			}
		}
	}
	for i, s := range p.scopes {
		if s != nil {
			for position, file := range s.included {
				p.includedBy[file] = append(p.includedBy[file], include{i, position})
			}
		}
	}
	return p
}

// add returns the number of a file or a procedure. A procedure that includes
// nothing gets it here. That is not possible any more after the first search.
func (p *places) add(s *scope) int {
	if s.parent == nil {
		return s.reading
	}
	number, isKnown := p.procedures[s]
	if !isKnown {
		number = len(p.scopes)
		p.procedures[s] = number
		p.scopes = append(p.scopes, s)
		p.groups = append(p.groups, number) // larger than that of any file
		p.includedBy = append(p.includedBy, nil)
	}
	return number
}

// findMeanings finds out what a name means everywhere if it is declared in
// the given places. In each place, the files that are included there follow the
// declarations of the place itself, so the first one that leads to a
// declaration decides.
func (p *places) findMeanings(declared []declaredAt) {
	if p.meanings == nil {
		count := len(p.scopes)
		p.meanings, p.hasConflict, p.first, p.isReached = make([]meaning, count), make([]bool, count), make([]include, count), make([]bool, count)
	}
	for _, place := range p.withMeaning {
		p.meanings[place] = 0
	}
	var from []int
	for _, d := range declared {
		p.meanings[d.place] = d.meaning
		from = append(from, d.place)
	}
	p.withMeaning = p.goUp(from)
	for _, group := range p.groupsOf(p.withMeaning) {
		var all meaning
		for _, place := range group {
			if p.meanings[place] != 0 {
				all |= p.meanings[place]
			} else if first := p.first[place].place; first >= 0 {
				all |= p.meanings[first]
			}
		}
		for _, place := range group {
			if p.meanings[place] == 0 {
				p.meanings[place] = all
			}
		}
	}
}

// meaningAt returns what the current name means if a search starts in a place.
func (p *places) meaningAt(place int) meaning {
	if p.meanings[place] != 0 {
		return p.meanings[place]
	}
	return p.meanings[p.scopes[place].reading] // the file around a procedure
}

// findConflicts finds out for which files the current name can be callable
// where they are included, directly or not. Only the given places and those
// that include them get a result.
func (p *places) findConflicts(from []int) {
	for _, place := range p.withConflict {
		p.hasConflict[place] = false
	}
	p.withConflict = p.goUp(from)
	slices.Reverse(p.withConflict) // what includes a file comes before it
	for _, group := range p.groupsOf(p.withConflict) {
		hasConflict := slices.ContainsFunc(group, func(place int) bool {
			return p.meaningAt(place)&callable != 0 || slices.ContainsFunc(p.includedBy[place], func(by include) bool { return p.hasConflict[by.place] })
		})
		for _, place := range group {
			p.hasConflict[place] = hasConflict
		}
	}
}

// goUp returns the given places and all that include them, directly or not. A
// file comes before those that include it, unless they include each other.
func (p *places) goUp(from []int) []int {
	var reached []int
	reach := func(place int) {
		if !p.isReached[place] {
			p.isReached[place] = true
			p.first[place].place = -1
			reached = append(reached, place)
		}
	}
	for _, place := range from {
		reach(place)
	}
	for i := 0; i < len(reached); i++ {
		file := reached[i]
		for _, by := range p.includedBy[file] {
			reach(by.place)
			if first := &p.first[by.place]; p.groups[by.place] != p.groups[file] && (first.place < 0 || by.position < first.position) {
				*first = include{file, by.position}
			}
		}
	}
	for _, place := range reached {
		p.isReached[place] = false
	}
	slices.SortFunc(reached, func(a, b int) int { return cmp.Compare(p.groups[a], p.groups[b]) })
	return reached
}

// groupsOf divides places that are sorted by their groups.
func (p *places) groupsOf(sorted []int) (groups [][]int) {
	start := 0
	for i := range sorted {
		if i+1 == len(sorted) || p.groups[sorted[i+1]] != p.groups[sorted[start]] {
			groups = append(groups, sorted[start:i+1])
			start = i + 1
		}
	}
	return groups
}
