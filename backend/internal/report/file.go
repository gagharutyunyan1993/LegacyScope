package report

import (
	"errors"
	"fmt"
	"io/fs"

	"legacyscope/internal/model"
)

// tempPattern gives names that the scanner ignores.
const tempPattern = ".legacyscope-report-*.tmp"

// WriteMode says what happens if the report file already exists.
type WriteMode uint8

const (
	// CreateOnly never replaces a file. The error is fs.ErrExist, and also
	// ErrWouldOverwrite if Overwrite would replace the file.
	CreateOnly WriteMode = iota
	// Overwrite replaces an existing file, whatever it contains.
	Overwrite
)

// ErrWouldOverwrite means that the path leads to an existing file which the mode
// Overwrite would replace: only the mode CreateOnly forbids it. It is also an
// fs.ErrExist. That error alone means that something has taken the name directly
// before the report got it, and that it is not known what it is.
var ErrWouldOverwrite = fmt.Errorf("it would be replaced: %w", fs.ErrExist)

// ErrTemporaryFileLeft means that the report was created and is complete, but
// has a second, temporary name that could not be removed.
var ErrTemporaryFileLeft = errors.New("the report is complete, but its temporary file was not removed")

// WriteFile writes the report to a file. An existing file is replaced only in
// the mode Overwrite and only after the new report is complete, so it survives
// every earlier error.
//
// The files of the result are source files of the project in projectRoot. They
// are never overwritten, whatever path leads to them.
func WriteFile(outputPath, projectRoot string, result *model.AnalysisResult, mode WriteMode) error {
	if err := writeFile(osFiles{}, outputPath, projectRoot, result, mode); err != nil {
		return fmt.Errorf("report file %q: %w", outputPath, err)
	}
	return nil
}

func writeFile(files fileSystem, outputPath, projectRoot string, result *model.AnalysisResult, mode WriteMode) error {
	if result == nil {
		return errors.New("there is no result")
	}
	if mode > Overwrite {
		return fmt.Errorf("unknown write mode %d", mode)
	}
	d := destination{files: files, mode: mode, path: outputPath, root: projectRoot, sources: result.Files}
	if err := d.checkEncoding(); err != nil {
		return err
	}
	existing, err := d.check()
	if err != nil {
		return err
	}
	dir, _ := splitPath(outputPath)
	temp, err := files.CreateTemp(dir, tempPattern)
	if err != nil {
		return err
	}
	err = writeTemp(temp, existing, result)
	if err == nil {
		_, err = d.check() // writing takes time
	}
	if err == nil {
		err = publish(files, temp.Name(), outputPath, mode)
	}
	if err == nil && mode == Overwrite {
		return nil // the temporary name is gone
	}
	removeErr := files.Remove(temp.Name())
	switch {
	case removeErr == nil:
		return err // Join would wrap even a single error
	case err == nil:
		return fmt.Errorf("%w: %w", ErrTemporaryFileLeft, removeErr)
	}
	return errors.Join(err, removeErr)
}

// publish gives the temporary file its final name. In the mode CreateOnly, this
// is a second name: unlike Rename, Link fails if a file has the name, even if
// it appeared after the last check.
func publish(files fileSystem, from, to string, mode WriteMode) error {
	if mode == Overwrite {
		return files.Rename(from, to)
	}
	err := files.Link(from, to)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrExist):
		return fs.ErrExist // the name of the temporary file would only confuse
	}
	return fmt.Errorf("cannot create the file with a hard link, which protects existing files: %w", err)
}

// writeTemp writes and closes the temporary file. It gets the permissions of
// the file that it will replace; existing can be nil.
func writeTemp(temp tempFile, existing fs.FileInfo, result *model.AnalysisResult) error {
	err := Write(temp, result)
	if err == nil && existing != nil {
		err = copyPermissions(temp, existing)
	}
	if err == nil {
		err = temp.Sync()
	}
	return errors.Join(err, temp.Close())
}

func copyPermissions(temp tempFile, existing fs.FileInfo) error {
	info, err := temp.Stat()
	if want := existing.Mode().Perm(); err == nil && info.Mode().Perm() != want {
		err = temp.Chmod(want) // not supported by all file systems, so only if necessary
	}
	return err
}
