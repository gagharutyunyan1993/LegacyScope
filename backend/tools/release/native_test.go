//go:build integration

package main

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// TestNativeArtifact starts the program of a finished release. TestArtifacts
// does this as well, but only for the platform of the computer, and is also
// green if it has started nothing. Here the variable LEGACYSCOPE_NATIVE names
// the expected platform, for example linux/arm64, and another one is an error.
// After a success, the file in LEGACYSCOPE_PROOF says which archive was used.
// The test never builds a program.
func TestNativeArtifact(t *testing.T) {
	want := os.Getenv("LEGACYSCOPE_NATIVE")
	if want == "" {
		t.Skip("LEGACYSCOPE_NATIVE names no platform")
	}
	here := platform{runtime.GOOS, runtime.GOARCH}
	if here.String() != want {
		t.Fatalf("this computer is %s and not %s", here, want)
	}
	dist := os.Getenv("LEGACYSCOPE_DIST")
	if dist == "" {
		t.Fatal("LEGACYSCOPE_DIST names no finished release")
	}
	files := readTree(t, dist)
	archives, err := checkFiles(files, version.Application, wantDocuments(t, version.Application))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives[here]) == 0 {
		t.Fatalf("a release contains no archive for %s", here)
	}
	program := []byte(archives[here][0].data)
	checkProgram(t, here, program)
	checkUse(t, here, archives[here])
	if t.Failed() {
		return
	}

	info, err := buildinfo.Read(bytes.NewReader(program))
	if err != nil {
		t.Fatal(err)
	}
	text, err := json.Marshal(proof{Platform: want, SHA256: hex(files[release{version: version.Application}.archiveName(here)]), Go: info.GoVersion})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("the program was started: %s", text)
	if path := os.Getenv("LEGACYSCOPE_PROOF"); path != "" {
		if err := os.WriteFile(path, text, 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

// TestNativeArtifactFails runs the test above, in a process of its own, with
// programs that are wrong although their archives and checksums are right.
func TestNativeArtifactFails(t *testing.T) {
	here := platform{runtime.GOOS, runtime.GOARCH}
	other := platform{"linux", "arm64"}
	if here == other {
		other = platform{"linux", "amd64"}
	}
	test, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// build creates a release from changed sources. Only the program for this
	// computer is real.
	build := func(t *testing.T, path, old, new string) string {
		root := filepath.Join(tempdir.New(t), "build")
		copySources(t, root)
		if path != "" {
			edit(t, filepath.Join(root, path), old, new)
		}
		r := newDefaultRelease(root, version.Application, io.Discard)
		compile := r.compile
		r.compile = func(ctx context.Context, p platform, output string) error {
			if p != here {
				return os.WriteFile(output, []byte("not used"), 0o666)
			}
			return compile(ctx, p, output)
		}
		if err := r.run(t.Context()); err != nil {
			t.Fatal(err)
		}
		return r.destination()
	}
	const versionFile = "backend/internal/version/version.go"
	for name, c := range map[string]struct {
		native         string
		path, old, new string // the change of the sources
		isNotFinished  bool   // no release at all
		want           string // in the output; empty for a success
	}{
		"right":          {native: here.String()},
		"other platform": {native: other.String(), want: "this computer is " + here.String() + " and not " + other.String()},
		"no release":     {native: here.String(), isNotFinished: true, want: "LEGACYSCOPE_DIST names no finished release"},
		"wrong version":  {native: here.String(), path: versionFile, old: `"` + version.Application + `"`, new: `"9.9.9"`, want: "LegacyScope 9.9.9"},
		"wrong report":   {native: here.String(), path: versionFile, old: `Schema = "1.0"`, new: `Schema = "1.1"`, want: "got the code 0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dist := ""
			if !c.isNotFinished {
				dist = build(t, c.path, c.old, c.new)
			}
			proofFile := filepath.Join(tempdir.New(t), here.proofFile())
			command := exec.Command(test, "-test.run=^TestNativeArtifact$", "-test.v")
			command.Env = append(os.Environ(), "LEGACYSCOPE_NATIVE="+c.native, "LEGACYSCOPE_DIST="+dist, "LEGACYSCOPE_PROOF="+proofFile)
			output, err := command.CombinedOutput()
			text, proofErr := os.ReadFile(proofFile)
			if c.want != "" {
				if err == nil || !strings.Contains(string(output), c.want) || proofErr == nil {
					t.Errorf("got %v, the proof %q and\n%s", err, text, output)
				}
				return
			}
			var got proof
			if err := json.Unmarshal(text, &got); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			want := proof{here.String(), hex(readTree(t, dist)[release{version: version.Application}.archiveName(here)]), runtime.Version()}
			if err != nil || got != want {
				t.Errorf("got %v and %+v instead of %+v", err, got, want)
			}
		})
	}
}
