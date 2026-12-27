package resolver

import (
	"slices"
)

// lookup finds the meaning of names in the files of a project. It works on one
// file after the other, so all names of a file should be looked up together.
type lookup struct {
	files  []File
	scopes [][]*scope

	// declaring contains the files in which a name can be used at file level,
	// in ascending order.
	declaring map[string][]int

	// included contains the files that a procedure includes itself, in the
	// order of the directives. The lists of files contain them as well.
	included map[*scope][]int

	file      walk // from the current file
	procedure walk // from the files that the current procedure includes
}

// walk is a list of files in which names are searched: some files, and what
// they include, directly or not.
type walk struct {
	start    []int
	order    []int
	position []int              // of each file in this list; -1 if it is not in it
	known    map[string]*symbol // earlier answers
}

func newLookup(files *Result, table *symbolTable) *lookup {
	l := &lookup{files: files.Files, scopes: table.scopes, declaring: map[string][]int{}, included: map[*scope][]int{}}
	for _, w := range []*walk{&l.file, &l.procedure} {
		w.position = slices.Repeat([]int{-1}, len(files.Files))
		w.known = map[string]*symbol{}
	}
	for i, scopes := range table.scopes {
		if scopes == nil {
			continue
		}
		file := scopes[0]
		for name := range file.names {
			l.declaring[name] = append(l.declaring[name], i)
		}
		for name := range file.fields {
			if _, found := file.names[name]; !found {
				l.declaring[name] = append(l.declaring[name], i)
			}
		}
	}
	for _, include := range files.Includes {
		// A procedure that is not used has no scope.
		if from := l.scopes[include.File][include.Owner]; include.Owner > 0 && from != nil {
			l.included[from] = append(l.included[from], include.Target)
		}
	}
	return l
}

// find returns what a name stands for in the given scope, or nil if it is not
// declared. The search goes from the scope outwards to its file and then
// through the included files.
func (l *lookup) find(from *scope, name string) *symbol {
	file := from.file
	for ; from != nil; from = from.parent {
		if s := from.find(name); s != nil {
			return s
		}
	}
	return l.search(&l.file, []int{file}, name)
}

// findInProcedure returns what a name stands for in a procedure and in the
// files that it includes itself, or nil. In a file, it finds nothing.
func (l *lookup) findInProcedure(from *scope, name string) *symbol {
	if from.parent == nil {
		return nil
	}
	if s := from.find(name); s != nil {
		return s
	}
	return l.search(&l.procedure, l.included[from], name)
}

// search returns what a name stands for at the file level of the given files
// and of those that they include, or nil.
func (l *lookup) search(w *walk, start []int, name string) *symbol {
	files := l.declaring[name]
	if len(files) == 0 {
		return nil // whatever is included
	}
	l.enter(w, start)
	s, isKnown := w.known[name]
	if !isKnown {
		if at := w.nearest(files); at >= 0 {
			s = l.scopes[files[at]][0].find(name)
		}
		w.known[name] = s
	}
	return s
}

// nearest returns the index of the file that the walk reaches first, or -1 if
// it reaches none of them. The files are in ascending order. If one occurs
// several times, the index is the first of them.
func (w *walk) nearest(files []int) int {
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

// enter finds the order of a walk, unless it is that of the last one with the
// same start: each file is followed by the files that it includes itself, and
// then by the file of the next directive. No file occurs twice, so cycles end.
func (l *lookup) enter(w *walk, start []int) {
	if slices.Equal(start, w.start) {
		return
	}
	for _, i := range w.order {
		w.position[i] = -1
	}
	w.start, w.order, w.known = append(w.start[:0], start...), w.order[:0], map[string]*symbol{}

	// The list of open files is not on the stack of the program, so that no
	// chain is too long.
	var open []int
	add := func(files []int) {
		for _, file := range slices.Backward(files) {
			if w.position[file] < 0 {
				open = append(open, file)
			}
		}
	}
	add(start)
	for len(open) > 0 {
		next := open[len(open)-1]
		open = open[:len(open)-1]
		if w.position[next] >= 0 {
			continue
		}
		w.position[next] = len(w.order)
		w.order = append(w.order, next)
		add(l.files[next].Included)
	}
}
