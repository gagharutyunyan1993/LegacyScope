package resolver

import (
	"slices"

	"legacyscope/internal/model"
)

// lookup finds the meaning of names in the files of a project. It works on one
// file after the other, so all names of a file should be looked up together.
//
// A file here is a reading of one, by its index in Result.Readings.
type lookup struct {
	scopes [][]*scope

	// declaring contains the files in which a name can be used at file level,
	// in ascending order.
	declaring map[string][]int

	// others contains the same without contextual constants, for the names of
	// those that were found.
	others map[string][]int

	numbers   []int // the indexes of all files, so that each file is also a list
	file      walk  // from the current file
	procedure walk  // from the files that the current procedure includes
}

// walk goes through some files and what they include, directly or not: each
// file is followed by the files that it includes itself, and then by the file
// of the next directive. No file occurs twice, so cycles end. The walk goes
// only as far as necessary.
type walk struct {
	start    []int
	open     []int        // files that come next, the last one first
	order    []int        // files that were reached
	position []int        // of each file in this order; -1 if it was not reached
	known    map[*int]int // earlier answers, by the first element of the list
}

func newLookup(files *Result, table *symbolTable) *lookup {
	l := &lookup{scopes: table.scopes, declaring: map[string][]int{}, others: map[string][]int{}}
	l.file.position = slices.Repeat([]int{-1}, len(files.Readings))
	l.procedure.position = slices.Clone(l.file.position)
	for i, scopes := range table.scopes {
		l.numbers = append(l.numbers, i)
		if scopes == nil {
			continue
		}
		file := scopes[0]
		for name, names := range file.names {
			if names.isVisible() {
				l.declaring[name] = append(l.declaring[name], i)
			}
		}
		for name := range file.fields {
			if !file.names[name].isVisible() {
				l.declaring[name] = append(l.declaring[name], i)
			}
		}
	}
	return l
}

// find returns what a name stands for in the given scope, or nil if no
// declaration of it is visible there. The search goes from the scope outwards
// to its file. In each scope, the files that are included there follow the
// declarations of the scope itself. The second result is the scope at which
// the search ended.
//
// A contextual constant is not found if the name would stand for a procedure
// or prototype without it.
func (l *lookup) find(from *scope, name string) (*symbol, *scope) {
	s, at := l.search(from, name, l.declaring[name], (*scope).find)
	if s != nil && s.isContextual {
		if other, place := l.search(from, name, l.othersOf(name), (*scope).findOther); other != nil && other.Kind != model.DeclarationVariable {
			return other, place
		}
	}
	return s, at
}

// search is find with a function that looks into one scope, and the files in
// which it finds the name.
func (l *lookup) search(from *scope, name string, files []int, find func(*scope, string) *symbol) (*symbol, *scope) {
	for at := from; at != nil; at = at.parent {
		if s := find(at, name); s != nil {
			return s, at
		}
		if i := l.nearest(at, files); i >= 0 {
			return find(l.scopes[files[i]][0], name), at
		}
	}
	return nil, nil
}

// othersOf returns the files in which a name can be used at file level without
// contextual constants.
func (l *lookup) othersOf(name string) []int {
	files, isKnown := l.others[name]
	if !isKnown {
		for _, i := range l.declaring[name] {
			if l.scopes[i][0].findOther(name) != nil {
				files = append(files, i)
			}
		}
		l.others[name] = files
	}
	return files
}

// nearest returns the index of the file whose names come first in the scope of
// a file or of a procedure. These are the file itself and what it includes, or
// only what the procedure includes. The result is -1 if none of the given
// files is among them. The files are in ascending order. If one occurs several
// times, the index is the first of them.
func (l *lookup) nearest(at *scope, files []int) int {
	w, start := &l.file, l.numbers[at.reading:at.reading+1]
	if at.parent != nil {
		w, start = &l.procedure, at.included
	}
	if len(files) == 0 || len(start) == 0 {
		return -1
	}
	w.enter(start)
	i, isKnown := w.known[&files[0]]
	if !isKnown {
		i = w.reached(files)
		for i < 0 && len(w.open) > 0 {
			if next := l.advance(w); next >= 0 {
				if found, isGiven := slices.BinarySearch(files, next); isGiven {
					i = found
				}
			}
		}
		w.known[&files[0]] = i
	}
	return i
}

// reached returns the index of the file that the walk has reached first, or -1
// if it has not reached any of them yet.
func (w *walk) reached(files []int) int {
	if len(files) > len(w.order) {
		for _, file := range w.order {
			if i, found := slices.BinarySearch(files, file); found {
				return i
			}
		}
		return -1
	}
	best := -1
	for i, file := range files {
		if at := w.position[file]; at >= 0 && (best < 0 || at < w.position[files[best]]) {
			best = i
		}
	}
	return best
}

// enter starts a new walk, unless the last one had the same start.
func (w *walk) enter(start []int) {
	if len(start) == len(w.start) && (&start[0] == &w.start[0] || slices.Equal(start, w.start)) {
		return
	}
	for _, file := range w.order {
		w.position[file] = -1
	}
	w.start, w.open, w.order, w.known = start, w.open[:0], w.order[:0], map[*int]int{}
	w.add(start)
}

// add puts files in front of those that come next.
func (w *walk) add(files []int) {
	for _, file := range slices.Backward(files) {
		if w.position[file] < 0 {
			w.open = append(w.open, file)
		}
	}
}

// advance goes to the next file and returns it, or -1 if the walk was there
// before.
func (l *lookup) advance(w *walk) int {
	next := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	if w.position[next] >= 0 {
		return -1
	}
	w.position[next] = len(w.order)
	w.order = append(w.order, next)
	if scopes := l.scopes[next]; scopes != nil {
		w.add(scopes[0].included)
	}
	return next
}
