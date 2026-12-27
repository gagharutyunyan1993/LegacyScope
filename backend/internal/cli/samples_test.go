package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

const (
	samplesDir  = "../../../samples/rpgle"
	expectedDir = "../../tests/fixtures/expected"
)

// runReal runs a command with the real analysis.
func runReal(args ...string) (code int, stdout, stderr string) {
	var out, err bytes.Buffer
	code = Run(args, &out, &err)
	return code, out.String(), err.String()
}

// withVersion replaces the version of the analyzer in a report. The expected
// reports were created with the fixed version 0.1.0.
func withVersion(text, from, to string) string {
	return strings.Replace(text, `"analyzerVersion": "`+from+`"`, `"analyzerVersion": "`+to+`"`, 1)
}

func TestOrderDemo(t *testing.T) {
	project := filepath.Join(samplesDir, "11-order-demo")
	for _, tt := range []struct {
		file string
		args []string
	}{
		{"analyze.json", []string{"analyze", project, "--name", "order-demo"}},
		{"impact.json", []string{"impact", project, "--name=order-demo", "--target", target}},
	} {
		expected, err := os.ReadFile(filepath.Join(expectedDir, "11-order-demo", tt.file))
		noError(t, err)
		want := withVersion(string(expected), "0.1.0", version.Application)
		if want == string(expected) && version.Application != "0.1.0" {
			t.Fatal("the version was not found")
		}
		if code, stdout, stderr := runReal(tt.args...); code != 0 || stdout != want || stderr != "" {
			t.Errorf("%s: got %d, %q and\n%s", tt.file, code, stderr, stdout)
		}
		output := filepath.Join(tempdir.New(t), tt.file)
		if code, stdout, stderr := runReal(append(tt.args, "--output", output)...); code != 0 || stdout != "" || stderr != "" {
			t.Errorf("%s: got %d, %q and %q", tt.file, code, stdout, stderr)
		}
		got, err := os.ReadFile(output)
		noError(t, err)
		if string(got) != want {
			t.Errorf("%s: got another file\n%s", tt.file, got)
		}
	}
}

// All reports of the samples have the hash that was calculated for the pipeline.
func TestAllReports(t *testing.T) {
	entries, err := os.ReadDir(samplesDir)
	noError(t, err)
	hash := sha256.New()
	analyses, impacts, rejected, notices, size := 0, 0, 0, 0, 0
	// add runs a command and reports whether it created a report.
	add := func(args ...string) (string, bool) {
		t.Helper()
		code, stdout, stderr := runReal(args...)
		lines := strings.SplitAfter(stderr, "\n")
		if code == 1 && stdout == "" && strings.HasPrefix(lines[len(lines)-2], "legacyscope: cannot analyze the impact: the target ") {
			return "", false
		}
		for _, line := range lines[:len(lines)-1] {
			if !strings.HasPrefix(line, "warning: ") {
				t.Errorf("%q: got the message %q", args, line)
			}
			notices++
		}
		if code != 0 || lines[len(lines)-1] != "" {
			t.Errorf("%q: got %d and %q", args, code, stderr)
		}
		text := withVersion(stdout, version.Application, "0.1.0")
		hash.Write([]byte(text))
		size += len(text)
		return stdout, true
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		project := filepath.Join(samplesDir, entry.Name())
		text, _ := add("analyze", project)
		analyses++
		var result model.AnalysisResult
		noError(t, json.Unmarshal([]byte(text), &result))
		var targets, missing []string
		for _, e := range result.Files {
			targets = append(targets, e.ID)
		}
		for _, e := range result.Programs {
			targets = append(targets, e.ID)
		}
		for _, e := range result.Procedures {
			targets = append(targets, e.ID)
		}
		for _, e := range result.Tables {
			targets = append(targets, e.ID)
			missing = append(missing, model.ColumnID(e.Schema, e.Name, "NOT_IN_THE_CODE"))
		}
		for _, e := range result.Columns {
			targets = append(targets, e.ID)
		}
		for _, id := range slices.Concat(targets, missing) {
			if _, ok := add("impact", project, "--target", id); ok {
				impacts++
			} else if rejected++; !strings.HasPrefix(id, "file:") && !slices.Contains(missing, id) {
				t.Errorf("%s: the target %s was rejected", project, id)
			}
		}
	}
	const wantHash = "bc81f4dd69fdd961a3ec113664eef9a628b27071323d2e1ba368975d881a1072"
	if got := fmt.Sprintf("%x", hash.Sum(nil)); analyses != 11 || impacts != 127 || rejected != 46 || size != 1_704_428 || notices != 9 || got != wantHash {
		t.Errorf("got %d analyses, %d impacts, %d rejected targets, %d notices, %d bytes and the hash %s", analyses, impacts, rejected, notices, size, got)
	}
}
