package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

// workspace is the temporary directory of one run. It is in the directory
// build of the repository, which Git ignores, because only a directory on the
// same volume can be renamed to dist.
type workspace struct {
	parent   string // build
	created  bool   // parent did not exist before
	dir      string
	programs string
	files    string // becomes dist
	previous string // gets the old dist
}

func newWorkspace(root string) (w workspace, err error) {
	w.parent = filepath.Join(root, "build")
	err = os.Mkdir(w.parent, 0o777)
	w.created = err == nil
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return w, err
	}
	if w.dir, err = os.MkdirTemp(w.parent, "release-"); err != nil {
		return w, err
	}
	w.programs, w.files, w.previous = filepath.Join(w.dir, "programs"), filepath.Join(w.dir, "dist"), filepath.Join(w.dir, "previous")
	return w, errors.Join(os.Mkdir(w.programs, 0o777), os.Mkdir(w.files, 0o777))
}

// remove deletes everything that this run has created. It never deletes the
// previous files: if they are still there, the directory stays.
func (w workspace) remove() error {
	err := errors.Join(os.RemoveAll(w.programs), os.RemoveAll(w.files))
	if _, statErr := os.Lstat(w.previous); err != nil || !errors.Is(statErr, fs.ErrNotExist) {
		return err // the message about the previous files was already written
	}
	if err := os.Remove(w.dir); err != nil {
		return err
	}
	if w.created {
		os.Remove(w.parent) // fails if another run uses it, which is right
	}
	return nil
}

func (r release) destination() string { return filepath.Join(r.root, "dist") }

// fileNames returns the names of all files of the release.
func (r release) fileNames() []string {
	names := []string{checksumsFile}
	for _, p := range platforms {
		names = append(names, r.archiveName(p))
	}
	return names
}

// inspect reads the release in a directory, which is dist or its later place.
// The result is nil if the directory is missing or empty. Everything that is no
// complete and undamaged release of this version is an error, because the tool
// must not delete files that it has not created. The errors do not name the
// directory, because the files can be in another one when the user reads them.
//
// Only the names of fileNames lead to files. The content of checksums.txt is
// compared, but never interpreted.
func (r release) inspect(dir string) (bundle, error) {
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, err
	case !info.IsDir(): // also a link
		return nil, errors.New("it is not a directory")
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	names := r.fileNames()
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !slices.Contains(names, entry.Name()) {
			return nil, fmt.Errorf("it contains %q, which is no file of version %s; move or delete it first", entry.Name(), r.version)
		}
	}
	files := bundle{}
	for _, name := range names {
		sum, err := hashFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("it is no complete release: %q is missing; move or delete the other files first", name)
		} else if err != nil {
			return nil, err
		}
		files[name] = sum
	}
	if files[checksumsFile] != sha256.Sum256(files.checksums()) {
		return nil, fmt.Errorf("it is no undamaged release: %s does not match the archives; move or delete the files first", checksumsFile)
	}
	return files, nil
}

// inspectAgain makes sure that a directory still contains the same files.
func (r release) inspectAgain(dir string, before bundle) error {
	now, err := r.inspect(dir)
	if err == nil && !maps.Equal(before, now) {
		err = errors.New("it contains another release")
	}
	if err != nil {
		return fmt.Errorf("%s has changed while the release was built: %w", r.destination(), err)
	}
	return nil
}

func hashFile(path string) (sum checksum, err error) {
	file, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer file.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, file)
	return checksum(hash.Sum(nil)), err
}

// publish replaces dist as a whole, so it never contains files of two builds.
// The previous files are compared with their state at the start after they were
// moved away, where nobody looks for them, and again before they are deleted.
func (r release) publish(w workspace, before bundle) error {
	err := r.rename(r.destination(), w.previous)
	hasPrevious := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot replace the previous files: %w", err)
	}
	if hasPrevious {
		err = r.inspectAgain(w.previous, before)
	} else {
		err = nil
	}
	if err == nil {
		if err = r.rename(w.files, r.destination()); err != nil {
			err = fmt.Errorf("cannot publish the new files: %w", err)
		}
	}
	if err != nil {
		if hasPrevious {
			if restoreErr := r.rename(w.previous, r.destination()); restoreErr != nil {
				return fmt.Errorf("the previous files are in %s: %w", w.previous, errors.Join(err, restoreErr))
			}
		}
		return err
	}
	if hasPrevious {
		err := r.inspectAgain(w.previous, before)
		if err == nil {
			err = r.removePrevious(w.previous, before)
		}
		if err != nil {
			fmt.Fprintf(r.out, "warning: the previous files are still in %s: %v\n", w.previous, err)
		}
	}
	return nil
}

// removePrevious deletes the files of a release one by one, and then their
// directory, which must be empty.
func (r release) removePrevious(dir string, files bundle) error {
	var problems []error
	for name := range files {
		problems = append(problems, os.Remove(filepath.Join(dir, name)))
	}
	return errors.Join(append(problems, os.Remove(dir))...)
}
