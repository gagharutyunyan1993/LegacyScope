package resolver

import (
	"cmp"
	"slices"
)

// nearest finds out which of several files comes first for a scope. The files
// that a scope includes come in the order of its directives, each of them
// followed by those that it includes itself. No file counts twice, so cycles end.
//
// The questions are known from the beginning. This makes it possible to answer
// them for all files together, from the included to the including ones: scopes
// that include the same files share the answers, also that there is none.
//
// If files include each other, the answer can depend on the one where the search
// starts. Only such a question needs a walk through the files.
type nearest struct {
	scopes [][]*scope
	lists  [][]int // the questions: which of these files is the nearest one?

	isIncluded []bool // of each file
	isPrepared bool

	files  []*fileTable          // the answers for each file
	inside map[*scope]*fileTable // for procedures that include several files
	first  *sharedTables[int]    // the first table comes before the second one
	either *sharedTables[int]    // in files that include each other

	ofFile, ofProcedure walk
}

// fileTable contains the answer for each list: the number of the file and one
// more, or uncertain.
type fileTable = sharedTable[int]

const uncertain = -1

// includedFiles says of each file whether anything includes it.
func includedFiles(scopes [][]*scope) []bool {
	isIncluded := make([]bool, len(scopes))
	for _, inFile := range scopes {
		for _, s := range inFile {
			if s != nil {
				for _, file := range s.included {
					isIncluded[file] = true
				}
			}
		}
	}
	return isIncluded
}

// newNearest takes lists of files in ascending order. Only the included files in
// them matter; each list must have one.
func newNearest(scopes [][]*scope, isIncluded []bool, lists [][]int) *nearest {
	return &nearest{scopes: scopes, lists: lists, isIncluded: isIncluded, inside: map[*scope]*fileTable{}}
}

// prepare finds the answers for all files. This happens when the first of them
// is needed: many projects have procedures in copybooks, but no call that could
// mean one of them.
func (n *nearest) prepare() {
	n.isPrepared = true
	declared := make([][]int, len(n.scopes)) // numbers of the lists that contain the file
	for number, files := range n.lists {
		for _, file := range files {
			if n.isIncluded[file] {
				declared[file] = append(declared[file], number)
			}
		}
	}
	n.first = newSharedTables(len(n.lists), func(a, b int) int { return cmp.Or(a, b) })
	n.either = newSharedTables(len(n.lists), func(a, b int) int {
		if a != b {
			return uncertain
		}
		return a
	})
	n.files = make([]*fileTable, len(n.scopes))
	for _, files := range groupsOf(n.scopes) {
		var all *fileTable
		for _, file := range files {
			all = n.either.merge(all, n.read(file, declared[file]))
		}
		for _, file := range files {
			n.files[file] = all
		}
	}
}

// read returns the answers for a file. The file itself comes first. Included
// files that include it again have no answers yet.
func (n *nearest) read(file int, declared []int) (t *fileTable) {
	for _, number := range declared {
		t = n.first.with(t, number, file+1)
	}
	if n.scopes[file] != nil {
		for _, included := range n.scopes[file][0].included {
			t = n.first.merge(t, n.files[included])
		}
	}
	return t
}

// file returns the file in a list whose names come first among those that a file
// or a procedure includes, or -1 if there is none. The caller has to look into
// the file itself before.
func (n *nearest) file(at *scope, list int) int {
	if !n.isPrepared {
		n.prepare()
	}
	found := n.first.get(n.tableOf(at), list)
	switch {
	case found != uncertain:
		return found - 1
	case at.parent == nil:
		return n.ofFile.nearest(n.scopes, at, list, n.lists[list])
	}
	return n.ofProcedure.nearest(n.scopes, at, list, n.lists[list])
}

// tableOf returns the answers for a scope.
func (n *nearest) tableOf(at *scope) (t *fileTable) {
	switch {
	case at.parent == nil:
		return n.files[at.reading]
	case len(at.included) == 0:
		return nil
	case len(at.included) == 1:
		return n.files[at.included[0]]
	}
	t, isKnown := n.inside[at]
	if !isKnown {
		for _, file := range at.included {
			t = n.first.merge(t, n.files[file])
		}
		n.inside[at] = t
	}
	return t
}

// walk goes through the files of a scope one after the other, but only as far as
// necessary.
type walk struct {
	at       *scope
	open     []int       // files that come next, the last one first
	order    []int       // files that were reached
	position []int       // of each file in this order; -1 if it was not reached
	known    map[int]int // earlier answers, by list
}

// nearest returns the file in a list that the walk reaches first. There must be
// one.
func (w *walk) nearest(scopes [][]*scope, at *scope, list int, files []int) int {
	if w.at != at {
		w.begin(at, len(scopes))
	}
	found, isKnown := w.known[list]
	if !isKnown {
		found = w.reached(files)
		for found < 0 {
			if next := w.advance(scopes); next >= 0 {
				if _, isGiven := slices.BinarySearch(files, next); isGiven {
					found = next
				}
			}
		}
		w.known[list] = found
	}
	return found
}

// begin starts a new walk.
func (w *walk) begin(at *scope, count int) {
	if w.position == nil {
		w.position = slices.Repeat([]int{-1}, count)
	}
	for _, file := range w.order {
		w.position[file] = -1
	}
	w.at, w.open, w.order, w.known = at, w.open[:0], w.order[:0], map[int]int{}
	if at.parent == nil {
		w.add([]int{at.reading})
	} else {
		w.add(at.included)
	}
}

// add puts files in front of those that come next.
func (w *walk) add(files []int) {
	for _, file := range slices.Backward(files) {
		if w.position[file] < 0 {
			w.open = append(w.open, file)
		}
	}
}

// reached returns the file that the walk has reached first, or -1 if it has not
// reached any of them yet.
func (w *walk) reached(files []int) int {
	if len(files) > len(w.order) {
		for _, file := range w.order {
			if _, isGiven := slices.BinarySearch(files, file); isGiven {
				return file
			}
		}
		return -1
	}
	best := -1
	for _, file := range files {
		if at := w.position[file]; at >= 0 && (best < 0 || at < w.position[best]) {
			best = file
		}
	}
	return best
}

// advance goes to the next file and returns it, or -1 if the walk was there
// before.
func (w *walk) advance(scopes [][]*scope) int {
	next := w.open[len(w.open)-1]
	w.open = w.open[:len(w.open)-1]
	if w.position[next] >= 0 {
		return -1
	}
	w.position[next] = len(w.order)
	w.order = append(w.order, next)
	if inFile := scopes[next]; inFile != nil {
		w.add(inFile[0].included)
	}
	return next
}
