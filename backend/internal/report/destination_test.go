package report

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/model"
)

const onWindows = runtime.GOOS == "windows"

// sourceFiles are the analyzed files of the test project, with all statuses.
var sourceFiles = []model.SourceFile{
	{Path: "src/ORDER.sqlrpgle", Status: model.SourceStatusParsed}, {Path: "src/PAYMENT.rpgle", Status: model.SourceStatusPartial},
	{Path: "src/BROKEN.rpgle", Status: model.SourceStatusFailed}, {Path: "copybooks/invoice.rpgleinc", Status: model.SourceStatusParsed}, {Path: "legacy/old.cbl", Status: model.SourceStatusSkipped},
}

// tempDir returns a new directory. On Windows, other programs such as a virus
// scanner can hold a new file for some milliseconds. Unlike t.TempDir, the
// cleanup waits for them, but not forever: a file that this package leaves open
// is an error.
func tempDir(t testing.TB) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "legacyscope")
	noError(t, err)
	t.Cleanup(func() {
		err := os.RemoveAll(dir)
		for start := time.Now(); err != nil && time.Since(start) < 5*time.Second; err = os.RemoveAll(dir) {
			time.Sleep(5 * time.Millisecond)
		}
		if err != nil {
			t.Error(err)
		}
	})
	return dir
}

// newProject creates the directory "project" with the source files and an old
// report in a new current directory, which it returns.
func newProject(t testing.TB) string {
	t.Helper()
	base := tempDir(t)
	t.Chdir(base)
	for _, dir := range []string{"project/reports", "project/src", "project/copybooks", "project/legacy", "outside"} {
		noError(t, os.MkdirAll(dir, 0o777))
	}
	for _, file := range sourceFiles {
		noError(t, os.WriteFile("project/"+file.Path, []byte("source "+file.Path), 0o666))
	}
	noError(t, os.WriteFile("project/reports/analysis.json", []byte(previous), 0o666))
	return base
}

const previous = "previous valid report"

func noError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// linkDirectory creates a symbolic link to a directory, or a junction if the
// user has no right to create links on Windows.
func linkDirectory(t testing.TB, target, link string) {
	t.Helper()
	target, err := filepath.Abs(target)
	noError(t, err)
	if err = os.Symlink(target, link); err != nil && onWindows {
		err = exec.Command("cmd", "/c", "mklink", "/J", filepath.FromSlash(link), target).Run()
	}
	noError(t, err)
}

// linkFile creates a symbolic link, which can be broken.
func linkFile(t testing.TB, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if onWindows {
			t.Skip("this user cannot create symbolic links")
		}
		t.Fatal(err)
	}
}

const (
	accepted  = ""
	isSource  = "is an analyzed source file"
	isLink    = "is a link or a special file"
	isDir     = "is a directory"
	notAName  = "is not a valid file name"
	exists    = "file already exists"
	anyReason = "cannot"
)

type destinationTest struct {
	name    string
	prepare func(t testing.TB) // can be nil
	output  string
	want    string // accepted, or a part of the error
}

func destinationTests(base string) []destinationTest {
	tests := []destinationTest{
		{"source", nil, "project/src/ORDER.sqlrpgle", isSource},
		{"absolute path", nil, filepath.Join(base, "project/src/ORDER.sqlrpgle"), isSource},
		{"detour", nil, "project/src/../src/ORDER.sqlrpgle", isSource},
		{"copybook", nil, "project/copybooks/invoice.rpgleinc", isSource},
		{"skipped source", nil, "project/legacy/old.cbl", isSource},
		{"failed source", nil, "project/src/BROKEN.rpgle", isSource},
		{"link to a source", func(t testing.TB) { linkFile(t, filepath.Join(base, "project/src/ORDER.sqlrpgle"), "report.json") }, "report.json", isLink},
		{"hard link to a source", func(t testing.TB) { noError(t, os.Link("project/src/ORDER.sqlrpgle", "report.json")) }, "report.json", isSource},
		{"source through a linked directory", func(t testing.TB) { linkDirectory(t, "project/src", "link") }, "link/ORDER.sqlrpgle", isSource},
		{"existing report", nil, "project/reports/analysis.json", accepted},
		{"new report in the project", nil, "project/report.json", accepted},
		{"report outside of the project", nil, "outside/report.json", accepted},

		{"no directory in the path", nil, "report.json", accepted},
		{"spaces, Unicode, no extension", nil, "outside/Отчёт 日本 😀", accepted},
		{"name that looks like a hidden file", nil, "outside/.report", accepted},
		{"report through a linked directory", func(t testing.TB) { linkDirectory(t, "project/reports", "link") }, "link/analysis.json", accepted},
		{"name of a source in another directory", nil, "outside/ORDER.sqlrpgle", accepted},
		{"link and back", func(t testing.TB) { linkDirectory(t, "project/copybooks", "link") }, "link/../legacy/old.cbl", anyReason},

		{"empty path", nil, "", "no path"},
		{"missing directory", nil, "missing/report.json", anyReason},
		{"file as directory", nil, "project/src/ORDER.sqlrpgle/report.json", anyReason},
		{"directory", nil, "outside", isDir},
		{"directory with separator", nil, "outside/", isDir},
		{"new name with separator", nil, "outside/new/", isDir},
		{"current directory", nil, ".", isDir},
		{"parent directory", nil, "project/..", isDir},
		{"root directory", nil, "/", isDir},
		{"link to a directory", func(t testing.TB) { linkDirectory(t, "outside", "link") }, "link", isLink},
		{"broken link", func(t testing.TB) { linkFile(t, "missing.json", "report.json") }, "report.json", isLink},
		{"read-only report", func(t testing.TB) { noError(t, os.Chmod("project/reports/analysis.json", 0o444)) }, "project/reports/analysis.json", "is read-only"},

		// The path still belongs to a source that disappeared after the scan.
		{"missing source", removeSource, "project/src/PAYMENT.rpgle", isSource},
		{"missing source, absolute path", removeSource, filepath.Join(base, "project", "src", "PAYMENT.rpgle"), isSource},
		{"missing source through a linked directory", func(t testing.TB) { removeSource(t); linkDirectory(t, "project/src", "link") }, "link/PAYMENT.rpgle", isSource},
		{"name of a missing source elsewhere", removeSource, "outside/PAYMENT.rpgle", accepted},
		{"missing directory of sources", func(t testing.TB) { noError(t, os.RemoveAll("project/legacy")) }, "outside/old.cbl", accepted},
	}

	// The file system decides whether another case is another file.
	want := accepted
	if _, err := os.Stat("project/src/order.SQLRPGLE"); err == nil {
		want = isSource
	}
	tests = append(tests, destinationTest{"other case", nil, "project/src/order.SQLRPGLE", want}, destinationTest{"missing source, other case", removeSource, "project/src/payment.RPGLE", want})

	if onWindows {
		tests = append(tests, []destinationTest{
			{"backslashes", nil, `project\src\ORDER.sqlrpgle`, isSource},
			{"long path syntax", nil, `\\?\` + filepath.Join(base, "project", "src", "ORDER.sqlrpgle"), isSource},
			{"path relative to a drive", nil, filepath.VolumeName(base) + "report.json", accepted},
			{"source relative to a drive", nil, filepath.VolumeName(base) + `project\src\ORDER.sqlrpgle`, isSource},
			{"stream of a source", nil, "project/src/ORDER.sqlrpgle:report", notAName},
			{"content of a source as stream", nil, "project/src/ORDER.sqlrpgle::$DATA", notAName},
			{"stream of a directory", nil, "outside:report/x.json", notAName},
			{"device", nil, "NUL", notAName},
			{"missing device", nil, "outside/COM1", notAName},
			{"dot at the end", nil, "outside/report.json.", notAName},
			{"space at the end", nil, "outside/report.json ", notAName},
		}...)
	} else {
		tests = append(tests, destinationTest{"characters that Windows does not allow", nil, `outside/a:b\c. `, accepted})
	}
	return tests
}

func removeSource(t testing.TB) {
	noError(t, os.Remove("project/src/PAYMENT.rpgle"))
}

func checkReason(t *testing.T, err error, want string) {
	t.Helper()
	if (err == nil) != (want == accepted) || err != nil && !strings.Contains(err.Error(), want) {
		t.Errorf("got error %v, want %q", err, want)
	}
}

func TestDestinations(t *testing.T) {
	for i, tt := range destinationTests(newProject(t)) {
		t.Run(tt.name, func(t *testing.T) {
			tt := destinationTests(newProject(t))[i]
			if tt.prepare != nil {
				tt.prepare(t)
			}
			d := destination{mode: Overwrite, files: osFiles{}, path: tt.output, root: "project", sources: sourceFiles}
			info, err := d.check()

			// ErrWouldOverwrite says that the other mode is the only thing
			// that is missing.
			d.mode = CreateOnly
			_, createErr := d.check()
			if want := err == nil && info != nil; errors.Is(createErr, ErrWouldOverwrite) != want {
				t.Errorf("CreateOnly: got %v, but %v for Overwrite", createErr, err)
			} else if !want && fmt.Sprint(createErr) != fmt.Sprint(err) {
				t.Errorf("CreateOnly: got %v, want %v", createErr, err)
			}

			if tt.want == anyReason && err != nil {
				return
			}
			checkReason(t, err, tt.want)
			if _, missing := os.Stat(tt.output); err == nil && (info == nil) != (missing != nil) {
				t.Errorf("got %v for the existing file", info)
			}
		})
	}
}

func TestDeviceAsDestination(t *testing.T) {
	newProject(t)
	d := destination{mode: Overwrite, files: osFiles{}, path: os.DevNull, root: "project", sources: sourceFiles}
	if _, err := d.check(); err == nil {
		t.Errorf("%s was accepted", os.DevNull)
	}
}

func TestProjectRoots(t *testing.T) {
	base := newProject(t)
	linkDirectory(t, "project", "link")
	roots := []string{"project", "project/", "./project", "project/src/..", filepath.Join(base, "project"), "link", filepath.Join(base, "link"), "link/."}
	if onWindows {
		roots = append(roots, `\\?\`+filepath.Join(base, "project"), filepath.VolumeName(base)+"project")
	}
	outputs := map[string]string{"project/src/ORDER.sqlrpgle": isSource, "link/src/ORDER.sqlrpgle": isSource, "link/src/GONE.rpgle": isSource, "project/report.json": accepted, "link/report.json": accepted}
	sources := append([]model.SourceFile{{Path: "src/GONE.rpgle"}}, sourceFiles...)
	for _, root := range roots {
		for output, want := range outputs {
			d := destination{mode: Overwrite, files: osFiles{}, path: output, root: root, sources: sources}
			_, err := d.check()
			checkReason(t, err, want)
		}
	}
	t.Run("current directory", func(t *testing.T) {
		t.Chdir("project")
		roots := []string{"."}
		if onWindows {
			roots = append(roots, filepath.VolumeName(base))
		}
		for _, root := range roots {
			d := destination{mode: Overwrite, files: osFiles{}, path: "src/ORDER.sqlrpgle", root: root, sources: sourceFiles}
			_, err := d.check()
			checkReason(t, err, isSource)
		}
	})
	// Without the project, nothing is known about the sources.
	for _, root := range []string{"", "missing", "project/src/ORDER.sqlrpgle"} {
		d := destination{mode: Overwrite, files: osFiles{}, path: "outside/report.json", root: root, sources: sourceFiles}
		if _, err := d.check(); err == nil || !strings.Contains(err.Error(), "project directory") {
			t.Errorf("root %q: got %v", root, err)
		}
	}
}

// brokenFiles fails for the paths that contain the text.
type brokenFiles struct {
	osFiles
	text    string
	unknown bool // a file without identity instead of an error
}

var errNoAccess = errors.New("no access")

// unknownInfo cannot be compared with other files.
type unknownInfo struct{ fs.FileInfo }

func (b brokenFiles) change(path string, info fs.FileInfo, err error) (fs.FileInfo, error) {
	switch {
	case !strings.Contains(filepath.ToSlash(path), b.text):
		return info, err
	case b.unknown && err == nil:
		return unknownInfo{info}, nil
	}
	return nil, errNoAccess
}

func (b brokenFiles) Stat(path string) (fs.FileInfo, error) {
	info, err := b.osFiles.Stat(path)
	return b.change(path, info, err)
}

func (b brokenFiles) Lstat(path string) (fs.FileInfo, error) {
	info, err := b.osFiles.Lstat(path)
	return b.change(path, info, err)
}

// If a file cannot be identified, it is not known whether it is a source.
func TestUnknownFilesAreNotAccepted(t *testing.T) {
	newProject(t)
	for _, tt := range []struct{ broken, output string }{
		{"project/", "outside/report.json"},                // the project
		{"outside", "outside/report.json"},                 // the directory
		{"analysis.json", "project/reports/analysis.json"}, // the old report
		{"old.cbl", "project/reports/analysis.json"},       // a source
		{"/legacy/", "outside/old.cbl"},                    // the directory of a source
	} {
		for _, unknown := range []bool{false, true} {
			if unknown && tt.broken == "project/" {
				continue // it is not compared with anything
			}
			d := destination{mode: Overwrite, files: brokenFiles{text: tt.broken, unknown: unknown}, path: tt.output, root: "project/", sources: sourceFiles}
			if _, err := d.check(); err == nil || !unknown && !errors.Is(err, errNoAccess) {
				t.Errorf("%+v, unknown %t: got %v", tt, unknown, err)
			}
		}
	}
	d := destination{mode: Overwrite, files: osFiles{}, path: "project/reports/analysis.json", root: "project", sources: sourceFiles}
	if _, err := d.check(); err != nil {
		t.Errorf("without a problem: %v", err)
	}
}
