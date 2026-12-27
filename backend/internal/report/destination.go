package report

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"legacyscope/internal/model"
)

// fileSystem is the part of the package os that this package needs. Tests use
// it to produce errors.
type fileSystem interface {
	Stat(path string) (fs.FileInfo, error)
	Lstat(path string) (fs.FileInfo, error)
	CreateTemp(dir, pattern string) (tempFile, error)
	Rename(from, to string) error
	Link(from, to string) error
	Remove(path string) error
}

// tempFile is the part of os.File that this package needs.
type tempFile interface {
	io.WriteCloser
	Name() string
	Stat() (fs.FileInfo, error)
	Chmod(mode fs.FileMode) error
	Sync() error
}

type osFiles struct{}

func (osFiles) Stat(path string) (fs.FileInfo, error)            { return os.Stat(path) }
func (osFiles) Lstat(path string) (fs.FileInfo, error)           { return os.Lstat(path) }
func (osFiles) CreateTemp(dir, pattern string) (tempFile, error) { return os.CreateTemp(dir, pattern) }
func (osFiles) Rename(from, to string) error                     { return os.Rename(from, to) }
func (osFiles) Link(from, to string) error                       { return os.Link(from, to) }
func (osFiles) Remove(path string) error                         { return os.Remove(path) }

// destination is the place of a report file. Paths are never cleaned, because
// "link/.." is not always the directory that contains the link.
type destination struct {
	files   fileSystem
	mode    WriteMode
	path    string
	root    string             // of the analyzed project
	sources []model.SourceFile // must not be overwritten
}

// checkEncoding returns an error if a path is not valid UTF-8. Windows would
// replace the invalid bytes with U+FFFD and use another file.
func (d destination) checkEncoding() error {
	if !utf8.ValidString(d.path) {
		return errors.New("the path is not valid UTF-8")
	}
	if !utf8.ValidString(d.root) {
		return fmt.Errorf("the project directory %q is not valid UTF-8", d.root)
	}
	for _, source := range d.sources {
		if !utf8.ValidString(source.Path) {
			return fmt.Errorf("the path of the source file %q is not valid UTF-8", source.Path)
		}
	}
	return nil
}

// check returns an error if no report may be written to the path. Otherwise it
// returns the report that exists there, or nil.
func (d destination) check() (fs.FileInfo, error) {
	if d.path == "" {
		return nil, errors.New("there is no path")
	}
	dir, name := splitPath(d.path)
	switch windows := runtime.GOOS == "windows"; {
	case name == "", name == ".", name == "..":
		return nil, errors.New("it is a directory")
	// On Windows, a colon separates the name of a stream, some names are
	// devices, and dots and spaces at the end are ignored.
	case windows && (strings.Contains(d.path[len(filepath.VolumeName(d.path)):], ":") || !filepath.IsLocal(name) || strings.TrimRight(name, ". ") != name):
		return nil, errors.New("it is not a valid file name")
	}
	directory, err := identify(d.files.Stat, dir)
	if err != nil {
		return nil, err
	}
	existing, err := identify(d.files.Lstat, d.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		existing = nil
	case err != nil:
		return nil, err
	case existing.IsDir():
		return nil, errors.New("it is a directory")
	case !existing.Mode().IsRegular():
		return nil, errors.New("it is a link or a special file")
	case existing.Mode().Perm()&0o200 == 0:
		return nil, errors.New("it is read-only")
	}
	if err := d.protectSources(directory, name, existing); err != nil {
		return nil, err
	}
	if existing != nil && d.mode == CreateOnly {
		return nil, ErrWouldOverwrite // after the reasons that apply to both modes
	}
	return existing, nil
}

// protectSources returns an error if the destination, which is given by its
// directory and name and by the existing file or nil, is a source file.
func (d destination) protectSources(directory fs.FileInfo, name string, existing fs.FileInfo) error {
	if d.root == "" {
		return errors.New("there is no project directory")
	}
	root := asDirectory(d.root)
	if _, err := d.files.Stat(root); err != nil {
		return fmt.Errorf("cannot find the source files in the project directory: %w", err)
	}
	for _, source := range d.sources {
		sourcePath := root + filepath.FromSlash(source.Path)
		sourceDir, sourceName := splitPath(sourcePath)
		// The source may have disappeared, so compare the place, too.
		isSource, err := false, error(nil)
		if isSameName(name, sourceName) {
			isSource, err = d.isSame(directory, sourceDir)
		}
		if !isSource && err == nil && existing != nil {
			isSource, err = d.isSame(existing, sourcePath)
		}
		if err != nil {
			return fmt.Errorf("cannot protect the source file %q: %w", source.Path, err)
		}
		if isSource {
			return fmt.Errorf("it is an analyzed source file (%q)", source.Path)
		}
	}
	return nil
}

// isSame reports whether the path leads to the file.
func (d destination) isSame(file fs.FileInfo, path string) (bool, error) {
	other, err := identify(d.files.Stat, path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && os.SameFile(file, other), err
}

// identify returns a file that can be compared with others. os.SameFile says
// that files are different if it cannot find out what they are.
func identify(stat func(string) (fs.FileInfo, error), path string) (fs.FileInfo, error) {
	info, err := stat(path)
	if err == nil && !os.SameFile(info, info) {
		err = fmt.Errorf("cannot identify %q", path)
	}
	return info, err
}

// splitPath separates the last name of a path.
func splitPath(path string) (dir, name string) {
	dir, name = filepath.Split(path)
	return asDirectory(dir), name
}

// asDirectory returns the path with a separator at the end, so that names can
// be added and the system does not accept another file in place of a directory.
func asDirectory(path string) string {
	if len(path) <= 2 && path == filepath.VolumeName(path) {
		path += "." // the current directory, also of a drive such as "C:"
	}
	if !os.IsPathSeparator(path[len(path)-1]) {
		path += string(filepath.Separator)
	}
	return path
}

// isSameName compares names in one directory. Existing files are compared by
// their identity, so this matters only for a source that does not exist.
func isSameName(a, b string) bool {
	ignoresCase := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	return a == b || ignoresCase && strings.EqualFold(a, b)
}
