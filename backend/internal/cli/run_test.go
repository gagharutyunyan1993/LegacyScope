package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/pipeline"
	"legacyscope/internal/report"
)

func noError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// call is everything that a command gave to the other components.
type call struct {
	root, name, target, version string
	output, projectRoot         string
	mode                        report.WriteMode
}

const missing = "(nil)"

// fake returns operations that write down their arguments. The analysis sends
// the notices; both operations can fail.
func fake(got *call, notices []pipeline.Notice, analyzeErr, writeErr error) operations {
	text := func(p *string) string {
		if p == nil {
			return missing
		}
		return *p
	}
	result := model.NewAnalysisResult("1.0", "fake")
	return operations{
		analyze: func(root string, options pipeline.Options) (*model.AnalysisResult, error) {
			got.root, got.name, got.target, got.version = root, text(options.ProjectName), text(options.Target), options.AnalyzerVersion
			for _, n := range notices {
				options.OnNotice(n)
			}
			if analyzeErr != nil {
				return nil, analyzeErr
			}
			return &result, nil
		},
		writeFile: func(outputPath, projectRoot string, r *model.AnalysisResult, mode report.WriteMode) error {
			if r != &result {
				return errors.New("got another result")
			}
			got.output, got.projectRoot, got.mode = outputPath, projectRoot, mode
			return writeErr
		},
	}
}

func fakeReport(t testing.TB) string {
	t.Helper()
	var b bytes.Buffer
	result := model.NewAnalysisResult("1.0", "fake")
	noError(t, report.Write(&b, &result))
	return b.String()
}

func TestArgumentsReachTheComponents(t *testing.T) {
	const both = report.Overwrite
	for _, tt := range []struct {
		args []string
		want call
	}{
		{[]string{"analyze", "./project"}, call{root: "./project", name: missing, target: missing}},
		{[]string{"analyze", "./project", "--name", "demo", "--output", "r.json"}, call{root: "./project", name: "demo", target: missing, output: "r.json", projectRoot: "./project"}},
		{[]string{"analyze", "--name", "demo", "./project"}, call{root: "./project", name: "demo", target: missing}},
		{[]string{"analyze", "--name=demo=1", "./project"}, call{root: "./project", name: "demo=1", target: missing}},
		{[]string{"analyze", "--name", "demo", "--", "-project"}, call{root: "-project", name: "demo", target: missing}},
		{[]string{"analyze", "--", "--help"}, call{root: "--help", name: missing, target: missing}},
		{[]string{"analyze", "./project", "--name=--demo"}, call{root: "./project", name: "--demo", target: missing}},
		// Spaces are valid in paths and are not trimmed.
		{[]string{"analyze", " "}, call{root: " ", name: missing, target: missing}},
		{[]string{"analyze", "Проект 1", "--name", " Склад ", "--output=été .json"}, call{root: "Проект 1", name: " Склад ", target: missing, output: "été .json", projectRoot: "Проект 1"}},
		{[]string{"analyze", "a/../b/", "--output", "./x/../y.json", "--overwrite"}, call{root: "a/../b/", name: missing, target: missing, output: "./x/../y.json", projectRoot: "a/../b/", mode: both}},
		{[]string{"impact", "./project", "--target", target}, call{root: "./project", name: missing, target: target}},
		{[]string{"impact", "--overwrite", "--output", "i.json", "--target", " x", "p", "--name", "n"}, call{root: "p", name: "n", target: " x", output: "i.json", projectRoot: "p", mode: both}},
	} {
		var got call
		var stdout, stderr bytes.Buffer
		code := run(tt.args, &stdout, &stderr, fake(&got, nil, nil, nil))
		if code != 0 || stderr.Len() != 0 || got != tt.want {
			t.Errorf("%q: got %d, %q and %+v, want %+v", tt.args, code, stderr.String(), got, tt.want)
		}
		want := fakeReport(t)
		if tt.want.output != "" {
			want = ""
		}
		if stdout.String() != want {
			t.Errorf("%q: got the output %q", tt.args, stdout.String())
		}
	}
}

func TestNotices(t *testing.T) {
	notices := []pipeline.Notice{
		{Code: model.DiagnosticInvalidEncoding, Path: "BADCHARS.rpgle", Detail: "not valid UTF-8 text"},
		{Code: model.DiagnosticParserFailure, Path: "src/PAYMENT.rpgle", Detail: "rpgle/parser.go:142"},
		{Code: model.DiagnosticParserFailure, Path: "src/PAYMENT.rpgle"},
		{Code: model.DiagnosticUnreadableFile, Path: "Склад/注文 1.rpgle", Detail: "Отказано в доступе."},
		{Code: model.DiagnosticUnreadableFile, Path: "a\nwarning: b\x1b[31m.rpgle", Detail: "x\r\ny\u2028z"},
		{Code: model.DiagnosticUnreadableFile, Path: `a\nb.rpgle`, Detail: `C:\x`}, // a name on Linux
	}
	const want = `warning: BADCHARS.rpgle: INVALID_ENCODING: not valid UTF-8 text
warning: src/PAYMENT.rpgle: PARSER_FAILURE: rpgle/parser.go:142
warning: src/PAYMENT.rpgle: PARSER_FAILURE
warning: Склад/注文 1.rpgle: UNREADABLE_FILE: Отказано в доступе.
warning: a\nwarning: b\x1b[31m.rpgle: UNREADABLE_FILE: x\r\ny\u2028z
warning: a\\nb.rpgle: UNREADABLE_FILE: C:\x
`
	for _, tt := range []struct {
		args       []string
		err        error
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{[]string{"analyze", "."}, nil, 0, fakeReport(t), want},
		{[]string{"impact", ".", "--target=x", "--output=y"}, nil, 0, "", want},
		{[]string{"analyze", "."}, errors.New("too late"), 1, "", want + "legacyscope: too late\n"},
	} {
		var got call
		var stdout, stderr bytes.Buffer
		if code := run(tt.args, &stdout, &stderr, fake(&got, notices, tt.err, nil)); code != tt.wantCode {
			t.Errorf("%q: got the exit code %d", tt.args, code)
		}
		if stdout.String() != tt.wantStdout || stderr.String() != tt.wantStderr {
			t.Errorf("%q: got %q and\n%s", tt.args, stdout.String(), stderr.String())
		}
	}
}

func TestErrorsOfComponents(t *testing.T) {
	const exists = "legacyscope: report file \"r.json\" already exists.\n"
	reportFile := func(err error) error { return fmt.Errorf("report file %q: %w", "r.json", err) }
	busy := errors.New("busy")
	for name, tt := range map[string]struct {
		overwrite            bool
		analyzeErr, writeErr error
		wantCode             int
		want                 string
	}{
		"analysis":                             {false, errors.New("cannot read the project"), nil, 1, "legacyscope: cannot read the project\n"},
		"several reasons":                      {false, errors.Join(errors.New("one\x1b"), errors.New("two")), nil, 1, `legacyscope: one\x1b; two` + "\n"},
		"no hint for an error of the analysis": {false, fs.ErrExist, nil, 1, "legacyscope: file already exists\n"},
		"report":                               {false, nil, reportFile(errors.New("it is read-only")), 1, "legacyscope: report file \"r.json\": it is read-only\n"},
		"existing":                             {false, nil, reportFile(report.ErrWouldOverwrite), 1, exists + "Use --overwrite to replace it.\n"},
		"existing, not cleaned up":             {false, nil, reportFile(errors.Join(report.ErrWouldOverwrite, busy)), 1, "legacyscope: report file \"r.json\": it would be replaced: file already exists; busy\nUse --overwrite to replace it.\n"},
		"appeared at the end":                  {false, nil, reportFile(fs.ErrExist), 1, exists + "Check the destination and try again.\n"},
		"appeared at the end, not cleaned up":  {false, nil, reportFile(errors.Join(fs.ErrExist, busy)), 1, "legacyscope: report file \"r.json\": file already exists; busy\nCheck the destination and try again.\n"},
		"appeared at the end, replaced":        {true, nil, reportFile(&os.LinkError{Op: "rename", Old: "a", New: "b", Err: fs.ErrExist}), 1, "legacyscope: report file \"r.json\": rename a b: file already exists\n"},
		"temporary file left":                  {false, nil, reportFile(fmt.Errorf("%w: %w", report.ErrTemporaryFileLeft, busy)), 0, "warning: report file \"r.json\": the report is complete, but its temporary file was not removed: busy\n"},
		"temporary file, exists?":              {false, nil, reportFile(fmt.Errorf("%w: %w", report.ErrTemporaryFileLeft, fs.ErrExist)), 0, "warning: report file \"r.json\": the report is complete, but its temporary file was not removed: file already exists\n"},
	} {
		t.Run(name, func(t *testing.T) {
			args := []string{"analyze", ".", "--output", "r.json"}
			if tt.overwrite {
				args = append(args, "--overwrite")
			}
			calls := 0
			o := fake(new(call), nil, tt.analyzeErr, tt.writeErr)
			writeFile := o.writeFile
			o.writeFile = func(outputPath, projectRoot string, r *model.AnalysisResult, mode report.WriteMode) error {
				calls++
				return writeFile(outputPath, projectRoot, r, mode)
			}
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr, o); code != tt.wantCode || stdout.Len() != 0 || stderr.String() != tt.want {
				t.Errorf("got %d, %q and %q, want %q", code, stdout.String(), stderr.String(), tt.want)
			}
			if tt.analyzeErr == nil && calls != 1 || tt.analyzeErr != nil && calls != 0 {
				t.Errorf("the report was written %d times", calls)
			}
		})
	}
}

// limitedWriter fails when it has got the given number of bytes.
type limitedWriter struct {
	got   []byte
	limit int
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	n := min(len(p), w.limit-len(w.got))
	w.got = append(w.got, p[:n]...)
	if n < len(p) {
		return n, errors.New("disk full")
	}
	return n, nil
}

func TestErrorsOfStandardOutput(t *testing.T) {
	want := fakeReport(t)
	for _, limit := range []int{0, 1, len(want) - 1} {
		stdout := &limitedWriter{limit: limit}
		var stderr bytes.Buffer
		code := run([]string{"analyze", "."}, stdout, &stderr, fake(new(call), nil, nil, nil))
		if code != 1 || string(stdout.got) != want[:limit] || stderr.String() != "legacyscope: write report: disk full\n" {
			t.Errorf("%d bytes: got %d, %q and %q", limit, code, stdout.got, stderr.String())
		}
	}
	for _, args := range [][]string{nil, {"--help"}, {"--version"}, {"analyze", "--help"}, {"impact", "-h"}} {
		var stderr bytes.Buffer
		code := run(args, &limitedWriter{limit: 3}, &stderr, operations{})
		if code != 1 || stderr.String() != "legacyscope: write standard output: disk full\n" {
			t.Errorf("%q: got %d and %q", args, code, stderr.String())
		}
	}
}

// Nothing can be said about it, but the report is still complete.
func TestErrorOfStandardError(t *testing.T) {
	var stdout strings.Builder
	notices := []pipeline.Notice{{Code: model.DiagnosticInvalidEncoding, Path: "a"}}
	if code := run([]string{"analyze", "."}, &stdout, &limitedWriter{}, fake(new(call), notices, nil, nil)); code != 0 || stdout.String() != fakeReport(t) {
		t.Errorf("got %d and %q", code, stdout.String())
	}
	if code := run([]string{"analyze"}, io.Discard, &limitedWriter{}, operations{}); code != 2 {
		t.Errorf("got %d", code)
	}
}

// Only the program itself catches a panic, so mistakes stay visible in tests
// and for other callers.
func TestPanicLeavesRun(t *testing.T) {
	for _, o := range []operations{
		{analyze: func(string, pipeline.Options) (*model.AnalysisResult, error) { panic("mistake") }},
		{analyze: fake(new(call), nil, nil, nil).analyze, writeFile: func(string, string, *model.AnalysisResult, report.WriteMode) error { panic("mistake") }},
	} {
		func() {
			var stdout, stderr bytes.Buffer
			defer func() {
				if r := recover(); r != "mistake" || stdout.Len()+stderr.Len() != 0 {
					t.Errorf("got %v, %q and %q", r, stdout.String(), stderr.String())
				}
			}()
			run([]string{"analyze", ".", "--output", "x"}, &stdout, &stderr, o)
		}()
	}
}
