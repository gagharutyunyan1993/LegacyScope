// Command release builds the archives of a LegacyScope release for all
// supported platforms and writes them, with their checksums, to the directory
// dist of the repository. The same sources and the same version of Go always
// give the same files. Run it in the directory backend:
//
//	go run ./tools/release
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"legacyscope/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := start(ctx, os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintf(os.Stderr, "release: %v\n", err)
		os.Exit(1)
	}
}

// start creates the release of the repository that contains the current
// directory.
func start(ctx context.Context, out io.Writer) error {
	backend, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(backend, "cmd", "legacyscope")); err != nil {
		return fmt.Errorf("run this program in the directory backend: %w", err)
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
	create  func(path string) (io.WriteCloser, error)
	rename  func(from, to string) error
}

func newDefaultRelease(root, version string, out io.Writer) release {
	return release{
		root: root, version: version, out: out,
		compile: compiler(filepath.Join(root, "backend")),
		create:  func(path string) (io.WriteCloser, error) { return os.Create(path) },
		rename:  os.Rename,
	}
}

const (
	licenseFile   = "LICENSE"
	guideFile     = "README.md"
	checksumsFile = "checksums.txt"
	placeholder   = "{{version}}" // in the guide
)

// run creates all files in a temporary directory and publishes them together.
// If anything fails before that, dist stays as it is.
func (r release) run(ctx context.Context) (err error) {
	documents, err := r.documents()
	if err != nil {
		return err
	}
	if err := r.checkDestination(); err != nil {
		return err // better now than after all programs were built
	}
	w, err := newWorkspace(r.root)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.remove()) }()

	var checksums []checksum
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
		sum, err := r.write(filepath.Join(w.files, name), func(out io.Writer) error { return p.pack(out, files) })
		if err != nil {
			return err
		}
		checksums = append(checksums, checksum{sum, name})
	}
	slices.SortFunc(checksums, func(a, b checksum) int { return cmp.Compare(a.name, b.name) })
	var list bytes.Buffer
	for _, c := range checksums {
		fmt.Fprintf(&list, "%x  %s\n", c.sum, c.name)
	}
	if _, err := r.write(filepath.Join(w.files, checksumsFile), func(out io.Writer) error {
		_, err := out.Write(list.Bytes())
		return err
	}); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	if err := r.checkDestination(); err != nil {
		return err // building takes time
	}
	if err := r.publish(w); err != nil {
		return err
	}
	fmt.Fprintf(r.out, "%sCreated %s\n", list.Bytes(), r.destination())
	return nil
}

type checksum struct {
	sum  []byte
	name string
}

// documents returns the files that all archives contain, apart from the
// program.
func (r release) documents() ([]file, error) {
	license, err := readText(filepath.Join(r.root, licenseFile))
	if err != nil {
		return nil, err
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
	return []file{{name: licenseFile, data: []byte(license)}, {name: guideFile, data: []byte(guide)}}, nil
}

func readText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil && len(bytes.TrimSpace(data)) == 0 {
		err = fmt.Errorf("%s is empty", path)
	}
	return string(data), err
}
