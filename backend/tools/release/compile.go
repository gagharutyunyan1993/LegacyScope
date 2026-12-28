package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// platform is an operating system and an architecture, with the names of Go.
type platform struct{ os, arch string }

var platforms = []platform{
	{"windows", "amd64"}, {"windows", "arm64"},
	{"linux", "amd64"}, {"linux", "arm64"},
	{"darwin", "amd64"}, {"darwin", "arm64"},
}

func (p platform) String() string { return p.os + "/" + p.arch }

// program returns the name of the program in the archive.
func (p platform) program() string {
	if p.os == "windows" {
		return "legacyscope.exe"
	}
	return "legacyscope"
}

// compiler returns a function that builds the program for one platform.
func compiler(backend string) func(ctx context.Context, p platform, output string) error {
	return func(ctx context.Context, p platform, output string) error {
		output, err := filepath.Abs(output)
		if err != nil {
			return err
		}
		_, err = runGo(ctx, backend, p, "build", "-trimpath", "-buildvcs=false", "-o", output, "./cmd/legacyscope")
		return err
	}
}

// goVersion returns the version of Go that compiles the programs.
func goVersion(ctx context.Context, backend string) (string, error) {
	output, err := runGo(ctx, backend, platforms[0], "env", "GOVERSION")
	return strings.TrimSpace(output), err
}

// goRoot returns the directory of the Go that compiles the programs.
func goRoot(ctx context.Context, backend string) (string, error) {
	output, err := runGo(ctx, backend, platforms[0], "env", "GOROOT")
	return strings.TrimSpace(output), err
}

func runGo(ctx context.Context, dir string, p platform, args ...string) (output string, err error) {
	command := exec.CommandContext(ctx, "go", args...)
	command.Dir = dir
	command.Env = environment(os.Environ(), p)
	command.WaitDelay = 5 * time.Second // for processes that Go has started
	data, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", fmt.Errorf("go %s: %w\n%s", args[0], err, data)
	}
	return string(data), nil
}

// environment returns the variables for the go command. All settings of Go are
// left out, because they could change the programs. Only the variables that
// name directories are kept.
func environment(environ []string, p platform) []string {
	directories := []string{"GOROOT", "GOPATH", "GOCACHE", "GOMODCACHE", "GOTMPDIR"}
	environ = slices.DeleteFunc(slices.Clone(environ), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		name = strings.ToUpper(name) // Windows ignores the case
		return (strings.HasPrefix(name, "GO") || strings.HasPrefix(name, "CGO_")) && !slices.Contains(directories, name)
	})
	return append(environ, "GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOOS="+p.os, "GOARCH="+p.arch)
}
