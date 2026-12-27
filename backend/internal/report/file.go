package report

import (
	"errors"
	"fmt"
	"io/fs"

	"legacyscope/internal/model"
)

// tempPattern gives names that the scanner ignores.
const tempPattern = ".legacyscope-report-*.tmp"

// WriteFile writes the report to a file. An existing report is replaced only
// after the new one is complete, so it survives every earlier error.
//
// The files of the result are source files of the project in projectRoot. They
// are never overwritten, whatever path leads to them.
func WriteFile(outputPath, projectRoot string, result *model.AnalysisResult) error {
	if err := writeFile(osFiles{}, outputPath, projectRoot, result); err != nil {
		return fmt.Errorf("cannot write the report to %q: %w", outputPath, err)
	}
	return nil
}

func writeFile(files fileSystem, outputPath, projectRoot string, result *model.AnalysisResult) error {
	if result == nil {
		return errors.New("there is no result")
	}
	d := destination{files: files, path: outputPath, root: projectRoot, sources: result.Files}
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
		err = files.Rename(temp.Name(), outputPath)
	}
	if err != nil {
		return errors.Join(err, files.Remove(temp.Name()))
	}
	return nil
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
