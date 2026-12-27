package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"legacyscope/internal/model"
)

const orderDemoDir = "../../tests/fixtures/expected/11-order-demo"

func write(t testing.TB, result model.AnalysisResult) string {
	t.Helper()
	var b bytes.Buffer
	if err := Write(&b, &result); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func read(t testing.TB, text string) model.AnalysisResult {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	var result model.AnalysisResult
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		t.Fatalf("got %v after the report, want EOF", err)
	}
	return result
}

func golden(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(orderDemoDir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// check compares the report with the reference and reads it back.
func check(t testing.TB, result model.AnalysisResult) string {
	t.Helper()
	got := write(t, result)
	if want := referenceReport(result); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if decoded, want := read(t, got), normalized(result); !reflect.DeepEqual(decoded, want) {
		t.Fatalf("got %+v after reading, want %+v", decoded, want)
	}
	return got
}

func TestEmptyReport(t *testing.T) {
	want := `{
  "schemaVersion": "1.0",
  "analyzerVersion": "0.1.0-dev",
  "project": {
    "name": null
  },
  "files": [],
  "programs": [],
  "procedures": [],
  "variables": [],
  "tables": [],
  "columns": [],
  "dependencies": [],
  "diagnostics": [],
  "impact": null
}
`
	if got := check(t, model.NewAnalysisResult("1.0", "0.1.0-dev")); got != want {
		t.Errorf("got\n%s", got)
	}
	// Missing lists are written like empty ones.
	if got := check(t, model.AnalysisResult{SchemaVersion: "1.0", AnalyzerVersion: "0.1.0-dev"}); got != want {
		t.Errorf("without lists: got\n%s", got)
	}
}

func TestReportWithAllFields(t *testing.T) {
	n := 0
	got := check(t, complete(func() string { n++; return fmt.Sprintf("text %d", n) }))
	if strings.Contains(got, "null") || strings.Contains(got, "[]") {
		t.Errorf("a value is missing:\n%s", got)
	}
}

func TestEmptyImpact(t *testing.T) {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	result.Impact = &model.ImpactResult{Target: "table:T"}
	if got := check(t, result); !strings.HasSuffix(got, "  \"impact\": {\n    \"target\": \"table:T\",\n    \"complete\": false,\n    \"items\": []\n  }\n}\n") {
		t.Errorf("without items: got\n%s", got)
	}
	result.Impact.Items = []model.ImpactItem{{EntityID: "program:A"}}
	if got := check(t, result); !strings.Contains(got, "        \"distance\": 0,\n        \"path\": []\n") {
		t.Errorf("without path: got\n%s", got)
	}
}

func TestGoldenReports(t *testing.T) {
	for _, name := range []string{"analyze.json", "impact.json"} {
		want := golden(t, name)
		if got := check(t, read(t, want)); got != want {
			t.Errorf("%s: got\n%s", name, got)
		}
	}
}

func nameOf(name string) model.AnalysisResult {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	result.Project.Name = &name
	return result
}

func TestEscaping(t *testing.T) {
	tests := map[string]string{
		`"`: `\"`, `\`: `\\`, "\b": `\b`, "\t": `\t`, "\n": `\n`, "\f": `\f`, "\r": `\r`, "\x00": `\u0000`, "\v": `\u000b`, "\x1b": `\u001b`, "\x1f": `\u001f`,
		"\u2028": "\u2028", `\u2028`: `\\u2028`, `\\u2028`: `\\\\u2028`, "\\\u2028": "\\\\\u2028", "\u2029": "\u2029", `\u2029`: `\\u2029`,
	}
	for _, unchanged := range []string{"", "<", ">", "&", "/", "'", "\x7f", "\u0080", "\u0085", "\u00a0", "\ufeff", "\ufffd", "\uffff", "\U0010ffff", "Привет", "Հայաստան", "日本語", "😀", "e\u0301"} {
		tests[unchanged] = unchanged
	}
	for text, want := range tests {
		if got := check(t, nameOf(text)); !strings.Contains(got, "\n    \"name\": \""+want+"\"\n") {
			t.Errorf("%q: got\n%s", text, got)
		}
	}
	for c := range 0x20 {
		check(t, nameOf("a"+string(rune(c))+"b"))
	}
}

// A replacement of \u2028 in the finished report would damage texts with a
// backslash before it.
func TestSeparatorsAfterBackslashes(t *testing.T) {
	for n := range 101 {
		for _, end := range []string{"\u2028", "u2028", "\u2029", "u2029"} {
			got := check(t, nameOf(strings.Repeat(`\`, n)+end))
			if want := `"` + strings.Repeat(`\`, 2*n) + end + `"`; !strings.Contains(got, want) {
				t.Errorf("%d backslashes before %q: got\n%s", n, end, got)
			}
		}
	}
}

// Every text of the report is checked: JSON would replace invalid UTF-8.
func TestInvalidUTF8(t *testing.T) {
	texts := 0
	complete(func() string { texts++; return "" })
	if texts < 40 {
		t.Fatalf("the report has only %d texts", texts)
	}
	for position := range texts {
		for _, invalid := range []string{"\xff", "a\xc3", "\xed\xa0\x80", "\xc0\x80"} {
			n := 0
			result := complete(func() string {
				if n++; n-1 == position {
					return invalid
				}
				return "text"
			})
			var b bytes.Buffer
			if err := Write(&b, &result); err == nil {
				t.Errorf("text %d: %q was accepted:\n%s", position, invalid, b.String())
			}
		}
	}
	result := complete(func() string { return "text" })
	result.Impact.Items[0].Path[0] = "\xff"
	if err := Write(io.Discard, &result); err == nil || !strings.Contains(err.Error(), "/impact/items/0/path/0") {
		t.Errorf("the error does not name the place: %v", err)
	}
}

func TestMissingArguments(t *testing.T) {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	if err := Write(nil, &result); err == nil {
		t.Error("a missing writer was accepted")
	}
	var b bytes.Buffer
	if err := Write(&b, nil); err == nil || b.Len() > 0 {
		t.Errorf("a missing result was accepted, %d bytes were written", b.Len())
	}
}

var errDiskFull = errors.New("disk full")

// faultyWriter accepts limit bytes. The call that exceeds the limit returns the
// error and the count that the function makes of the number of accepted bytes.
type faultyWriter struct {
	limit int
	count func(accepted int) int
	err   error

	accepted bytes.Buffer
	calls    int
	failures int
	closed   bool
}

func (w *faultyWriter) Write(p []byte) (int, error) {
	w.calls++
	free := w.limit - w.accepted.Len()
	if len(p) <= free {
		return w.accepted.Write(p)
	}
	if w.failures++; w.failures > 10 {
		panic("the report does not stop writing")
	}
	w.accepted.Write(p[:free])
	return w.count(free), w.err
}

func (w *faultyWriter) Close() error {
	w.closed = true
	return nil
}

func honest(accepted int) int { return accepted }
func nothing(int) int         { return 0 }
func tooMuch(int) int         { return 1 << 30 }
func negative(int) int        { return -1 }

// bigResult is larger than all buffers. After more than half of the report,
// one text alone is larger than them.
func bigResult() model.AnalysisResult {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	result.Dependencies = make([]model.Dependency, 2000)
	result.Impact = &model.ImpactResult{Target: strings.Repeat("x", 300_000)}
	return result
}

func TestWriters(t *testing.T) {
	results := map[string]model.AnalysisResult{"small": model.NewAnalysisResult("1.0", "0.1.0"), "big": bigResult()}
	for size, result := range results {
		want := referenceReport(result)
		if err := Write(io.Discard, &result); err != nil {
			t.Errorf("%s: %v", size, err)
		}
		healthy := &faultyWriter{limit: len(want)}
		if err := Write(healthy, &result); err != nil || healthy.accepted.String() != want || healthy.closed {
			t.Errorf("%s: got %v, %d bytes, closed %t", size, err, healthy.accepted.Len(), healthy.closed)
		}
		if most := len(want)/bufferSize + 1; healthy.calls > most {
			t.Errorf("%s: %d calls, want at most %d", size, healthy.calls, most)
		}
		for name, tt := range map[string]struct {
			count     func(int) int
			err, want error
		}{
			"error":               {honest, errDiskFull, errDiskFull},
			"error without count": {nothing, errDiskFull, errDiskFull},
			"error with too much": {tooMuch, errDiskFull, errDiskFull},
			"part":                {honest, nil, io.ErrShortWrite},
			"nothing":             {nothing, nil, io.ErrShortWrite},
			"too much":            {tooMuch, nil, io.ErrShortWrite},
			"negative":            {negative, nil, io.ErrShortWrite},
		} {
			for _, limit := range []int{0, 1, 100, len(want) / 2, len(want) * 9 / 10, len(want) - 1} {
				w := &faultyWriter{limit: limit, count: tt.count, err: tt.err}
				if err := Write(w, &result); !errors.Is(err, tt.want) {
					t.Errorf("%s, %s after %d bytes: got %v, want %v", size, name, limit, err, tt.want)
				}
				if w.failures != 1 || w.closed || !strings.HasPrefix(want, w.accepted.String()) {
					t.Errorf("%s, %s after %d bytes: %d calls after the failure, closed %t", size, name, limit, w.failures-1, w.closed)
				}
			}
		}
	}
}

func TestReportIsDeterministic(t *testing.T) {
	missing := complete(func() string { return "text" })
	missing.Files, missing.Impact.Items[0].Path = nil, nil
	for name, result := range map[string]model.AnalysisResult{"golden": read(t, golden(t, "impact.json")), "missing lists": missing, "big": bigResult()} {
		want := write(t, result)
		before := deepCopy(result, true)
		for range 100 {
			if write(t, result) != want {
				t.Fatalf("%s: two reports of one result differ", name)
			}
		}
		if write(t, normalized(result)) != want {
			t.Errorf("%s: the report depends on addresses", name)
		}
		if !reflect.DeepEqual(result, before) {
			t.Errorf("%s: the result was changed", name)
		}
	}
}

// The order is the work of the resolver and the impact analysis.
func TestOrderIsKept(t *testing.T) {
	result := complete(func() string { return "text" })
	result.Dependencies = []model.Dependency{{ID: "dep:9"}, {ID: "dep:10"}, {ID: "dep:1"}, {ID: "dep:9"}}
	result.Diagnostics = []model.Diagnostic{{ID: "diag:2"}, {ID: "diag:1"}}
	result.Programs = []model.Program{{ID: "program:Z"}, {ID: "program:A"}}
	result.Impact.Items = []model.ImpactItem{{EntityID: "b", Distance: 7, Path: []string{"dep:3", "dep:2"}}, {EntityID: "a", Distance: 1}}
	check(t, result)
}

func TestConcurrentReports(t *testing.T) {
	result := read(t, golden(t, "impact.json"))
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 50 {
				var b bytes.Buffer
				if err := Write(&b, &result); err != nil || b.String() != golden(t, "impact.json") {
					t.Error("got a different report")
				}
			}
		})
	}
	group.Wait()
}
