//go:build integration

package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// finished returns the directory with the files of a release. It is the one in
// the variable LEGACYSCOPE_DIST, so that finished archives can be checked on a
// computer without Go. Otherwise it builds the release twice, in different
// directories and with different caches, and compares the results.
func finished(t *testing.T) string {
	if dist := os.Getenv("LEGACYSCOPE_DIST"); dist != "" {
		return dist
	}
	build := func(name string) string {
		root := filepath.Join(tempdir.New(t), name)
		copySources(t, root)
		if err := newDefaultRelease(root, version.Application, io.Discard).run(t.Context()); err != nil {
			t.Fatal(err)
		}
		return filepath.Join(root, "dist")
	}
	first := build("first")
	t.Setenv("GOCACHE", tempdir.New(t))
	t.Setenv("GOAMD64", "v3")
	t.Setenv("GOFLAGS", "-ldflags=-s")
	second := build("второй build")
	a, b := readTree(t, first), readTree(t, second)
	for name := range a {
		if a[name] != b[name] {
			t.Errorf("%s is different in the second build", name)
		}
	}
	return second
}

// copySources copies what is necessary to build a release.
func copySources(t *testing.T, root string) {
	t.Helper()
	repository := filepath.Join("..", "..", "..")
	for _, path := range []string{"LICENSE", "backend/go.mod", "backend/cmd", "backend/internal", "backend/tools/release/archive"} {
		err := filepath.WalkDir(filepath.Join(repository, path), func(from string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || strings.HasSuffix(from, "_test.go") {
				return err
			}
			name, err := filepath.Rel(repository, from)
			if err != nil {
				return err
			}
			text, err := os.ReadFile(from)
			write(t, filepath.Join(root, name), string(text))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestArtifacts(t *testing.T) {
	dist := finished(t)
	files := readTree(t, dist)
	r := release{version: version.Application}
	want := r.fileNames()
	slices.Sort(want)
	if got := names(files); !slices.Equal(got, want) {
		t.Fatalf("got the files %q", got)
	}
	var checksums strings.Builder
	for _, name := range want[1:] { // without checksums.txt
		fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256([]byte(files[name])), name)
	}
	if want[0] != checksumsFile || files[checksumsFile] != checksums.String() {
		t.Errorf("got the checksums\n%swant\n%s", files[checksumsFile], &checksums)
	}
	for _, p := range platforms {
		t.Run(p.os+"_"+p.arch, func(t *testing.T) {
			name := r.archiveName(p)
			readArchive(t, name, files[name]) // checks times, owners and the format
			content := unpack(t, name, files[name])
			if got := slices.Sorted(func(yield func(string) bool) {
				for name, file := range content {
					if !yield(fmt.Sprintf("%s %s", name, file.mode())) {
						return
					}
				}
			}); !slices.Equal(got, []string{"LICENSE -rw-r--r--", "README.md -rw-r--r--", p.program() + " -rwxr-xr-x"}) {
				t.Errorf("got %q", got)
			}
			checkProgram(t, p, content[p.program()].data)
			if p.os == runtime.GOOS && p.arch == runtime.GOARCH {
				checkUse(t, p, content)
			}
		})
	}
}

func unpack(t *testing.T, name, text string) map[string]file {
	t.Helper()
	files := map[string]file{}
	add := func(name string, mode fs.FileMode, content io.Reader) {
		data, err := io.ReadAll(content)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = file{name, data, mode&0o111 != 0}
	}
	if strings.HasSuffix(name, ".zip") {
		archive, err := zip.NewReader(strings.NewReader(text), int64(len(text)))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range archive.File {
			content, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			add(f.Name, f.Mode(), content)
			content.Close()
		}
		return files
	}
	compressed, err := gzip.NewReader(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	archive := tar.NewReader(compressed)
	for {
		h, err := archive.Next()
		if err == io.EOF {
			return files
		} else if err != nil {
			t.Fatal(err)
		}
		add(h.Name, h.FileInfo().Mode(), archive)
	}
}

// checkProgram checks a program without running it: the format of the file,
// the architecture, the settings of the build, and that it contains no paths of
// this computer.
func checkProgram(t *testing.T, p platform, program []byte) {
	t.Helper()
	data := bytes.NewReader(program)
	switch p.os {
	case "windows":
		file, err := pe.NewFile(data)
		if err != nil {
			t.Fatal(err)
		}
		header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
		want := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}[p.arch]
		if !ok || file.Machine != want || header.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_CUI {
			t.Errorf("got the machine %#x and %+v", file.Machine, file.OptionalHeader)
		}
	case "linux":
		file, err := elf.NewFile(data)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]elf.Machine{"amd64": elf.EM_X86_64, "arm64": elf.EM_AARCH64}[p.arch]
		isDynamic := slices.ContainsFunc(file.Progs, func(part *elf.Prog) bool { return part.Type == elf.PT_INTERP })
		if file.Class != elf.ELFCLASS64 || file.Machine != want || file.Type != elf.ET_EXEC || isDynamic {
			t.Errorf("got %+v, dynamic: %v", file.FileHeader, isDynamic)
		}
	case "darwin":
		file, err := macho.NewFile(data)
		if err != nil {
			t.Fatal(err)
		}
		const codeSignature = 0x1d // LC_CODE_SIGNATURE; macOS starts no program for arm64 without one
		isSigned := slices.ContainsFunc(file.Loads, func(load macho.Load) bool { return file.ByteOrder.Uint32(load.Raw()) == codeSignature })
		want := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[p.arch]
		if file.Cpu != want || file.Type != macho.TypeExec || p.arch == "arm64" && !isSigned {
			t.Errorf("got %+v, signed: %v", file.FileHeader, isSigned)
		}
	}

	info, err := buildinfo.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	for key, want := range map[string]string{
		"GOOS": p.os, "GOARCH": p.arch, "CGO_ENABLED": "0", "-trimpath": "true", "vcs.revision": "", "-ldflags": "",
		"GOAMD64": map[bool]string{true: "v1"}[p.arch == "amd64"], "GOARM64": map[bool]string{true: "v8.0"}[p.arch == "arm64"],
	} {
		if settings[key] != want {
			t.Errorf("%s is %q", key, settings[key])
		}
	}
	if info.Path != "legacyscope/cmd/legacyscope" || len(info.Deps) != 0 {
		t.Errorf("got %+v", info)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	directory, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{home, directory, "второй build"} {
		if bytes.Contains(program, []byte(path)) || bytes.Contains(program, []byte(filepath.ToSlash(path))) {
			t.Errorf("the program contains the path %s", path)
		}
	}
}

// checkUse unpacks the archive like a user and runs the program.
func checkUse(t *testing.T, p platform, content map[string]file) {
	dir := filepath.Join(tempdir.New(t), "папка with space")
	if err := os.Mkdir(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	for name, f := range content {
		if err := os.WriteFile(filepath.Join(dir, name), f.data, f.mode()); err != nil {
			t.Fatal(err)
		}
	}
	checkGuide(t, p, dir, string(content[guideFile].data))

	run := func(args ...string) (code int, stdout, stderr string) {
		t.Helper()
		var out, messages bytes.Buffer
		command := exec.Command(filepath.Join(dir, p.program()), args...)
		command.Dir, command.Stdout, command.Stderr = dir, &out, &messages
		if err := command.Run(); err != nil {
			if exit, ok := errors.AsType[*exec.ExitError](err); !ok {
				t.Fatal(err)
			} else {
				code = exit.ExitCode()
			}
		}
		return code, out.String(), messages.String()
	}
	check := func(args []string, wantCode int, wantStdout, wantStderr string) {
		t.Helper()
		code, stdout, stderr := run(args...)
		if code != wantCode || wantStdout != "" && stdout != wantStdout || wantStdout == "" && wantCode != 0 && stdout != "" ||
			!strings.Contains(stderr, wantStderr) || wantStderr == "" && stderr != "" {
			t.Errorf("%q: got the code %d, %.300q and %q", args, code, stdout, stderr)
		}
	}
	check([]string{"--version"}, 0, "LegacyScope "+version.Application+"\n", "")
	if code, stdout, stderr := run("--help"); code != 0 || !strings.Contains(stdout, "Usage:") || stderr != "" {
		t.Errorf("help: got %d, %q, %q", code, stdout, stderr)
	}

	// The reports are the ones that were worked out by hand.
	sample := filepath.Join("..", "..", "..", "samples", "rpgle", "11-order-demo")
	sources := readTree(t, sample)
	project := filepath.Join(dir, "order demo")
	for name, text := range sources {
		if !strings.HasSuffix(name, "/") {
			write(t, filepath.Join(project, name), text)
		}
	}
	expected := func(name string) string {
		text, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "expected", "11-order-demo", name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Replace(string(text), `"analyzerVersion": "0.1.0"`, `"analyzerVersion": "`+version.Application+`"`, 1)
	}
	impact := []string{"impact", "order demo", "--name", "order-demo", "--target", "column:CUSTOMERS.CUSTOMER_ID"}
	check([]string{"analyze", "order demo", "--name", "order-demo"}, 0, expected("analyze.json"), "")
	check(impact, 0, expected("impact.json"), "")

	check([]string{"analyze", "missing"}, 1, "", "cannot read the project")
	check([]string{"analyze"}, 2, "", "missing argument")
	check([]string{"impact", "order demo"}, 2, "", "--target")

	report := filepath.Join(dir, "report.json")
	write(t, report, "mine")
	check([]string{"analyze", "order demo", "--name", "order-demo", "--output", "report.json"}, 1, "", "already exists")
	if text, err := os.ReadFile(report); string(text) != "mine" {
		t.Errorf("the existing report was changed: %.40q, %v", text, err)
	}
	check([]string{"analyze", "order demo", "--name", "order-demo", "--output", "report.json", "--overwrite"}, 0, "", "")
	if text, err := os.ReadFile(report); string(text) != expected("analyze.json") {
		t.Errorf("the report was not replaced: %.40q, %v", text, err)
	}
	for name := range sources {
		if strings.HasSuffix(name, ".sqlrpgle") || strings.HasSuffix(name, ".rpgle") {
			check([]string{"analyze", "order demo", "--output", filepath.Join("order demo", name), "--overwrite"}, 1, "", "it is an analyzed source file")
		}
	}
	if got := readTree(t, project); !equal(got, sources) {
		t.Errorf("the sources were changed: %q", names(got))
	}
}

// checkGuide runs the commands of the README as they are.
func checkGuide(t *testing.T, p platform, dir, guide string) {
	t.Helper()
	language, script, shell := "bash", "guide.sh", []string{"sh", "-e"}
	if p.os == "windows" {
		language, script, shell = "powershell", "guide.ps1", []string{"powershell", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File"}
	}
	_, commands, found := strings.Cut(guide, "```"+language+"\n")
	commands, _, closed := strings.Cut(commands, "```")
	if !found || !closed {
		t.Fatal("the README has no commands for this system")
	}
	write(t, filepath.Join(dir, script), commands)
	command := exec.Command(shell[0], append(shell[1:], script)...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "LegacyScope "+version.Application {
		t.Fatalf("the commands of the README failed: %v\n%s", err, output)
	}
	for name, wantItems := range map[string]int{"analysis.json": 0, "impact.json": 1} {
		text, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		var report struct {
			AnalyzerVersion string
			Diagnostics     []any
			Impact          struct {
				Items []struct{ EntityID string }
			}
		}
		if err := json.Unmarshal(text, &report); err != nil {
			t.Fatal(err)
		}
		if items := report.Impact.Items; report.AnalyzerVersion != version.Application || len(report.Diagnostics) != 0 || len(items) != wantItems || wantItems > 0 && items[0].EntityID != "program:ORDERSUM" {
			t.Errorf("%s: got %s", name, text)
		}
	}
}
