package scanner

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"legacyscope/internal/model"
)

const (
	samplesDir  = "../../../samples/rpgle"
	expectedDir = "../../tests/fixtures/expected"
)

// writeFiles creates files below root. The keys are paths with "/".
func writeFiles(t testing.TB, root string, files map[string]string) {
	t.Helper()
	for path, content := range files {
		name := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(name), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

func open(t testing.TB, root string) *Scanner {
	t.Helper()
	s, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func discoverPaths(t testing.TB, s *Scanner) []string {
	t.Helper()
	paths, err := s.Discover()
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// linkDir makes link point to the directory target, which can be relative to
// the directory of the link. Windows needs special rights for symbolic links,
// but not for junctions, which are always absolute.
func linkDir(t *testing.T, target, link string) {
	t.Helper()
	err := os.Symlink(target, link)
	if err != nil && runtime.GOOS == "windows" {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(link), target)
		}
		err = exec.Command("cmd", "/c", "mklink", "/J", link, target).Run()
	}
	if err != nil {
		t.Skipf("cannot create a link: %v", err)
	}
}

func TestDiscover(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  []string
	}{
		{"empty directory", nil, nil},
		{"single file", []string{"ORDER.rpgle"}, []string{"ORDER.rpgle"}},
		{
			"files of any type in nested directories",
			[]string{"src/ORDER.rpgle", "README.md", "copybooks/CUSTOMER.rpgleinc", "a/b/c/d/NOEXTENSION", "src/PAYMENT.sqlrpgle"},
			[]string{"README.md", "a/b/c/d/NOEXTENSION", "copybooks/CUSTOMER.rpgleinc", "src/ORDER.rpgle", "src/PAYMENT.sqlrpgle"},
		},
		{
			"names that start with a dot",
			[]string{
				".rpgle", ".sqlrpgle", ".hidden.rpgle", ".config/ORDER.rpgle", "src/.backup/ORDER.rpgle", "src/.backup/deep/ORDER.rpgle",
				"src/.ORDER.rpgle", "src/ORDER.rpgle", "src/ORDER.pgm.rpgle", "src.v2/ORDER.rpgle", "src/..ORDER.rpgle",
			},
			[]string{"src.v2/ORDER.rpgle", "src/ORDER.pgm.rpgle", "src/ORDER.rpgle"},
		},
		{
			"case and spaces are kept",
			[]string{"My Sources/Order Entry.rpgle", "UPPER.RPGLE", "lower.rpgle", "Mixed.RpgLe"},
			[]string{"Mixed.RpgLe", "My Sources/Order Entry.rpgle", "UPPER.RPGLE", "lower.rpgle"},
		},
		{
			// Neither the order of a directory walk (a before a.b) nor that of a locale.
			"sorted by code point of the whole path",
			[]string{"a/x", "a.b", "a-b", "B", "c", "Z/x", "_", "a0"},
			[]string{"B", "Z/x", "_", "a-b", "a.b", "a/x", "a0", "c"},
		},
		{
			// U+FF21 sorts before U+1F600, but after it in UTF-16.
			"Unicode",
			[]string{"😀.rpgle", "Ａ.rpgle", "заказ/накладная.rpgle", "注文.rpgle", "Größe.rpgle", "z.rpgle"},
			[]string{"Größe.rpgle", "z.rpgle", "заказ/накладная.rpgle", "注文.rpgle", "Ａ.rpgle", "😀.rpgle"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{}
			for _, path := range tt.files {
				files[path] = "x"
			}
			writeFiles(t, root, files)
			s := open(t, root)
			for range 2 {
				if got := discoverPaths(t, s); !slices.Equal(got, tt.want) {
					t.Errorf("got  %q\nwant %q", got, tt.want)
				}
			}
		})
	}
}

func TestDiscoverSkipsEmptyDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "ORDER.rpgle"), 0o777); err != nil {
		t.Fatal(err)
	}
	if got := discoverPaths(t, open(t, root)); len(got) != 0 {
		t.Errorf("got %q, want nothing", got)
	}
}

// Only names below the root matter, not the root itself or its parents.
func TestDiscoverInHiddenRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".work", ".project")
	writeFiles(t, root, map[string]string{"ORDER.rpgle": "x", ".git/config": "x"})
	want := []string{"ORDER.rpgle"}
	if got := discoverPaths(t, open(t, root)); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	t.Chdir(root)
	if got := discoverPaths(t, open(t, ".")); !slices.Equal(got, want) {
		t.Errorf("relative root: got %q, want %q", got, want)
	}
}

func TestLinksAreNotFollowed(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeFiles(t, root, map[string]string{"src/ORDER.rpgle": "x"})
	writeFiles(t, outside, map[string]string{"SECRET.rpgle": "secret"})
	linkDir(t, outside, filepath.Join(root, "outside"))
	// os.Root itself refuses absolute links, but it follows relative ones.
	linkDir(t, "src", filepath.Join(root, "inside"))
	linkDir(t, "..", filepath.Join(root, "src", "loop"))

	s := open(t, root)
	if got, want := discoverPaths(t, s), []string{"src/ORDER.rpgle"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, path := range []string{"outside/SECRET.rpgle", "inside/ORDER.rpgle", "src/loop/src/ORDER.rpgle", "outside", "inside"} {
		checkUnreadable(t, s, path)
	}
}

func TestFileLinksAreNotFollowed(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeFiles(t, root, map[string]string{"ORDER.rpgle": "x"})
	writeFiles(t, outside, map[string]string{"SECRET.rpgle": "secret"})
	for link, target := range map[string]string{
		"INSIDE.rpgle":  "ORDER.rpgle",
		"OUTSIDE.rpgle": filepath.Join(outside, "SECRET.rpgle"),
		"BROKEN.rpgle":  "MISSING.rpgle",
	} {
		if err := os.Symlink(target, filepath.Join(root, link)); err != nil {
			t.Skipf("cannot create a symbolic link: %v", err)
		}
	}
	s := open(t, root)
	if got, want := discoverPaths(t, s), []string{"ORDER.rpgle"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, path := range []string{"INSIDE.rpgle", "OUTSIDE.rpgle", "BROKEN.rpgle"} {
		checkUnreadable(t, s, path)
	}
}

// Runs everywhere, unlike the tests that need rights to create links.
func TestDiscoverTakesOnlyRegularFiles(t *testing.T) {
	got, err := discover(fstest.MapFS{
		"FILE.rpgle":      {},
		"LINK.rpgle":      {Mode: fs.ModeSymlink, Data: []byte("FILE.rpgle")},
		"PIPE.rpgle":      {Mode: fs.ModeNamedPipe},
		"SOCKET.rpgle":    {Mode: fs.ModeSocket},
		"DEVICE.rpgle":    {Mode: fs.ModeDevice},
		"IRREGULAR.rpgle": {Mode: fs.ModeIrregular},
	})
	if want := []string{"FILE.rpgle"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
}

func TestNewErrors(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"ORDER.rpgle": "x"})
	for name, path := range map[string]string{
		"missing root":   filepath.Join(root, "missing"),
		"root is a file": filepath.Join(root, "ORDER.rpgle"),
		"empty path":     "",
	} {
		t.Run(name, func(t *testing.T) {
			s, err := New(path)
			if err == nil {
				s.Close()
				t.Fatal("got no error")
			}
			if s != nil {
				t.Error("got a scanner together with an error")
			}
			if !strings.Contains(err.Error(), "project directory") {
				t.Errorf("unclear message: %v", err)
			}
		})
	}
}

// brokenDirFS fails to list one directory after returning some of its entries.
type brokenDirFS struct {
	fstest.MapFS
	dir string
}

func (f brokenDirFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := f.MapFS.ReadDir(name)
	if name == f.dir {
		return entries[:1], fs.ErrPermission
	}
	return entries, err
}

// An incomplete list must never look like a complete one.
func TestDiscoverFailsIfADirectoryCannotBeListed(t *testing.T) {
	files := fstest.MapFS{"a/A.rpgle": {}, "a/B.rpgle": {}, "b/C.rpgle": {}, ".git/config": {}}
	for _, dir := range []string{".", "a"} {
		got, err := discover(brokenDirFS{files, dir})
		if !errors.Is(err, fs.ErrPermission) || got != nil {
			t.Errorf("%s: got %q, %v, want only an error", dir, got, err)
		}
	}
	// A skipped directory is not even opened.
	if got, err := discover(brokenDirFS{files, ".git"}); err != nil || len(got) != 3 {
		t.Errorf("got %q, %v, want 3 files", got, err)
	}
}

func TestDiscoverFailsWithoutPermission(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"ORDER.rpgle": "x", "closed/PAYMENT.rpgle": "x"})
	closed := filepath.Join(root, "closed")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(closed, 0o777) })
	if _, err := os.ReadDir(closed); err == nil {
		t.Skip("permissions do not apply to this user or platform")
	}
	if got, err := open(t, root).Discover(); err == nil || got != nil {
		t.Errorf("got %q, %v, want only an error", got, err)
	}
}

// Such names cannot be written to the report: different names would become equal.
func TestDiscoverFailsOnNamesThatAreNotUTF8(t *testing.T) {
	for _, path := range []string{"src/GR\xd6SSE.rpgle", "GR\xd6SSE/ORDER.rpgle"} {
		if got, err := discover(fstest.MapFS{path: {}}); err == nil || got != nil {
			t.Errorf("%q: got %q, %v, want only an error", path, got, err)
		}
	}
	if got, err := discover(fstest.MapFS{".GR\xd6SSE": {}, "A.rpgle": {}}); err != nil || len(got) != 1 {
		t.Errorf("hidden file: got %q, %v, want it to be skipped", got, err)
	}
}

func TestSamples(t *testing.T) {
	entries, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	samples := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		samples++
		t.Run(entry.Name(), func(t *testing.T) {
			root := filepath.Join(samplesDir, entry.Name())
			before := snapshot(t, root)
			want, hashes := expectedFiles(t, entry.Name())

			s := open(t, root)
			got := discoverPaths(t, s)
			if !slices.Equal(got, want) {
				t.Errorf("got  %q\nwant %q", got, want)
			}
			for _, path := range got {
				data, err := s.Read(path)
				if path == "BADCHARS.rpgle" {
					checkReadError(t, err, model.DiagnosticInvalidEncoding)
					continue
				}
				if err != nil {
					t.Errorf("%s: %v", path, err)
				}
				if hash, ok := hashes[path]; ok && data.SHA256 != hash {
					t.Errorf("%s: got hash %s, want %s", path, data.SHA256, hash)
				}
			}
			if after := snapshot(t, root); !reflect.DeepEqual(after, before) {
				t.Errorf("the project was changed\nbefore %v\nafter  %v", before, after)
			}
		})
	}
	if samples != 11 {
		t.Errorf("found %d samples, want 11", samples)
	}
}

// expectedFiles returns the files of a sample according to its expected
// results, and their hashes if the results contain them.
func expectedFiles(t *testing.T, sample string) (paths []string, hashes map[string]string) {
	t.Helper()
	if sample == "11-order-demo" {
		var report model.AnalysisResult
		readJSON(t, filepath.Join(expectedDir, sample, "analyze.json"), &report)
		hashes = map[string]string{}
		for _, file := range report.Files {
			paths = append(paths, file.Path)
			hashes[file.Path] = *file.SHA256
		}
		return paths, hashes
	}
	var expectations struct {
		Expected struct {
			Files      int
			FileStates []struct{ Path string }
		}
	}
	readJSON(t, filepath.Join(expectedDir, sample, "expectations.json"), &expectations)
	for _, state := range expectations.Expected.FileStates {
		paths = append(paths, state.Path)
	}
	if len(paths) != expectations.Expected.Files {
		t.Fatalf("the expectations list %d of %d files", len(paths), expectations.Expected.Files)
	}
	if sample == "09-unsupported-syntax" {
		paths = append(paths, "NOTES.txt") // not a source file, so it is not in the report
	}
	slices.Sort(paths)
	return paths, nil
}

func readJSON(t *testing.T, name string, target any) {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(content, target); err != nil {
		t.Fatal(err)
	}
}

// snapshot describes everything below root, including modification times.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		var content []byte
		if !entry.IsDir() {
			if content, err = os.ReadFile(name); err != nil {
				return err
			}
		}
		result[name] = fmt.Sprintf("%v %v %x", info.Mode(), info.ModTime().UnixNano(), content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func BenchmarkDiscover(b *testing.B) {
	root := b.TempDir()
	files := map[string]string{}
	for i := range 1000 {
		files[fmt.Sprintf("lib%02d/src%d/PGM%04d.rpgle", i%20, i%3, i)] = "**FREE\n"
	}
	writeFiles(b, root, files)
	s := open(b, root)
	for b.Loop() {
		if got := discoverPaths(b, s); len(got) != len(files) {
			b.Fatalf("got %d files, want %d", len(got), len(files))
		}
	}
}
