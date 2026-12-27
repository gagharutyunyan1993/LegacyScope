package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// startMessage does not depend on the reason of the failure.
const startMessage = "legacyscope: internal error: unexpected failure\nLegacyScope version: " + version.Application + "\n"

var withLocation = regexp.MustCompile("^" + regexp.QuoteMeta(startMessage) + `Location: legacyscope/protect_test\.go:\d+` + "\n$")

// failures are programs that panic after they have written a part of a report.
var failures = map[string]func() int{
	"text":              func() int { panic("secret") },
	"error":             func() int { panic(errors.New("secret")) },
	"wrapped error":     func() int { panic(fmt.Errorf("secret: %w", os.ErrNotExist)) },
	"nil":               func() int { panic(nil) },
	"index":             func() int { return len(os.Args[len(os.Args)]) },
	"nil pointer":       func() int { return int(*(*uint8)(nil)) },
	"control character": func() int { panic("secret\r\n\x1b[31mwarning: \u202e\xff") },
	"absolute path":     func() int { panic(`open C:\secret\APP.rpgle /home/secret/APP.rpgle`) },
	"panicking error":   func() int { panic(secretError{}) },
}

// secretError is a value that nobody should try to print.
type secretError struct{}

func (secretError) Error() string { panic("secret in Error") }

func TestProtect(t *testing.T) {
	for name, fail := range failures {
		var stderr bytes.Buffer
		if code := protect(&stderr, fail); code != 1 || !withLocation.MatchString(stderr.String()) {
			t.Errorf("%s: got %d and %q", name, code, stderr.String())
		}
	}
	for _, want := range []int{0, 1, 2} {
		var stderr bytes.Buffer
		if code := protect(&stderr, func() int { return want }); code != want || stderr.Len() != 0 {
			t.Errorf("got %d and %q, want %d", code, stderr.String(), want)
		}
	}
}

// A user can ask Go for the behavior of old versions, where recover returns nil
// for this panic.
func TestProtectWithOldNilPanic(t *testing.T) {
	t.Setenv("GODEBUG", "panicnil=1")
	var stderr bytes.Buffer
	if code := protect(&stderr, failures["nil"]); code != 1 || !withLocation.MatchString(stderr.String()) {
		t.Errorf("got %d and %q", code, stderr.String())
	}
}

func TestProtectWithoutLocation(t *testing.T) {
	var missing *bytes.Buffer
	for name, fail := range map[string]func() int{"no function": nil, "only the standard library": missing.Len} {
		var stderr bytes.Buffer
		if code := protect(&stderr, fail); code != 1 || stderr.String() != startMessage {
			t.Errorf("%s: got %d and %q", name, code, stderr.String())
		}
	}
}

// The variable is only known to the program of the tests: see testMain.
const failureVariable = "LEGACYSCOPE_TEST_FAILURE"

// The process ends with the documented code and does not touch its output.
func TestProcessOfFailure(t *testing.T) {
	for name := range failures {
		var stdout, stderr bytes.Buffer
		command := exec.Command(os.Args[0])
		command.Env = append(os.Environ(), failureVariable+"="+name)
		command.Stdout, command.Stderr = &stdout, &stderr
		code := exitCode(t, command.Run())
		if code != 1 || stdout.String() != `{"files": [` || !withLocation.MatchString(stderr.String()) || strings.Contains(stderr.String(), "secret") {
			t.Errorf("%s: got %d, %q and %q", name, code, stdout.String(), stderr.String())
		}
	}
}

// The real program, compiled with a mistake in the command line.
func TestProgramWithMistake(t *testing.T) {
	if os.Getenv("LEGACYSCOPE_BINARY") != "" {
		t.Skip("the program was not built by the tests")
	}
	dir := tempdir.New(t)
	original, err := filepath.Abs("../../internal/cli/cli.go")
	noError(t, err)
	mistake := filepath.Join(dir, "cli.go")
	noError(t, os.WriteFile(mistake, []byte(`package cli

import "io"

func Run(args []string, stdout, stderr io.Writer) int {
	io.WriteString(stdout, "{")
	panic("secret")
}
`), 0o666))
	overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{original: mistake}})
	noError(t, err)
	noError(t, os.WriteFile(filepath.Join(dir, "overlay.json"), overlay, 0o666))
	broken := filepath.Join(dir, "broken.exe")
	if output, err := exec.Command("go", "build", "-overlay", filepath.Join(dir, "overlay.json"), "-o", broken, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	var stdout, stderr bytes.Buffer
	command := exec.Command(broken, "analyze", ".")
	command.Stdout, command.Stderr = &stdout, &stderr
	if code := exitCode(t, command.Run()); code != 1 || stdout.String() != "{" || stderr.String() != startMessage+"Location: cli/cli.go:7\n" {
		t.Errorf("got %d, %q and %q", code, stdout.String(), stderr.String())
	}
}
