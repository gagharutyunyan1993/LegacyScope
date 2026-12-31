package main

import (
	"bytes"
	"context"
	"errors"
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
	write(t, filepath.Join(root, "NOTICE"), "the notice\n")
	write(t, filepath.Join(root, "LICENSE"), "the license\n")
	write(t, filepath.Join(root, "backend/tools/release/archive/README.md"), "# LegacyScope {{version}}\n")
	goRoot := filepath.Join(filepath.Dir(root), "go")
	write(t, filepath.Join(goRoot, "LICENSE"), "the license of Go\n")
	output = &bytes.Buffer{}
	r = newDefaultRelease(root, "0.1.0", output)
	r.goRoot = func(context.Context) (string, error) { return goRoot, nil }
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
	for _, name := range wantNames {
		target := strings.Split(strings.Split(name, ".")[2], "_") // "0_windows_amd64"
		system, architecture := target[1], target[2]
		program := "legacyscope"
		if system == "windows" {
			program += ".exe"
		}
		want := []entry{
			{program, 0o755, "program for " + system + " " + architecture},
			{"LICENSE", 0o644, "the notice\n\nthe license\n"}, {"LICENSE-Go", 0o644, "the license of Go\n"}, {"README.md", 0o644, "# LegacyScope 0.1.0\n"},
		}
		if got, err := readArchive(name, dist[name]); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %+v, %v", name, got, err)
		}
	}
	checksums := checksumsOf(dist)
	if got := dist["checksums.txt"]; got != checksums {
		t.Errorf("got\n%swant\n%s", got, checksums)
	}
	if !strings.HasSuffix(output.String(), checksums+"Created "+filepath.Join(r.root, "dist")+"\n") || strings.Contains(output.String(), "warning") {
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
		"no NOTICE":                   {remove("NOTICE"), "NOTICE", 0},
		"empty NOTICE":                {add("NOTICE", ""), "NOTICE is empty", 0},
		"blank NOTICE":                {add("NOTICE", " \n\n"), "NOTICE is empty", 0},
		"no license of Go":            {remove("../go/LICENSE"), "license of Go", 0},
		"empty license of Go":         {add("../go/LICENSE", "\n"), "LICENSE is empty", 0},
		"no Go": {func(r *release) {
			r.goRoot = func(context.Context) (string, error) { return "", errBroken }
		}, "license of Go: broken", 0},
		"unknown directory of Go": {func(r *release) {
			r.goRoot = func(context.Context) (string, error) { return "", nil }
		}, `license of Go: "" is no absolute path`, 0},
		"no README":                {remove(guide), "README.md", 0},
		"empty README":             {add(guide, ""), "README.md is empty", 0},
		"README without a version": {add(guide, "# LegacyScope 0.0.9"), "{{version}}", 0},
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
			writeBundle(t, filepath.Join(r.root, "dist"), "previous")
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

	if err := os.Remove(dist); err != nil {
		t.Fatal(err)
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
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip(err)
	}
	r := newDefaultRelease(filepath.Join("..", "..", ".."), "0.1.0", io.Discard)
	files, err := r.documents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files[0].name != "LICENSE" || files[1].name != "LICENSE-Go" || files[2].name != "README.md" {
		t.Fatalf("got %d files, the first one is %s", len(files), files[0].name)
	}
	for _, file := range files {
		if text := string(file.data); strings.Contains(text, "\r") || strings.Contains(text, "{{") || strings.Contains(text, "](") {
			t.Errorf("%s contains a carriage return, a placeholder or a link", file.name)
		}
	}
	if license := string(files[0].data); !strings.HasPrefix(license, "LegacyScope\nCopyright (c) 2026 Gagik Harutyunyan\n\n") ||
		strings.Count(license, "https://mozilla.org/MPL/2.0/.\n\nMozilla Public License Version 2.0\n====") != 1 {
		t.Errorf("LICENSE does not consist of the notice, an empty line and the MPL: %.600q", license)
	}
	if string(files[1].data) != goLicense(t) {
		t.Error("this Go has another license than testdata/go-license.txt; compare them, and copy the new one")
	}
	// The sources of a development build may never have been published.
	const development = "This is a development build and not a release. To obtain the corresponding source code, contact the person or organization that provided this build. " +
		"The project repository is <https://github.com/gagharutyunyan1993/LegacyScope>."
	const stable = "The source code of this version is available at <https://github.com/gagharutyunyan1993/LegacyScope/tree/v"
	for version, want := range map[string]string{"0.2.0-dev": development, "0.3.0-dev": development, "0.2.0": stable + "0.2.0>.", "1.0.0": stable + "1.0.0>."} {
		r.version = version
		files, err := r.documents(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if guide := string(files[2].data); !strings.Contains(guide, "Mozilla Public License 2.0. "+want+"\n") || strings.Contains(guide, "/tree/") != (want != development) {
			t.Errorf("%s: the README names another place of the source code:\n%s", version, guide)
		}
	}
	if !strings.HasPrefix(string(files[2].data), "# LegacyScope 0.1.0\n") {
		t.Errorf("got %.40q", files[2].data)
	}
}
