package scanner

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

// Scanner gives access to the files of one project. Create it with New and
// close it after use.
type Scanner struct {
	root *os.Root
}

// New opens the project directory root. The directory itself may be a symbolic
// link and its name may start with a dot, because the user chose it.
func New(root string) (*Scanner, error) {
	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("cannot open the project directory: %w", err)
	}
	return &Scanner{root: r}, nil
}

// Close releases the project directory.
func (s *Scanner) Close() error {
	return s.root.Close()
}

// Discover returns the paths of all regular files of the project, relative to
// its root, with "/" as separator and sorted by Unicode code point. Files and
// directories whose names start with a dot, symbolic links and special files
// are skipped.
//
// If any directory cannot be listed, Discover returns only an error, because
// an incomplete list would silently hide dependencies.
func (s *Scanner) Discover() ([]string, error) {
	return discover(s.root.FS())
}

func discover(fsys fs.FS) ([]string, error) {
	var paths []string
	err := fs.WalkDir(fsys, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("cannot list the project directory: %w", err)
		}
		if path == "." {
			return nil
		}
		if isHidden(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return nil
		}
		// JSON can only contain Unicode text, so such a path would be changed in
		// the report and could become equal to another one.
		if !utf8.ValidString(path) {
			return fmt.Errorf("the file name %q is not valid Unicode; rename it to analyze the project", path)
		}
		if !entry.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// The walk visits "a/x" before "a.b". The order of UTF-8 bytes is the order
	// of code points.
	slices.Sort(paths)
	return paths, nil
}

// isHidden reports whether a file or directory is skipped because of its name.
func isHidden(name string) bool {
	return strings.HasPrefix(name, ".")
}
