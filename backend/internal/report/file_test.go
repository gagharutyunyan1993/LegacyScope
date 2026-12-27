package report

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/scanner"
	"legacyscope/internal/tempdir"
)

// tree returns the content of all files below the current directory.
func tree(t testing.TB) map[string]string {
	t.Helper()
	files := map[string]string{}
	noError(t, filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if !entry.Type().IsRegular() {
			files[path] = entry.Type().String()
			return nil
		}
		content, err := os.ReadFile(path)
		files[path] = string(content)
		return err
	}))
	return files
}

func checkTree(t testing.TB, want map[string]string) {
	t.Helper()
	if got := tree(t); !maps.Equal(got, want) {
		for path := range got {
			if got[path] != want[path] {
				t.Errorf("unexpected content of %s: %.100q", path, got[path])
			}
		}
		for path := range want {
			if _, ok := got[path]; !ok {
				t.Errorf("%s is missing", path)
			}
		}
	}
}

// projectResult is the report of the test project.
func projectResult(name string) *model.AnalysisResult {
	result := nameOf(name)
	result.Files = sourceFiles
	return &result
}

// invalidAtEnd is valid until the last text. The beginning is larger than the
// buffer.
func invalidAtEnd() *model.AnalysisResult {
	result := projectResult(strings.Repeat("a", 300_000))
	result.Impact = &model.ImpactResult{Items: []model.ImpactItem{{Path: []string{"\xff"}}}}
	return result
}

func TestWriteFile(t *testing.T) {
	t.Run("create only", func(t *testing.T) { testWriteFile(t, CreateOnly) })
	t.Run("overwrite", func(t *testing.T) { testWriteFile(t, Overwrite) })
}

func testWriteFile(t *testing.T, mode WriteMode) {
	result := projectResult("demo")
	for i, tt := range destinationTests(newProject(t)) {
		t.Run(tt.name, func(t *testing.T) {
			tt := destinationTests(newProject(t))[i]
			if tt.prepare != nil {
				tt.prepare(t)
			}
			if _, err := os.Lstat(tt.output); err == nil && tt.want == accepted && mode == CreateOnly {
				tt.want = exists
			}
			want := tree(t)
			err := WriteFile(tt.output, "project", result, mode)
			if tt.want == anyReason && err != nil {
				checkTree(t, want)
				return
			}
			checkReason(t, err, tt.want)
			if err == nil {
				written, err := os.Stat(tt.output)
				noError(t, err)
				for path := range tree(t) {
					if info, err := os.Stat(path); err == nil && os.SameFile(info, written) {
						want[path] = referenceReport(*result)
					}
				}
			}
			checkTree(t, want)
		})
	}
}

// invalidTexts are not valid UTF-8. Windows would use another file name, with
// U+FFFD in place of the bytes.
func invalidTexts() []string {
	texts := []string{"\xc3", "\xe2\x82", "\xed\xa0\x80", "\xc0\xaf", "\xf4\x90\x80\x80"}
	for b := 0x80; b <= 0xff; b++ {
		texts = append(texts, string([]byte{byte(b)}))
	}
	return texts
}

// ISSUE-053: an invalid path must not lead to another file.
func TestInvalidPaths(t *testing.T) {
	const invalid = "is not valid UTF-8"
	newProject(t)
	for _, path := range []string{"\uFFFD", "\uFFFD\uFFFD", "\uFFFD\uFFFD\uFFFD", "\uFFFD\uFFFD\uFFFD\uFFFD"} {
		noError(t, os.WriteFile("outside/out-"+path+".json", []byte("no report"), 0o666))
		noError(t, os.Mkdir("dir-"+path, 0o777))
	}
	want := tree(t)
	check := func(output, root string, result *model.AnalysisResult) {
		t.Helper()
		err := WriteFile(output, root, result, Overwrite)
		checkReason(t, err, invalid)
		if err == nil {
			checkTree(t, want)
			t.Fatalf("output %q, project %q", output, root)
		}
	}
	for _, text := range invalidTexts() {
		check("outside/out-"+text+".json", "project", projectResult("demo"))
		check("dir-"+text+"/report.json", "project", projectResult("demo"))
		check("report.json", "dir-"+text, projectResult("demo"))
		result := projectResult("demo")
		result.Files = append([]model.SourceFile{{Path: "src/" + text + ".rpgle"}}, result.Files...)
		check("report.json", "project", result)
	}
	checkTree(t, want)
	// The paths are checked before anything is done with them: there is no
	// file system.
	result := projectResult("demo")
	result.Files = []model.SourceFile{{Path: "\xff"}}
	checkReason(t, writeFile(nil, "\xff", "project", projectResult("demo"), Overwrite), invalid)
	checkReason(t, writeFile(nil, "report.json", "\xff", projectResult("demo"), Overwrite), invalid)
	checkReason(t, writeFile(nil, "report.json", "project", result, Overwrite), invalid)
}

// U+FFFD itself is a character like any other.
func TestReplacementCharacterInPaths(t *testing.T) {
	newProject(t)
	noError(t, os.Rename("project", "project-\uFFFD"))
	result := projectResult("demo")
	result.Files = append([]model.SourceFile{{Path: "src/\uFFFD.rpgle"}}, result.Files...)
	noError(t, os.WriteFile("project-\uFFFD/src/\uFFFD.rpgle", []byte("source"), 0o666))
	want := tree(t)
	checkReason(t, WriteFile("project-\uFFFD/src/\uFFFD.rpgle", "project-\uFFFD", result, Overwrite), isSource)
	checkTree(t, want)
	noError(t, WriteFile("outside/out-\uFFFD.json", "project-\uFFFD", result, Overwrite))
	want[filepath.Join("outside", "out-\uFFFD.json")] = referenceReport(*result)
	checkTree(t, want)
}

// The default never replaces a file, whatever it contains.
func TestModes(t *testing.T) {
	result := projectResult("demo")
	for _, content := range []string{previous, referenceReport(*result), "{", "", "# README"} {
		newProject(t)
		noError(t, os.WriteFile("file", []byte(content), 0o666))
		want := tree(t)
		var standard WriteMode
		if err := WriteFile("file", "project", result, standard); !errors.Is(err, fs.ErrExist) || !errors.Is(err, ErrWouldOverwrite) {
			t.Errorf("got %v", err)
		}
		checkTree(t, want)
		noError(t, WriteFile("file", "project", result, Overwrite))
		want["file"] = referenceReport(*result)
		checkTree(t, want)
	}
	for _, mode := range []WriteMode{Overwrite + 1, 255} {
		for _, output := range []string{"file", "new"} {
			want := tree(t)
			checkReason(t, WriteFile(output, "project", result, mode), "unknown write mode")
			checkTree(t, want)
		}
	}
}

func TestReasonOfWriteFile(t *testing.T) {
	newProject(t)
	err := WriteFile("missing/report.json", "project", projectResult("demo"), Overwrite)
	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), `report file "missing/report.json": `) {
		t.Errorf("got %v", err)
	}
}

func TestWriteFileKeepsOldReport(t *testing.T) {
	invalidAtStart := projectResult("demo")
	invalidAtStart.SchemaVersion = "\xff"
	for name, result := range map[string]*model.AnalysisResult{"no result": nil, "invalid text at the start": invalidAtStart, "invalid text at the end": invalidAtEnd()} {
		for _, output := range []string{"project/reports/analysis.json", "project/new.json"} {
			newProject(t)
			want := tree(t)
			if err := WriteFile(output, "project", result, Overwrite); err == nil {
				t.Errorf("%s: no error", name)
			}
			checkTree(t, want)
		}
	}
}

// faultyFiles fails in one operation and counts what is left open.
type faultyFiles struct {
	osFiles
	operation string // that fails
	onClose   func() // runs before the temporary file is closed
	onPublish func() // runs directly before the report gets its name
	onRemove  func() // runs before the temporary file is removed
	open      int
	calls     []string
}

func (f *faultyFiles) call(operation string) error {
	f.calls = append(f.calls, operation)
	if slices.Contains(strings.Split(f.operation, " and "), operation) {
		return &fs.PathError{Op: operation, Path: "x", Err: errDiskFull}
	}
	return nil
}

func (f *faultyFiles) CreateTemp(dir, pattern string) (tempFile, error) {
	if err := f.call("CreateTemp"); err != nil {
		return nil, err
	}
	file, err := f.osFiles.CreateTemp(dir, pattern)
	if err != nil {
		return nil, err
	}
	f.open++
	return &faultyTemp{file, f}, nil
}

func (f *faultyFiles) Rename(from, to string) error {
	if err := f.call("Rename"); err != nil {
		return err
	}
	if f.onPublish != nil {
		f.onPublish()
	}
	return f.osFiles.Rename(from, to)
}

func (f *faultyFiles) Link(from, to string) error {
	if err := f.call("Link"); err != nil {
		return err
	}
	if f.onPublish != nil {
		f.onPublish()
	}
	return f.osFiles.Link(from, to)
}

func (f *faultyFiles) Remove(path string) error {
	if err := f.call("Remove"); err != nil {
		return err
	}
	if f.onRemove != nil {
		f.onRemove()
	}
	return f.osFiles.Remove(path)
}

type faultyTemp struct {
	tempFile
	files *faultyFiles
}

func (f *faultyTemp) Write(p []byte) (int, error) {
	if err := f.files.call("Write"); err != nil {
		n, _ := f.tempFile.Write(p[:len(p)/2])
		return n, err
	}
	return f.tempFile.Write(p)
}

func (f *faultyTemp) Stat() (fs.FileInfo, error) {
	if err := f.files.call("Stat"); err != nil {
		return nil, err
	}
	info, err := f.tempFile.Stat()
	return privateInfo{info}, err
}

func (f *faultyTemp) Chmod(mode fs.FileMode) error {
	if err := f.files.call("Chmod"); err != nil {
		return err
	}
	return f.tempFile.Chmod(mode)
}

// privateInfo has the permissions that a temporary file has on Unix, also on
// Windows.
type privateInfo struct{ fs.FileInfo }

func (privateInfo) Mode() fs.FileMode { return 0o600 }

func (f *faultyTemp) Sync() error {
	if err := f.files.call("Sync"); err != nil {
		return err
	}
	return f.tempFile.Sync()
}

func (f *faultyTemp) Close() error {
	f.files.open--
	if f.files.onClose != nil {
		f.files.onClose()
	}
	return errors.Join(f.tempFile.Close(), f.files.call("Close"))
}

func TestFailuresOfFiles(t *testing.T) {
	const oldReport, newReport = "project/reports/analysis.json", "project/new.json"
	for _, tt := range []struct {
		output     string
		mode       WriteMode
		operations []string
	}{
		{oldReport, Overwrite, []string{"CreateTemp", "Write", "Stat", "Chmod", "Sync", "Close", "Rename"}},
		{newReport, Overwrite, []string{"CreateTemp", "Write", "Sync", "Close", "Rename"}},
		{newReport, CreateOnly, []string{"CreateTemp", "Write", "Sync", "Close", "Link"}},
	} {
		for _, operation := range tt.operations {
			newProject(t)
			want := tree(t)
			files := &faultyFiles{operation: operation}
			err := writeFile(files, tt.output, "project", projectResult("demo"), tt.mode)
			var cause *fs.PathError
			if !errors.Is(err, errDiskFull) || !errors.As(err, &cause) || cause.Op != operation {
				t.Errorf("%s: got %v", operation, err)
			}
			if files.open != 0 {
				t.Errorf("%s: %d files are still open", operation, files.open)
			}
			checkTree(t, want)
		}
	}
}

func TestOrderOfOperations(t *testing.T) {
	newProject(t)
	files := &faultyFiles{}
	noError(t, writeFile(files, "report.json", "project", projectResult("demo"), Overwrite))
	noError(t, os.Chmod("report.json", 0o644))
	noError(t, writeFile(files, "report.json", "project", projectResult("demo"), Overwrite))
	if got := strings.Join(files.calls, " "); got != "CreateTemp Write Sync Close Rename CreateTemp Write Stat Chmod Sync Close Rename" || files.open != 0 {
		t.Errorf("got %s, %d open files", got, files.open)
	}
	files = &faultyFiles{}
	noError(t, writeFile(files, "new.json", "project", projectResult("demo"), CreateOnly))
	if got := strings.Join(files.calls, " "); got != "CreateTemp Write Sync Close Link Remove" || files.open != 0 {
		t.Errorf("got %s, %d open files", got, files.open)
	}
}

// A file system without hard links is an error. Rename could replace a file.
func TestFailureOfLink(t *testing.T) {
	newProject(t)
	want := tree(t)
	files := &faultyFiles{operation: "Link"}
	err := writeFile(files, "report.json", "project", projectResult("demo"), CreateOnly)
	checkReason(t, err, "hard link")
	if !errors.Is(err, errDiskFull) || errors.Is(err, fs.ErrExist) || errors.Is(err, ErrTemporaryFileLeft) || slices.Contains(files.calls, "Rename") {
		t.Errorf("got %v after %q", err, files.calls)
	}
	checkTree(t, want)
}

// The report has its name, so it must stay, and the caller must know that it
// is complete.
func TestFailureOfCleanupAfterCreation(t *testing.T) {
	newProject(t)
	want := tree(t)
	files := &faultyFiles{operation: "Remove"}
	err := writeFile(files, "outside/report.json", "project", projectResult("demo"), CreateOnly)
	if !errors.Is(err, ErrTemporaryFileLeft) || !errors.Is(err, errDiskFull) || !strings.Contains(err.Error(), "report is complete") {
		t.Errorf("got %v", err)
	}
	left, _ := filepath.Glob("outside/.legacyscope-report-*.tmp")
	if len(left) != 1 {
		t.Fatalf("got the temporary files %q, want one", left)
	}
	report := referenceReport(*projectResult("demo"))
	want[left[0]], want[filepath.Join("outside", "report.json")] = report, report
	checkTree(t, want)
	// Both names belong to the same file until one of them is replaced.
	noError(t, WriteFile("outside/report.json", "project", projectResult("other"), Overwrite))
	want[filepath.Join("outside", "report.json")] = referenceReport(*projectResult("other"))
	checkTree(t, want)
}

// A program can open the report as soon as it has its name. If Windows then
// refuses to remove the temporary name, the caller learns about it.
func TestReportIsOpenDuringCleanup(t *testing.T) {
	newProject(t)
	var reader *os.File
	files := &faultyFiles{onRemove: func() {
		var err error
		reader, err = os.Open("report.json")
		noError(t, err)
	}}
	err := writeFile(files, "report.json", "project", projectResult("demo"), CreateOnly)
	if err != nil && (!onWindows || !errors.Is(err, ErrTemporaryFileLeft)) {
		t.Errorf("got %v", err)
	}
	content, readErr := io.ReadAll(reader)
	noError(t, errors.Join(readErr, reader.Close()))
	if string(content) != referenceReport(*projectResult("demo")) {
		t.Errorf("the reader got %.100q", content)
	}
	if left, _ := filepath.Glob(".legacyscope-report-*.tmp"); (len(left) == 0) != (err == nil) {
		t.Errorf("got error %v and the temporary files %q", err, left)
	}
}

// Nothing that appears after the last check is replaced in the mode CreateOnly.
// Nobody knows whether it could be, so the error is not ErrWouldOverwrite.
func TestFileAppearsBeforePublication(t *testing.T) {
	for name, appear := range map[string]func(t testing.TB){
		"report":     func(t testing.TB) { noError(t, os.WriteFile("report.json", []byte(previous), 0o666)) },
		"empty file": func(t testing.TB) { noError(t, os.WriteFile("report.json", nil, 0o666)) },
		"directory":  func(t testing.TB) { noError(t, os.Mkdir("report.json", 0o777)) },
		"read-only file": func(t testing.TB) {
			noError(t, os.WriteFile("report.json", []byte(previous), 0o444))
			t.Cleanup(func() { os.Chmod("report.json", 0o666) }) // Windows cannot remove it otherwise
		},
		"linked directory":  func(t testing.TB) { linkDirectory(t, "outside", "report.json") },
		"hard link":         func(t testing.TB) { noError(t, os.Link("project/src/ORDER.sqlrpgle", "report.json")) },
		"link to a report":  func(t testing.TB) { linkFile(t, "project/reports/analysis.json", "report.json") },
		"link to a new one": func(t testing.TB) { linkFile(t, "outside/new.json", "report.json") },
	} {
		t.Run(name, func(t *testing.T) {
			newProject(t)
			var want map[string]string
			files := &faultyFiles{onPublish: func() {
				appear(t)
				want = withoutTemporary(tree(t))
			}}
			err := writeFile(files, "report.json", "project", projectResult("demo"), CreateOnly)
			if err != fs.ErrExist { // without the names of the temporary file
				t.Errorf("got %v", err)
			}
			checkTree(t, want)
		})
	}
	t.Run("overwrite", func(t *testing.T) {
		newProject(t)
		want := tree(t)
		files := &faultyFiles{onPublish: func() { noError(t, os.WriteFile("report.json", []byte(previous), 0o666)) }}
		noError(t, writeFile(files, "report.json", "project", projectResult("demo"), Overwrite))
		want["report.json"] = referenceReport(*projectResult("demo"))
		checkTree(t, want)
	})
}

// withoutTemporary removes the temporary reports from the files of a tree.
func withoutTemporary(files map[string]string) map[string]string {
	maps.DeleteFunc(files, func(path, _ string) bool { return strings.HasPrefix(filepath.Base(path), ".legacyscope-report-") })
	return files
}

// A conflict and a failed cleanup are both reported.
func TestConflictAndFailureOfCleanup(t *testing.T) {
	appear := func() { noError(t, os.WriteFile("report.json", []byte(previous), 0o666)) }
	for _, tt := range []struct {
		files *faultyFiles
		seen  bool // by the check
	}{
		{&faultyFiles{operation: "Remove", onClose: appear}, true},
		{&faultyFiles{operation: "Remove", onPublish: appear}, false},
	} {
		newProject(t)
		err := writeFile(tt.files, "report.json", "project", projectResult("demo"), CreateOnly)
		if !errors.Is(err, fs.ErrExist) || errors.Is(err, ErrWouldOverwrite) != tt.seen || !errors.Is(err, errDiskFull) || errors.Is(err, ErrTemporaryFileLeft) {
			t.Errorf("got %v", err)
		}
		if got := tree(t)["report.json"]; got != previous {
			t.Errorf("got %q", got)
		}
	}
}

func TestFailureOfCleanup(t *testing.T) {
	newProject(t)
	files := &faultyFiles{operation: "Rename and Remove"}
	err := writeFile(files, "project/reports/analysis.json", "project", projectResult("demo"), Overwrite)
	if err == nil || !strings.Contains(err.Error(), "Rename x") || !strings.Contains(err.Error(), "Remove x") {
		t.Errorf("got %v", err)
	}
	if got := tree(t)[filepath.Join("project", "reports", "analysis.json")]; got != previous {
		t.Errorf("got %q", got)
	}
	left, _ := filepath.Glob("project/reports/.legacyscope-report-*.tmp")
	if len(left) != 1 {
		t.Fatalf("got the temporary files %q, want one", left)
	}
	// The scanner does not take it for a part of the project, and the next
	// report does not remove it, because it may belong to another process.
	noError(t, WriteFile("project/reports/analysis.json", "project", projectResult("demo"), Overwrite))
	project, err := scanner.New("project")
	noError(t, err)
	defer project.Close()
	paths, err := project.Discover()
	noError(t, err)
	if len(paths) != len(sourceFiles)+1 {
		t.Errorf("the scanner finds %q", paths)
	}
	if _, err := os.Stat(left[0]); err != nil {
		t.Error("the file of the other report was removed")
	}
}

// The destination can change while the report is written.
func TestDestinationIsCheckedAgain(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(t testing.TB)
		want   string
	}{
		"directory":           {func(t testing.TB) { noError(t, os.Mkdir("report.json", 0o777)) }, isDir},
		"link":                {func(t testing.TB) { linkDirectory(t, "outside", "report.json") }, isLink},
		"source":              {func(t testing.TB) { noError(t, os.Link("project/src/ORDER.sqlrpgle", "report.json")) }, isSource},
		"project disappeared": {func(t testing.TB) { noError(t, os.Rename("project", "moved")) }, "project directory"},
		"other report":        {func(t testing.TB) { noError(t, os.WriteFile("report.json", []byte("x"), 0o666)) }, accepted},
	} {
		for _, mode := range []WriteMode{CreateOnly, Overwrite} {
			newProject(t)
			var want map[string]string
			files := &faultyFiles{onClose: func() { tt.change(t); want = withoutTemporary(tree(t)) }}
			err := writeFile(files, "report.json", "project", projectResult("demo"), mode)
			if tt.want == accepted && mode == CreateOnly {
				checkReason(t, err, exists)
				if err != ErrWouldOverwrite { // the check has seen the file
					t.Errorf("got %v", err)
				}
			} else {
				checkReason(t, err, tt.want)
			}
			if err == nil {
				want["report.json"] = referenceReport(*projectResult("demo"))
			}
			checkTree(t, want)
			if slices.Contains(files.calls, "Link") {
				t.Error("the path was not checked again")
			}
			if t.Failed() {
				t.Fatal(name, mode)
			}
		}
	}
}

func TestPermissions(t *testing.T) {
	if onWindows {
		t.Skip("Windows has no permission bits")
	}
	newProject(t)
	noError(t, WriteFile("new.json", "project", projectResult("demo"), Overwrite))
	want := map[string]fs.FileMode{"new.json": 0o600, "a": 0o600, "b": 0o640, "c": 0o644, "d": 0o666, "e": 0o755}
	for path, mode := range want {
		if path != "new.json" {
			noError(t, os.WriteFile(path, nil, 0o600))
			noError(t, os.Chmod(path, mode))
			noError(t, WriteFile(path, "project", projectResult("demo"), Overwrite))
		}
		info, err := os.Stat(path)
		noError(t, err)
		if info.Mode() != mode {
			t.Errorf("%s: got %v, want %v", path, info.Mode(), mode)
		}
	}
}

func TestFilesOfOrderDemo(t *testing.T) {
	root, err := filepath.Abs(filepath.Join(samplesDir, "11-order-demo"))
	noError(t, err)
	reports := map[string]string{"analyze.json": golden(t, "analyze.json"), "impact.json": golden(t, "impact.json")}
	t.Chdir(tempdir.New(t))
	noError(t, os.Mkdir("other", 0o777))
	want := map[string]string{}
	for name, text := range reports {
		result := read(t, text)
		var b bytes.Buffer
		noError(t, Write(&b, &result))
		if b.String() != text {
			t.Errorf("%s: the writer got something else", name)
		}
		for _, path := range []string{name, filepath.Join("other", "Отчёт "+name)} {
			noError(t, WriteFile(path, root, &result, Overwrite))
			want[path] = text
		}
	}
	checkTree(t, want)
}

func TestManyReplacements(t *testing.T) {
	newProject(t)
	want := tree(t)
	for i := range 100 {
		result := projectResult(strings.Repeat("x", (i*37%100)*1000)) // shorter and longer than the one before
		noError(t, WriteFile("project/reports/analysis.json", "project", result, Overwrite))
		want[filepath.Join("project", "reports", "analysis.json")] = referenceReport(*result)
		if i%10 == 9 {
			checkTree(t, want)
		}
	}
}

// An open report does not change for its reader.
func TestReplacementOfOpenReport(t *testing.T) {
	newProject(t)
	want := tree(t)
	file, err := os.Open("project/reports/analysis.json")
	noError(t, err)
	defer file.Close()
	if err := WriteFile("project/reports/analysis.json", "project", projectResult("demo"), Overwrite); err == nil {
		want[filepath.Join("project", "reports", "analysis.json")] = referenceReport(*projectResult("demo"))
	} else if !onWindows {
		t.Error(err)
	}
	content, err := io.ReadAll(file)
	noError(t, err)
	if string(content) != previous {
		t.Errorf("the reader got %.100q", content)
	}
	checkTree(t, want)
}

func TestConcurrentFiles(t *testing.T) {
	big := func(letter string) *model.AnalysisResult { return projectResult(strings.Repeat(letter, 200_000)) }
	same := big("s")
	tests := map[string]struct {
		output  func(i int) string
		results []*model.AnalysisResult
	}{
		"different files":        {func(i int) string { return "outside/report" + string(rune('a'+i)) }, []*model.AnalysisResult{same}},
		"one file, one result":   {func(int) string { return "report.json" }, []*model.AnalysisResult{same}},
		"one file, many results": {func(int) string { return "report.json" }, []*model.AnalysisResult{big("a"), big("b"), big("c"), projectResult("short")}},
		"valid and invalid":      {func(int) string { return "report.json" }, []*model.AnalysisResult{same, invalidAtEnd()}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			newProject(t)
			want := tree(t)
			valid := map[string]bool{}
			for _, result := range tt.results {
				if result.Impact == nil {
					valid[referenceReport(*result)] = true
				}
			}
			errs := make([]error, 20)
			var group sync.WaitGroup
			for i := range errs {
				group.Go(func() { errs[i] = WriteFile(tt.output(i), "project", tt.results[i%len(tt.results)], Overwrite) })
			}
			group.Wait()
			written := map[string]bool{}
			for i, err := range errs {
				switch {
				case tt.results[i%len(tt.results)].Impact != nil:
					if err == nil {
						t.Error("an invalid result was written")
					}
				case err == nil:
					written[tt.output(i)] = true
				case !onWindows || name == "different files":
					t.Error(err)
				default: // Windows can refuse to replace a file that is just being replaced
					t.Log(err)
				}
			}
			if len(written) == 0 {
				t.Fatal("nothing was written")
			}
			for path := range written {
				content, err := os.ReadFile(path)
				noError(t, err)
				if !valid[string(content)] {
					t.Errorf("%s is no complete report: %d bytes", path, len(content))
				}
				want[filepath.FromSlash(path)] = string(content)
			}
			checkTree(t, want) // no temporary files
		})
	}
}

// Exactly one of many reports gets the name, and none of the others replaces it.
func TestConcurrentCreation(t *testing.T) {
	newProject(t)
	want := tree(t)
	for round := range 5 {
		output := "report" + string(rune('a'+round)) + ".json"
		results := make([]*model.AnalysisResult, 32)
		for i := range results {
			results[i] = projectResult(strings.Repeat(string(rune('A'+i)), 100_000))
		}
		errs := make([]error, len(results))
		start := make(chan struct{})
		var group sync.WaitGroup
		for i := range errs {
			group.Go(func() {
				<-start
				errs[i] = WriteFile(output, "project", results[i], CreateOnly)
			})
		}
		close(start)
		group.Wait()
		created := 0
		for i, err := range errs {
			if err == nil {
				created++
				want[output] = referenceReport(*results[i])
			} else if !errors.Is(err, fs.ErrExist) {
				t.Error(err)
			}
		}
		if created != 1 {
			t.Errorf("%d reports were created, want 1", created)
		}
		checkTree(t, want) // complete, and no temporary files
	}
}
