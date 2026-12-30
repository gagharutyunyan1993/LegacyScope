package resolver

import (
	"fmt"

	"legacyscope/internal/model"
)

// declaredFiles are the native files with one name in a scope that are used.
type declaredFiles struct {
	last *symbol

	// covered is the number of the last branch in which one of the files always
	// counts, whatever the conditions are. It is that of the last file, or of a
	// branch around it.
	covered int

	// alternatives contains how many branches of a block are covered, by the
	// number of the block.
	alternatives map[int]int
}

// declareFile is declare for a native file of the given unit. Conditions are
// not evaluated, so a file is only a duplicate if an earlier one counts
// whenever it counts itself. The result says so if it is one, and is empty
// otherwise.
//
// Only the last covered branch can be around the new file: while a covered
// branch is open, all other files with the name are duplicates, so no other
// one gets covered.
func (s *scope) declareFile(unit *model.ParsedUnit, added *symbol) (problem string) {
	files := s.files[added.Name]
	switch {
	case files == nil:
		files = &declaredFiles{}
		if s.files == nil {
			s.files = map[string]*declaredFiles{}
		}
		s.files[added.Name] = files
	case unit.IsInBranch(added.Branch, files.last.Branch):
		return alreadyDeclared(files.last)
	case unit.IsInBranch(added.Branch, files.covered):
		return fmt.Sprintf("File \"%s\" is already declared in every branch of the preceding conditional block. This declaration is ignored.", added.Name)
	}
	files.last = added
	files.cover(unit, added.Branch)
	return ""
}

// cover notes that one of the files counts whenever a branch does. If that is
// true for all branches of a block of which one always counts, it is also true
// for the branch around the block.
func (f *declaredFiles) cover(unit *model.ParsedUnit, branch int) {
	for f.covered = branch; f.covered > 0; {
		b := unit.Branches[f.covered-1]
		if b.Alternatives == 0 {
			return
		}
		if f.alternatives == nil {
			f.alternatives = map[int]int{}
		}
		f.alternatives[b.Block]++
		if f.alternatives[b.Block] < b.Alternatives {
			return
		}
		f.covered = b.Around
	}
}

// alreadyDeclared returns the message for a declaration whose name another one
// has.
func alreadyDeclared(first *symbol) string {
	return fmt.Sprintf("\"%s\" is already declared in line %d. Only the first declaration is used.", first.Name, first.Location.StartLine)
}
