package resolver

import (
	"cmp"
	"maps"
	"slices"

	"legacyscope/internal/model"
)

// lookup finds the meaning of names in the files of a project.
//
// A file here is a reading of one, by its index in Result.Readings.
type lookup struct {
	scopes     [][]*scope
	isIncluded []bool // of each file
	names      map[string]usedName
	nearest    *nearest
}

// usedName is a name that is looked up. It contains the numbers of two lists of
// files for nearest: those in which the name can be used at file level, and
// those where this is still so without contextual constants. A list without a
// file that something includes does not exist, and its number is noList.
type usedName struct{ all, others int }

const noList = -1

// newLookup prepares the search for the given names. Others are not found in the
// included files.
func newLookup(table *symbolTable, names map[string]bool) *lookup {
	l := &lookup{scopes: table.scopes, isIncluded: includedFiles(table.scopes), names: map[string]usedName{}}
	declaring := map[string][]int{}
	for i, isIncluded := range l.isIncluded {
		if !isIncluded || l.scopes[i] == nil || len(names) == 0 {
			continue
		}
		file := l.scopes[i][0]
		for name, declared := range file.names {
			if names[name] && declared.isVisible() {
				declaring[name] = append(declaring[name], i)
			}
		}
		for name := range file.fields {
			if names[name] && !file.names[name].isVisible() {
				declaring[name] = append(declaring[name], i)
			}
		}
	}
	// Names from the same file get numbers next to each other, so that they are
	// in the same parts of the tables.
	declared := slices.SortedFunc(maps.Keys(declaring), func(a, b string) int {
		return cmp.Or(cmp.Compare(declaring[a][0], declaring[b][0]), cmp.Compare(a, b))
	})
	var lists [][]int
	for _, name := range declared {
		all, used := declaring[name], usedName{len(lists), len(lists)}
		lists = append(lists, all)
		others := slices.DeleteFunc(slices.Clone(all), func(i int) bool { return l.scopes[i][0].findOther(name) == nil })
		if len(others) == 0 {
			used.others = noList
		} else if len(others) < len(all) {
			used.others = len(lists)
			lists = append(lists, others)
		}
		l.names[name] = used
	}
	l.nearest = newNearest(l.scopes, l.isIncluded, lists)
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
	used, isIncluded := l.names[name]
	if !isIncluded {
		used = usedName{noList, noList}
	}
	s, at := l.search(from, name, used.all, (*scope).find)
	if s != nil && s.isContextual {
		if other, place := l.search(from, name, used.others, (*scope).findOther); other != nil && other.Kind != model.DeclarationVariable {
			return other, place
		}
	}
	return s, at
}

// search is find with a function that looks into one scope, and the list of the
// files in which it finds the name.
func (l *lookup) search(from *scope, name string, files int, find func(*scope, string) *symbol) (*symbol, *scope) {
	for at := from; at != nil; at = at.parent {
		if s := find(at, name); s != nil {
			return s, at
		}
		if files != noList {
			if file := l.nearest.file(at, files); file >= 0 {
				return find(l.scopes[file][0], name), at
			}
		}
	}
	return nil, nil
}
