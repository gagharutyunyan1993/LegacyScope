package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"legacyscope/internal/tempdir"
)

// TestExportReport writes the report of the largest "Mass Dependency" project to
// the new file that LEGACYSCOPE_EXPORT names. The performance checks of the
// frontend use it. Without the variable, there is nothing to do. The report has
// an impact analysis if LEGACYSCOPE_EXPORT_TARGET names its target.
func TestExportReport(t *testing.T) {
	file := os.Getenv("LEGACYSCOPE_EXPORT")
	if file == "" {
		t.Skip("LEGACYSCOPE_EXPORT is not set")
	}
	arguments := exportTo(file, create(t, massDependency(1000)))
	if target := os.Getenv("LEGACYSCOPE_EXPORT_TARGET"); target != "" {
		arguments[0] = "impact"
		arguments = append(arguments, "--target", target)
	}
	succeed(t, "", arguments...)
}

// exportTo returns the arguments that write the report of a project to a file.
// The command line creates only new files, and only complete ones.
func exportTo(file, project string) []string {
	return []string{"analyze", project, "--name", "Mass Dependency", "--output", file}
}

// TestExportKeepsExistingFile runs the test above like the frontend does.
func TestExportKeepsExistingFile(t *testing.T) {
	file := filepath.Join(tempdir.New(t), "report.json")
	noError(t, os.WriteFile(file, []byte("review-only"), 0o666))
	command := exec.Command(os.Args[0], "-test.run=^TestExportReport$")
	command.Env = append(os.Environ(), "LEGACYSCOPE_EXPORT="+file)
	if output, err := command.CombinedOutput(); err == nil {
		t.Errorf("the export must fail, but it reports\n%s", output)
	}
	checkFile(t, file, "review-only")
}

func TestExportCreatesOnlyNewFiles(t *testing.T) {
	project := create(t, massDependency(1))
	report := succeed(t, "", "analyze", project, "--name", "Mass Dependency")

	for _, test := range []struct {
		name    string
		prepare func(file, other string) error // creates what exists at the destination
		check   func(t *testing.T, file, other string)
	}{
		{"file", func(file, _ string) error { return os.WriteFile(file, []byte("old"), 0o666) }, func(t *testing.T, file, _ string) { checkFile(t, file, "old") }},
		{"directory", func(file, _ string) error { return os.Mkdir(file, 0o777) }, func(t *testing.T, file, _ string) {
			if entries, err := os.ReadDir(file); err != nil || len(entries) > 0 {
				t.Errorf("got %v, %v", entries, err)
			}
		}},
		{"link to a file", func(file, other string) error {
			noError(t, os.WriteFile(other, []byte("other"), 0o666))
			return os.Symlink(other, file)
		}, func(t *testing.T, file, other string) { checkFile(t, other, "other"); checkLink(t, file, other) }},
		{"link to nothing", func(file, other string) error { return os.Symlink(other, file) }, func(t *testing.T, file, other string) {
			checkLink(t, file, other)
			if _, err := os.Lstat(other); !os.IsNotExist(err) {
				t.Errorf("the export followed the link: %v", err)
			}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := tempdir.New(t)
			file, other := filepath.Join(dir, "report.json"), filepath.Join(dir, "other.json")
			if err := test.prepare(file, other); err != nil {
				t.Skip(err) // links need special rights on Windows
			}
			before := namesIn(t, dir)
			if code, stdout, stderr, err := execute(exportTo(file, project)...); err != nil || code == 0 || stdout != "" || stderr == "" {
				t.Errorf("got the exit code %d, %q, %q, %v", code, stdout, stderr, err)
			}
			test.check(t, file, other)
			if after := namesIn(t, dir); after != before {
				t.Errorf("the directory contains %s instead of %s", after, before)
			}
		})
	}

	t.Run("several at once", func(t *testing.T) {
		dir := tempdir.New(t)
		file := filepath.Join(dir, "report.json")
		var group sync.WaitGroup
		var created atomic.Int32
		for range 8 {
			group.Go(func() {
				if code, _, _, err := execute(exportTo(file, project)...); err != nil {
					t.Error(err)
				} else if code == 0 {
					created.Add(1)
				}
			})
		}
		group.Wait()
		if created.Load() != 1 {
			t.Errorf("%d exports created the file, want 1", created.Load())
		}
		checkFile(t, file, report)
		if names := namesIn(t, dir); names != "report.json" {
			t.Errorf("the directory contains %s", names)
		}
	})

	t.Run("failed analysis", func(t *testing.T) {
		dir := tempdir.New(t)
		if code, _, _, err := execute(exportTo(filepath.Join(dir, "report.json"), filepath.Join(dir, "missing"))...); err != nil || code == 0 {
			t.Errorf("got the exit code %d, %v", code, err)
		}
		if names := namesIn(t, dir); names != "" {
			t.Errorf("the directory contains %s", names)
		}
	})
}

func checkFile(t *testing.T, file, want string) {
	t.Helper()
	if content, err := os.ReadFile(file); err != nil || string(content) != want {
		t.Errorf("%s has %d bytes, want the %d bytes of %.40q: %v", filepath.Base(file), len(content), len(want), want, err)
	}
}

func checkLink(t *testing.T, file, want string) {
	t.Helper()
	if target, err := os.Readlink(file); err != nil || target != want {
		t.Errorf("the link leads to %q, want %q: %v", target, want, err)
	}
}

// namesIn returns the names in a directory, separated by spaces.
func namesIn(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	noError(t, err)
	var names string
	for _, entry := range entries {
		if names != "" {
			names += " "
		}
		names += entry.Name()
	}
	return names
}
