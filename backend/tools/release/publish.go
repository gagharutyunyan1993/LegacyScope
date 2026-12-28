package main

import (
	"errors"
	"fmt"
	"io/fs"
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

// checkDestination makes sure that dist contains nothing but files of this
// version, because all of them are replaced.
func (r release) checkDestination() error {
	info, err := os.Lstat(r.destination())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !info.IsDir(): // also a link
		return fmt.Errorf("%s is not a directory", r.destination())
	}
	entries, err := os.ReadDir(r.destination())
	if err != nil {
		return err
	}
	names := r.fileNames()
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !slices.Contains(names, entry.Name()) {
			return fmt.Errorf("%s contains %q, which is no file of version %s; move or delete it first", r.destination(), entry.Name(), r.version)
		}
	}
	return nil
}

// publish replaces dist as a whole, so it never contains files of two builds.
func (r release) publish(w workspace) error {
	err := r.rename(r.destination(), w.previous)
	hasPrevious := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot replace the previous files: %w", err)
	}
	if err := r.rename(w.files, r.destination()); err != nil {
		if hasPrevious {
			if restoreErr := r.rename(w.previous, r.destination()); restoreErr != nil {
				return fmt.Errorf("the previous files are in %s: %w", w.previous, errors.Join(err, restoreErr))
			}
		}
		return fmt.Errorf("cannot publish the new files: %w", err)
	}
	if hasPrevious {
		if err := r.removePrevious(w.previous); err != nil {
			fmt.Fprintf(r.out, "warning: some previous files are still in %s: %v\n", w.previous, err)
		}
	}
	return nil
}

// removePrevious deletes the files of the release one by one. Anything else
// that somebody has put there stays, and so does the directory.
func (r release) removePrevious(dir string) error {
	var problems []error
	for _, name := range r.fileNames() {
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			problems = append(problems, err)
		}
	}
	return errors.Join(append(problems, os.Remove(dir))...)
}
