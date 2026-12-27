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

	// The files in which the names of the current file are searched: the file
	// itself, then those it includes, directly or not.
	current  int
	order    []int
	position []int // of each file in this list; -1 if it is not in it

	known map[string]*symbol // earlier answers for names from included files
}

func newLookup(files *Result, table *symbolTable) *lookup {
	l := &lookup{files: files.Files, scopes: table.scopes, declaring: map[string][]int{}, current: -1, position: make([]int, len(files.Files))}
	for i := range l.position {
		l.position[i] = -1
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
	files := l.declaring[name]
	if len(files) == 0 {
		return nil // whatever is included
	}
	l.enter(file)
	s, isKnown := l.known[name]
	if !isKnown {
		if file := l.nearest(files); file >= 0 {
			s = l.scopes[file][0].find(name)
		}
		l.known[name] = s
	}
	return s
}

// nearest returns the first of the given files, which are in ascending order,
// that a search from the current file reaches. It is -1 if there is none.
func (l *lookup) nearest(files []int) int {
	if len(files) > len(l.order) {
		for _, file := range l.order {
			if _, found := slices.BinarySearch(files, file); found {
				return file
			}
		}
		return -1
	}
	best := -1
	for _, file := range files {
		if at := l.position[file]; at >= 0 && (best < 0 || at < l.position[best]) {
			best = file
		}
	}
	return best
}

// enter makes a file the current one and finds the order of its search: an
// included file is followed by the files that it includes itself, and then by
// the file of the next directive. No file occurs twice, so cycles end.
func (l *lookup) enter(file int) {
	if file == l.current {
		return
	}
	for _, i := range l.order {
		l.position[i] = -1
	}
	l.current, l.order, l.known = file, l.order[:0], map[string]*symbol{}

	// The list of open files is not on the stack of the program, so that no
	// chain is too long.
	open := []int{file}
	for len(open) > 0 {
		next := open[len(open)-1]
		open = open[:len(open)-1]
		if l.position[next] >= 0 {
			continue
		}
		l.position[next] = len(l.order)
		l.order = append(l.order, next)
		for _, included := range slices.Backward(l.files[next].Included) {
			if l.position[included] < 0 {
				open = append(open, included)
			}
		}
	}
}
