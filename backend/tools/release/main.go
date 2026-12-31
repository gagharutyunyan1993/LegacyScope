// Command release builds the archives of a LegacyScope release for all
// supported platforms and writes them, with their checksums, to the directory
// dist of the repository. The same sources and the same version of Go always
// give the same files. Run it in the directory backend:
//
//	go run ./tools/release
//
// The workflow release.yml also uses these commands, which only read:
//
//	go run ./tools/release check -mode "Release candidate" -tag v0.2.0
//	go run ./tools/release builds <number> <number>
//	go run ./tools/release compare <directory> <directory>
//	go run ./tools/release summary ...
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"legacyscope/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := start(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "release: %v\n", err)
		os.Exit(1)
	}
}

// start creates the release of the repository that contains the current
// directory, or carries out another command.
func start(ctx context.Context, args []string, out io.Writer) error {
	backend, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(backend, "cmd", "legacyscope")); err != nil {
		return fmt.Errorf("run this program in the directory backend: %w", err)
	}
	if len(args) > 0 {
		return newDefaultRelease(filepath.Dir(backend), version.Application, io.Discard).command(args, out)
	}
	compiler, err := goVersion(ctx, backend)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "LegacyScope %s, built with %s\n", version.Application, compiler)
	return newDefaultRelease(filepath.Dir(backend), version.Application, out).run(ctx)
}

// release creates the archives of one version. Tests replace the functions.
type release struct {
	root    string // of the repository
	version string
	out     io.Writer
	compile func(ctx context.Context, p platform, output string) error
	goRoot  func(ctx context.Context) (string, error) // the directory of Go
	create  func(path string) (io.WriteCloser, error)
	rename  func(from, to string) error
}

func newDefaultRelease(root, version string, out io.Writer) release {
	return release{
		root: root, version: version, out: out,
		compile: compiler(filepath.Join(root, "backend")),
		goRoot:  func(ctx context.Context) (string, error) { return goRoot(ctx, filepath.Join(root, "backend")) },
		create:  func(path string) (io.WriteCloser, error) { return os.Create(path) },
		rename:  os.Rename,
	}
}

const (
	licenseFile   = "LICENSE"
	noticeFile    = "NOTICE" // becomes the beginning of LICENSE in the archives
	goLicenseFile = "LICENSE-Go"
	guideFile     = "README.md"
	checksumsFile = "checksums.txt"
	placeholder   = "{{version}}" // in the guide
	repository    = "https://github.com/gagharutyunyan1993/LegacyScope"
)

// run creates all files in a temporary directory and publishes them together.
// If anything fails before that, dist stays as it is.
func (r release) run(ctx context.Context) (err error) {
	documents, err := r.documents(ctx)
	if err != nil {
		return err
	}
	before, err := r.inspect(r.destination())
	if err != nil {
		return fmt.Errorf("%s: %w", r.destination(), err) // better now than after all programs were built
	}
	w, err := newWorkspace(r.root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.remove()) }()

	archives := bundle{}
	for _, p := range platforms {
		fmt.Fprintf(r.out, "Building %s\n", p)
		program := filepath.Join(w.programs, p.os+"_"+p.arch)
		if err := r.compile(ctx, p, program); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		data, err := os.ReadFile(program)
		if err != nil {
			return err
		}
		files := append([]file{{name: p.program(), data: data, executable: true}}, documents...)
		name := r.archiveName(p)
		archives[name], err = r.write(filepath.Join(w.files, name), func(out io.Writer) error { return p.pack(out, files) })
		if err != nil {
			return err
		}
	}
	list := archives.checksums()
	if _, err := r.write(filepath.Join(w.files, checksumsFile), func(out io.Writer) error {
		_, err := out.Write(list)
		return err
	}); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.inspectAgain(r.destination(), before); err != nil {
		return err // building takes time
	}
	if err := r.publish(w, before); err != nil {
		return err
	}
	fmt.Fprintf(r.out, "%sCreated %s\n", list, r.destination())
	return nil
}

// documents returns the files that all archives contain, apart from the
// program.
func (r release) documents(ctx context.Context) ([]file, error) {
	notice, err := readText(filepath.Join(r.root, noticeFile))
	if err != nil {
		return nil, err
	}
	license, err := readText(filepath.Join(r.root, licenseFile))
	if err != nil {
		return nil, err
	}
	goLicense, err := r.goLicense(ctx)
	if err != nil {
		return nil, fmt.Errorf("license of Go: %w", err)
	}
	path := filepath.Join(r.root, "backend", "tools", "release", "archive", guideFile)
	guide, err := readText(path)
	if err != nil {
		return nil, err
	}
	if !strings.Contains(guide, placeholder) {
		return nil, fmt.Errorf("%s does not contain %s", path, placeholder)
	}
	guide = strings.ReplaceAll(guide, placeholder, r.version)
	source := "The source code of this version is available at <" + repository + "/tree/v" + r.version + ">."
	if strings.HasSuffix(r.version, "-dev") { // there is no tag, and the sources may never have been published
		source = "This is a development build and not a release. To obtain the corresponding source code, contact the person or organization that provided this build. " +
			"The project repository is <" + repository + ">."
	}
	guide = strings.ReplaceAll(guide, "{{source}}", source)
	return []file{
		{name: licenseFile, data: []byte(notice + "\n" + license)}, {name: goLicenseFile, data: []byte(goLicense)}, {name: guideFile, data: []byte(guide)},
	}, nil
}

// goLicense returns the license of the Go library, which is a part of every
// program. It comes from the Go that compiles them, so the two belong together.
func (r release) goLicense(ctx context.Context) (string, error) {
	root, err := r.goRoot(ctx)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(root) {
		return "", fmt.Errorf("%q is no absolute path", root)
	}
	return readText(filepath.Join(root, "LICENSE"))
}

func readText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil && len(bytes.TrimSpace(data)) == 0 {
		err = fmt.Errorf("%s is empty", path)
	}
	return string(data), err
}
