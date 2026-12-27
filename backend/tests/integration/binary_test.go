//go:build integration

package integration

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestMain makes all tests run the compiled program, and adds large projects.
// The variable LEGACYSCOPE_BINARY can name an existing program, for computers
// without Go.
func TestMain(m *testing.M) { os.Exit(testMain(m)) }

func testMain(m *testing.M) int {
	massSizes = append(massSizes, 100, 1000)
	settlementSizes = append(settlementSizes, 1000)

	binary := os.Getenv("LEGACYSCOPE_BINARY")
	if binary == "" {
		dir, err := os.MkdirTemp("", "legacyscope-binary-")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer os.RemoveAll(dir)
		binary = filepath.Join(dir, "legacyscope.exe")
		if output, err := exec.Command("go", "build", "-o", binary, "../../cmd/legacyscope").CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "cannot build the program: %v\n%s", err, output)
			return 1
		}
	}
	execute = func(args ...string) (int, string, string, error) {
		var stdout, stderr bytes.Buffer
		command := exec.Command(binary, args...)
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = nil
		} else if err != nil {
			return 0, "", "", err
		}
		return command.ProcessState.ExitCode(), stdout.String(), stderr.String(), nil
	}
	return m.Run()
}
