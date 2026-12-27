package resolver

import (
	"slices"
	"strings"
	"unicode"

	"legacyscope/internal/model"
)

// fileIndex finds files by the patterns of include directives.
//
// Every file is stored under keys that start with its name and go on with its
// directories from the inside out. The files that a pattern with "**/" matches
// therefore stand next to each other in the sorted list, and files with the
// same name in other libraries are not looked at.
type fileIndex struct {
	entries []indexEntry    // sorted by key
	found   map[query][]int // results of earlier searches
}

type indexEntry struct {
	key  string
	file int
}

// query is a pattern in the form of the keys.
type query struct {
	key          string
	anyDirectory bool // the key can be followed by more directories
}

// newFileIndex returns the index of the given files. The numbers it finds are
// positions in this list.
func newFileIndex(files []model.SourceFile) *fileIndex {
	index := &fileIndex{found: map[query][]int{}}
	for i, file := range files {
		index.add(i, "", file.Path)
		// NAME.* matches every file whose name starts with NAME and a dot.
		directory, name := splitPath(file.Path)
		for end := strings.LastIndexByte(name, '.'); end >= 0; end = strings.LastIndexByte(name[:end], '.') {
			index.add(i, file.Language, directory+name[:end])
		}
	}
	slices.SortFunc(index.entries, func(a, b indexEntry) int { return strings.Compare(a.key, b.key) })
	return index
}

func (index *fileIndex) add(file int, language model.Language, path string) {
	index.entries = append(index.entries, indexEntry{indexKey(language, path), file})
}

// find returns the files that match the first pattern with any match, in
// ascending order. The including file has the given language. The result must
// not be changed.
func (index *fileIndex) find(language model.Language, patterns []string) []int {
	for _, pattern := range patterns {
		if files := index.match(language, pattern); len(files) > 0 {
			return files
		}
	}
	return nil
}

// match returns the files that match a pattern. Only "**/" at its start and
// ".*" at its end have a special meaning.
func (index *fileIndex) match(language model.Language, pattern string) []int {
	path, anyDirectory := strings.CutPrefix(pattern, "**/")
	path, anySuffix := strings.CutSuffix(path, ".*")
	if !anySuffix {
		language = ""
	}
	q := query{indexKey(language, path), anyDirectory}
	files, known := index.found[q]
	if known {
		return files
	}
	first, _ := slices.BinarySearchFunc(index.entries, q.key, func(e indexEntry, key string) int { return strings.Compare(e.key, key) })
	for _, e := range index.entries[first:] {
		if e.key != q.key && !(anyDirectory && strings.HasPrefix(e.key, q.key)) {
			break
		}
		files = append(files, e.file)
	}
	slices.Sort(files)
	index.found[q] = files
	return files
}

// indexKey returns the key of a path, such as "RPGLE/PRICE/QRPGLESRC/LIB/" for
// LIB/QRPGLESRC/PRICE. The language is empty if the path is complete with its
// extension.
func indexKey(language model.Language, path string) string {
	parts := strings.Split(foldCase(path), "/")
	slices.Reverse(parts)
	return string(language) + "/" + strings.Join(parts, "/") + "/"
}

// foldCase returns the same text for all texts that differ only in case, as
// strings.EqualFold understands it.
func foldCase(text string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for other := unicode.SimpleFold(r); other != r; other = unicode.SimpleFold(other) {
			least = min(least, other)
		}
		return least
	}, text)
}

// splitPath splits a path after its last slash.
func splitPath(path string) (directory, name string) {
	i := strings.LastIndexByte(path, '/') + 1
	return path[:i], path[i:]
}
