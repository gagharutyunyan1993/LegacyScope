package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// wantNames are the files of the version 0.1.0, in the order of checksums.txt.
var wantNames = []string{
	"legacyscope_0.1.0_darwin_amd64.tar.gz", "legacyscope_0.1.0_darwin_arm64.tar.gz", "legacyscope_0.1.0_linux_amd64.tar.gz",
	"legacyscope_0.1.0_linux_arm64.tar.gz", "legacyscope_0.1.0_windows_amd64.zip", "legacyscope_0.1.0_windows_arm64.zip",
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o777), os.WriteFile(path, []byte(text), 0o666)); err != nil {
		t.Fatal(err)
	}
}

// newRelease returns a release of a small repository, whose compiler only
// writes the name of the platform.
func newRelease(t *testing.T) (r release, output *bytes.Buffer) {
	root := filepath.Join(tempdir.New(t), "каталог with space")
	write(t, filepath.Join(root, "LICENSE"), "the license\n")
	write(t, filepath.Join(root, "backend/tools/release/archive/README.md"), "# LegacyScope {{version}}\n")
	output = &bytes.Buffer{}
	r = newDefaultRelease(root, "0.1.0", output)
	r.compile = func(_ context.Context, p platform, path string) error {
		return os.WriteFile(path, []byte("program for "+p.os+" "+p.arch), 0o600)
	}
	return r, output
}

// readTree returns the contents of all files below a directory. Directories
// end with a slash.
func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		name, _ := filepath.Rel(dir, path)
		if name = filepath.ToSlash(name); entry.IsDir() {
			tree[name+"/"] = ""
			return nil
		}
		text, err := os.ReadFile(path)
		tree[name] = string(text)
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return tree
}

func equal(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for name, text := range a {
		if other, ok := b[name]; !ok || other != text {
			return false
		}
	}
	return true
}

func names(tree map[string]string) (names []string) {
	for name := range tree {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func TestRelease(t *testing.T) {
	r, output := newRelease(t)
	if err := r.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	dist := readTree(t, filepath.Join(r.root, "dist"))
	if got, want := names(dist), append([]string{"checksums.txt"}, wantNames...); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	var checksums strings.Builder
	for _, name := range wantNames {
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256([]byte(dist[name])), name)

		target := strings.Split(strings.Split(name, ".")[2], "_") // "0_windows_amd64"
		system, architecture := target[1], target[2]
		program := "legacyscope"
		if system == "windows" {
			program += ".exe"
		}
		want := []string{
			program + " -rwxr-xr-x program for " + system + " " + architecture,
			"LICENSE -rw-r--r-- the license\n", "README.md -rw-r--r-- # LegacyScope 0.1.0\n",
		}
		if got := readArchive(t, name, dist[name]); !slices.Equal(got, want) {
			t.Errorf("%s: got %q", name, got)
		}
	}
	if got := dist["checksums.txt"]; got != checksums.String() {
		t.Errorf("got\n%swant\n%s", got, checksums.String())
	}
	if !strings.HasSuffix(output.String(), checksums.String()+"Created "+filepath.Join(r.root, "dist")+"\n") || strings.Contains(output.String(), "warning") {
		t.Errorf("got the output\n%s", output)
	}
	checkNothingLeft(t, r)
}

// checkNothingLeft makes sure that the temporary files are gone.
func checkNothingLeft(t *testing.T, r release) {
	t.Helper()
	if _, err := os.Lstat(filepath.Join(r.root, "build")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("temporary files are left: %q", names(readTree(t, filepath.Join(r.root, "build"))))
	}
}

// readArchive describes the files of an archive in their order, and checks
// everything that must not depend on the computer.
func readArchive(t *testing.T, name, text string) (files []string) {
	t.Helper()
	add := func(name string, mode fs.FileMode, content io.Reader) {
		data, err := io.ReadAll(content)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		files = append(files, fmt.Sprintf("%s %s %s", name, mode, data))
	}
	if strings.HasSuffix(name, ".zip") {
		archive, err := zip.NewReader(strings.NewReader(text), int64(len(text)))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range archive.File {
			if !file.Modified.Equal(wantTime) || file.CreatorVersion>>8 != 3 || file.Method != zip.Deflate || file.Comment != "" {
				t.Errorf("%s: got %+v", name, file.FileHeader)
			}
			content, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			add(file.Name, file.Mode(), content)
			content.Close()
		}
		return files
	}
	compressed, err := gzip.NewReader(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if h := compressed.Header; !h.ModTime.IsZero() || h.Name != "" || h.Comment != "" || h.Extra != nil || h.OS != 255 {
		t.Errorf("%s: got %+v", name, h)
	}
	data, err := io.ReadAll(compressed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, make([]byte, 1024)) {
		t.Errorf("%s: the two empty blocks at the end are missing", name)
	}
	archive := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := archive.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if !h.ModTime.Equal(wantTime) || h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" || h.Typeflag != tar.TypeReg || h.Format != tar.FormatUSTAR || h.PAXRecords != nil {
			t.Errorf("%s: got %+v", name, h)
		}
		add(h.Name, h.FileInfo().Mode(), archive)
	}
	return files
}

var wantTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// The same contents give the same files, wherever and whenever they are built.
func TestSameFiles(t *testing.T) {
	first, _ := newRelease(t)
	second, _ := newRelease(t)
	old := time.Now().Add(-1000 * time.Hour)
	if err := errors.Join(os.Chtimes(filepath.Join(second.root, "LICENSE"), old, old), os.Chmod(filepath.Join(second.root, "LICENSE"), 0o400)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(second.root, "LICENSE"), 0o600) }) // Windows cannot delete it otherwise
	if err := errors.Join(first.run(t.Context()), second.run(t.Context())); err != nil {
		t.Fatal(err)
	}
	if a, b := readTree(t, filepath.Join(first.root, "dist")), readTree(t, filepath.Join(second.root, "dist")); len(a) != 7 || !equal(a, b) {
		t.Errorf("the files are different: %q, %q", names(a), names(b))
	}
}

// brokenFile fails when it is written or closed.
type brokenFile struct {
	io.WriteCloser
	write, close error
}

func (f brokenFile) Write(data []byte) (int, error) {
	if f.write != nil {
		return 0, f.write
	}
	return f.WriteCloser.Write(data)
}

func (f brokenFile) Close() error { return errors.Join(f.WriteCloser.Close(), f.close) }

var errBroken = errors.New("broken")

// After every failure the previous files are complete and unchanged, and no
// temporary file is left.
func TestFailures(t *testing.T) {
	const last = "legacyscope_0.1.0_darwin_arm64.tar.gz"
	breakFile := func(name string, broken brokenFile) func(*release) {
		return func(r *release) {
			create := r.create
			r.create = func(path string) (io.WriteCloser, error) {
				file, err := create(path)
				if filepath.Base(path) == name {
					broken.WriteCloser = file
					return broken, err
				}
				return file, err
			}
		}
	}
	breakCreate := func(name string) func(*release) {
		return func(r *release) {
			create := r.create
			r.create = func(path string) (io.WriteCloser, error) {
				if filepath.Base(path) == name {
					return nil, errBroken
				}
				return create(path)
			}
		}
	}
	remove := func(name string) func(*release) {
		return func(r *release) { os.Remove(filepath.Join(r.root, name)) }
	}
	add := func(name, text string) func(*release) {
		return func(r *release) { write(t, filepath.Join(r.root, name), text) }
	}
	const guide = "backend/tools/release/archive/README.md"
	for name, tt := range map[string]struct {
		change   func(*release)
		want     string // in the error
		compiled int    // platforms that were compiled
	}{
		"compiler": {func(r *release) {
			compile := r.compile
			r.compile = func(ctx context.Context, p platform, path string) error {
				return errors.Join(compile(ctx, p, path), map[bool]error{true: errBroken}[p == platform{"linux", "arm64"}])
			}
		}, "linux/arm64: broken", 4},
		"archive cannot be created":   {breakCreate(last), last + ": broken", 6},
		"zip cannot be written":       {breakFile("legacyscope_0.1.0_windows_amd64.zip", brokenFile{write: errBroken}), "windows_amd64.zip: broken", 1},
		"tar cannot be written":       {breakFile(last, brokenFile{write: errBroken}), last + ": broken", 6},
		"archive cannot be closed":    {breakFile(last, brokenFile{close: errBroken}), last + ": broken", 6},
		"checksums cannot be created": {breakCreate("checksums.txt"), "checksums.txt: broken", 6},
		"checksums cannot be written": {breakFile("checksums.txt", brokenFile{write: errBroken}), "checksums.txt: broken", 6},
		"checksums cannot be closed":  {breakFile("checksums.txt", brokenFile{close: errBroken}), "checksums.txt: broken", 6},
		"no LICENSE":                  {remove("LICENSE"), "LICENSE", 0},
		"empty LICENSE":               {add("LICENSE", " \n"), "LICENSE is empty", 0},
		"no README":                   {remove(guide), "README.md", 0},
		"empty README":                {add(guide, ""), "README.md is empty", 0},
		"README without a version":    {add(guide, "# LegacyScope 0.0.9"), "{{version}}", 0},
		"other file":                  {add("dist/notes.txt", "mine"), `"notes.txt"`, 0},
		"other directory":             {add("dist/old/notes.txt", "mine"), `"old"`, 0},
		"other version":               {add("dist/legacyscope_0.0.9_linux_amd64.tar.gz", "old"), `"legacyscope_0.0.9_linux_amd64.tar.gz"`, 0},
		"directory with a name of the release": {func(r *release) {
			os.Remove(filepath.Join(r.root, "dist", last))
			write(t, filepath.Join(r.root, "dist", last, "notes.txt"), "mine")
		}, `"` + last + `"`, 0},
		"other file appears": {func(r *release) {
			compile := r.compile
			r.compile = func(ctx context.Context, p platform, path string) error {
				write(t, filepath.Join(r.root, "dist/notes.txt"), "mine")
				return compile(ctx, p, path)
			}
		}, `"notes.txt"`, 6},
		"interrupted": {func(r *release) {
			compile := r.compile
			r.compile = func(ctx context.Context, p platform, path string) error {
				if p.os != "linux" {
					return compile(ctx, p, path)
				}
				return context.Canceled
			}
		}, "context canceled", 3},
		"previous files are locked": {func(r *release) {
			r.rename = func(from, to string) error { return errBroken }
		}, "broken", 6},
		"new files are locked": {func(r *release) {
			rename := r.rename
			r.rename = func(from, to string) error {
				if to == filepath.Join(r.root, "dist") && filepath.Base(from) == "dist" {
					return errBroken
				}
				return rename(from, to)
			}
		}, "broken", 6},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := newRelease(t)
			for _, name := range append([]string{"checksums.txt"}, wantNames...) {
				write(t, filepath.Join(r.root, "dist", name), "previous "+name)
			}
			tt.change(&r)
			compiled, compile := 0, r.compile
			r.compile = func(ctx context.Context, p platform, path string) error {
				compiled++
				return compile(ctx, p, path)
			}
			before := readTree(t, filepath.Join(r.root, "dist"))
			err := r.run(t.Context())
			if err == nil || !strings.Contains(err.Error(), tt.want) || compiled != tt.compiled {
				t.Errorf("got %v after %d platforms", err, compiled)
			}
			after := readTree(t, filepath.Join(r.root, "dist"))
			if tt.want == `"notes.txt"` && tt.compiled > 0 {
				before["notes.txt"] = "mine"
			}
			if !equal(before, after) {
				t.Errorf("the previous files were changed: %q, %q", names(before), names(after))
			}
			checkNothingLeft(t, r)
		})
	}
}

func TestDestination(t *testing.T) {
	r, _ := newRelease(t)
	dist := filepath.Join(r.root, "dist")
	write(t, dist, "a file")
	if err := r.run(t.Context()); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("file: got %v", err)
	}
	if text, err := os.ReadFile(dist); string(text) != "a file" {
		t.Errorf("got %q, %v", text, err)
	}

	// An empty directory, an incomplete release and a complete one are replaced.
	if err := errors.Join(os.Remove(dist), os.Mkdir(dist, 0o777)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"empty", "incomplete", "complete"} {
		if err := r.run(t.Context()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if files := readTree(t, dist); len(files) != 7 || files["checksums.txt"] == "" {
			t.Errorf("%s: got %q", name, names(files))
		}
		if name == "empty" {
			os.Remove(filepath.Join(dist, wantNames[0]))
			write(t, filepath.Join(dist, "checksums.txt"), "")
		}
	}
	checkNothingLeft(t, r)

	// The directory for temporary files can belong to somebody else.
	write(t, filepath.Join(r.root, "build/notes.txt"), "mine")
	if err := r.run(t.Context()); err != nil {
		t.Error(err)
	}
	if got := readTree(t, filepath.Join(r.root, "build")); !equal(got, map[string]string{"notes.txt": "mine"}) {
		t.Errorf("got %q", got)
	}
	os.RemoveAll(filepath.Join(r.root, "build"))
	write(t, filepath.Join(r.root, "build"), "a file")
	if err := r.run(t.Context()); err == nil {
		t.Error("a file in place of the directory for temporary files is accepted")
	}
}

func TestLinkAsDestination(t *testing.T) {
	r, _ := newRelease(t)
	other := filepath.Join(r.root, "other")
	write(t, filepath.Join(other, "checksums.txt"), "mine")
	if err := os.Symlink(other, filepath.Join(r.root, "dist")); err != nil {
		t.Skip(err)
	}
	if err := r.run(t.Context()); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("got %v", err)
	}
	if got := readTree(t, other); !equal(got, map[string]string{"checksums.txt": "mine"}) {
		t.Errorf("got %q", got)
	}
}

// Another run can use the directory for temporary files at the same time.
func TestTwoRuns(t *testing.T) {
	r, _ := newRelease(t)
	compile := r.compile
	r.compile = func(ctx context.Context, p platform, path string) error {
		write(t, filepath.Join(r.root, "build/release-other/program"), "other")
		return compile(ctx, p, path)
	}
	if err := r.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, filepath.Join(r.root, "build")); !equal(got, map[string]string{"release-other/": "", "release-other/program": "other"}) {
		t.Errorf("got %q", got)
	}
}

// If not even the way back works, the message says where the files are.
func TestPreviousFilesCannotReturn(t *testing.T) {
	r, _ := newRelease(t)
	dist := filepath.Join(r.root, "dist")
	write(t, filepath.Join(dist, "checksums.txt"), "previous")
	rename := r.rename
	r.rename = func(from, to string) error {
		if to == dist {
			return errBroken
		}
		return rename(from, to)
	}
	err := r.run(t.Context())
	if err == nil {
		t.Fatal("no error")
	}
	_, place, _ := strings.Cut(err.Error(), "the previous files are in ")
	place, _, _ = strings.Cut(place, ": ")
	if got := readTree(t, place); !equal(got, map[string]string{"checksums.txt": "previous"}) {
		t.Errorf("%v: got %q", err, got)
	}
}

// A file that appears at the last moment is moved away with the previous
// files, but it is never deleted.
func TestFileAppearsAtTheLastMoment(t *testing.T) {
	r, output := newRelease(t)
	dist := filepath.Join(r.root, "dist")
	write(t, filepath.Join(dist, "checksums.txt"), "previous")
	rename := r.rename
	r.rename = func(from, to string) error {
		if from == dist {
			write(t, filepath.Join(dist, "notes.txt"), "mine")
		}
		return rename(from, to)
	}
	if err := r.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := readTree(t, dist); len(got) != 7 {
		t.Errorf("got %q", names(got))
	}
	_, place, _ := strings.Cut(output.String(), "warning: some previous files are still in ")
	place, _, _ = strings.Cut(place, ": ")
	if got := readTree(t, place); !equal(got, map[string]string{"notes.txt": "mine"}) {
		t.Errorf("%s\ngot %q", output, got)
	}
}

func TestInterruptBetweenSteps(t *testing.T) {
	r, _ := newRelease(t)
	ctx, cancel := context.WithCancel(t.Context())
	create := r.create
	r.create = func(path string) (io.WriteCloser, error) {
		if filepath.Base(path) == "checksums.txt" {
			cancel()
		}
		return create(path)
	}
	if err := r.run(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
	if got := readTree(t, r.root); len(got["dist/checksums.txt"]) != 0 {
		t.Errorf("got %q", names(got))
	}
	checkNothingLeft(t, r)
}

// Settings of the user must not change the programs.
func TestEnvironment(t *testing.T) {
	got := environment([]string{
		"PATH=/bin", "Home=/home/a", "GOFLAGS=-tags=x", "GOAMD64=v3", "goarm64=v9.0", "GOOS=plan9", "GOARCH=386", "GOEXPERIMENT=x", "GOTOOLCHAIN=go1.99.0", "CGO_ENABLED=1", "CGO_CFLAGS=-g",
		"GOROOT=/go", "GOPATH=/a", "GOCACHE=/b", "GOMODCACHE=/c", "GOTMPDIR=/d", "GOENV=/e", "GOWORK=/f",
	}, platform{"linux", "arm64"})
	want := []string{
		"PATH=/bin", "Home=/home/a", "GOROOT=/go", "GOPATH=/a", "GOCACHE=/b", "GOMODCACHE=/c", "GOTMPDIR=/d",
		"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOOS=linux", "GOARCH=arm64",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestCompile(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip(err)
	}
	backend := tempdir.New(t)
	write(t, filepath.Join(backend, "go.mod"), "module example\n")
	write(t, filepath.Join(backend, "cmd/legacyscope/main.go"), "package main\n\nfunc main() { missing() }\n")
	output := filepath.Join(backend, "program")
	p := platform{"linux", "amd64"}
	if err := compiler(backend)(t.Context(), p, output); err == nil || !strings.Contains(err.Error(), "undefined: missing") {
		t.Errorf("got %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := compiler(backend)(ctx, p, output); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// The version is a part of file names.
func TestVersion(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9a-z.]+)?$`).MatchString(version.Application) {
		t.Errorf("got %q", version.Application)
	}
}

// The real texts can be used, and lines end in the same way on all systems.
func TestDocuments(t *testing.T) {
	r := newDefaultRelease(filepath.Join("..", "..", ".."), "0.1.0", io.Discard)
	files, err := r.documents()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].name != "LICENSE" || files[1].name != "README.md" {
		t.Fatalf("got %+v", files)
	}
	for _, file := range files {
		if text := string(file.data); strings.Contains(text, "\r") || strings.Contains(text, "{{") || strings.Contains(text, "](") {
			t.Errorf("%s contains a carriage return, a placeholder or a link", file.name)
		}
	}
	if !strings.HasPrefix(string(files[1].data), "# LegacyScope 0.1.0\n") {
		t.Errorf("got %.40q", files[1].data)
	}
}
