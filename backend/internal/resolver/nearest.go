package resolver

import "slices"

// nearest finds out which of several files comes first for a scope. The files
// that a scope includes come in the order of its directives, each of them
// followed by those that it includes itself. No file counts twice, so cycles end.
//
// There are two ways to an answer. A walk goes through the files until one of
// them is in the list. This is the best way for a few questions, but thousands
// of scopes can lead to the same thousands of files. The answers for all lists
// together (see answers) are shared by such scopes, but they can be much larger
// than what is asked for.
//
// Nobody knows in advance which way is shorter. So a search takes both, one step
// after the other, and ends as soon as one of them has the answer. All work that
// is done for the answers is kept. Together, this never needs much more than the
// better one of the two ways would need alone.
type nearest struct {
	scopes  [][]*scope
	lists   [][]int // the questions: which of these files is the nearest one?
	answers *answers

	ofFile, ofProcedure walk
}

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

// newNearest takes lists of files in ascending order.
func newNearest(scopes [][]*scope, lists [][]int) *nearest {
	return &nearest{scopes: scopes, lists: lists, answers: newAnswers(scopes, lists)}
}

// file returns the file in a list whose names come first among those that a file
// or a procedure includes, or -1 if there is none. The caller has to look into
// the file itself before.
func (n *nearest) file(at *scope, list int) int {
	w := &n.ofFile
	if at.parent != nil {
		w = &n.ofProcedure
	}
	if len(at.included) == 0 {
		return -1
	}
	found, isKnown := n.answers.find(at, list)
	if isKnown {
		return found
	}
	isUncertain := n.answers.areComplete(at) // only the walk can tell
	for !w.search(n.scopes, at, list, n.lists[list]) {
		if !isUncertain && n.answers.prepare(at, n.ofFile.steps+n.ofProcedure.steps) {
			if found, isKnown = n.answers.find(at, list); isKnown {
				return found
			}
			isUncertain = true
		}
	}
	return w.known[list]
}

// walk goes through the files of a scope one after the other, but only as far as
// necessary.
type walk struct {
	at       *scope
	open     []int       // files that come next, the last one first
	order    []int       // files that were reached
	position []int       // of each file in this order; -1 if it was not reached
	known    map[int]int // earlier answers, by list
	list     int         // the list that is searched for, or noList
	steps    int         // of all walks together
}

// search takes one step towards the first file in a list. It returns true if the
// answer is known.
func (w *walk) search(scopes [][]*scope, at *scope, list int, files []int) bool {
	if w.at != at {
		w.begin(at, len(scopes))
	}
	if _, isKnown := w.known[list]; isKnown {
		return true
	}
	found := -1
	if w.list != list {
		w.list = list
		found = w.reached(files)
	} else if next := w.advance(scopes); next >= 0 {
		if _, isGiven := slices.BinarySearch(files, next); isGiven {
			found = next
		}
	}
	if found < 0 && len(w.open) > 0 {
		return false
	}
	w.known[list], w.list = found, noList
	return true
}

// begin starts a new walk.
func (w *walk) begin(at *scope, count int) {
	if w.position == nil {
		w.position = slices.Repeat([]int{-1}, count)
	}
	for _, file := range w.order {
		w.position[file] = -1
	}
	w.steps += len(w.order)
	w.at, w.open, w.order, w.known, w.list = at, w.open[:0], w.order[:0], map[int]int{}, noList
	if at.parent == nil {
		w.position[at.reading] = 0
		w.order = append(w.order, at.reading)
	}
	w.add(at.included)
}

// add puts files in front of those that come next.
func (w *walk) add(files []int) {
	for _, file := range slices.Backward(files) {
		if w.position[file] < 0 {
			w.open = append(w.open, file)
		}
	}
	w.steps += len(files)
}

// reached returns the file that the walk has reached first, or -1 if it has not
// reached any of them yet.
func (w *walk) reached(files []int) int {
	w.steps += min(len(files), len(w.order))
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
	w.steps++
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
