package report

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/scanner"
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
		if err := WriteFile("file", "project", result, standard); !errors.Is(err, fs.ErrExist) {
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
	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), `cannot write the report to "missing/report.json": `) {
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
	open      int
	calls     []string
}

func (f *faultyFiles) call(operation string) error {
	f.calls = append(f.calls, operation)
	if operation == f.operation || f.operation == "Rename and Remove" && (operation == "Rename" || operation == "Remove") {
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
	return f.osFiles.Rename(from, to)
}

func (f *faultyFiles) Remove(path string) error {
	if err := f.call("Remove"); err != nil {
		return err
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
	for _, operation := range []string{"CreateTemp", "Write", "Stat", "Chmod", "Sync", "Close", "Rename"} {
		for _, output := range []string{"project/reports/analysis.json", "project/new.json"} {
			if (operation == "Stat" || operation == "Chmod") && output == "project/new.json" {
				continue // the permissions of a new file are not compared
			}
			newProject(t)
			want := tree(t)
			files := &faultyFiles{operation: operation}
			err := writeFile(files, output, "project", projectResult("demo"), Overwrite)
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
		newProject(t)
		var want map[string]string
		files := &faultyFiles{onClose: func() { tt.change(t); want = tree(t) }}
		err := writeFile(files, "report.json", "project", projectResult("demo"), Overwrite)
		checkReason(t, err, tt.want)
		if err == nil {
			want["report.json"] = referenceReport(*projectResult("demo"))
		}
		for path := range want {
			if strings.HasPrefix(path, ".legacyscope-report-") {
				delete(want, path)
			}
		}
		checkTree(t, want)
		if t.Failed() {
			t.Fatal(name)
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
	t.Chdir(tempDir(t))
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
