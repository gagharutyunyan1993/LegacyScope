package pipeline

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/scanner"
)

func TestNotices(t *testing.T) {
	root := writeProject(t, map[string]string{
		"a.rpgle": valid, "b.rpgle": "\xff", "c.rpgle": "a\x00", "d.cbl": "\xff", "e.txt": "\xff", "f/gone.rpgle": valid, "g.rpgle": "**FREE\ndcl-s x char(1;\n", "h.rpgle": "panic", "i.rpgle": "      /copy x\n", "j.rpgle": valid,
	})
	parse := func(file model.SourceFile, text string) model.ParsedUnit {
		if text == "panic" {
			panic(errSecret)
		}
		return rpgle.Parse(file, text)
	}
	remove := func([]string) { noError(t, os.Remove(filepath.Join(root, "f", "gone.rpgle"))) }
	r := testRegistry(t, parse)
	var notices []Notice
	files := &fakeProject{project: open(t, root), onListed: remove}
	sources, err := collect(files, r, func(n Notice) { notices = append(notices, n) })
	noError(t, err)

	place := regexp.MustCompile(`^pipeline/notice_test\.go:\d+$`)
	want := []Notice{
		{model.DiagnosticInvalidEncoding, "b.rpgle", "not valid UTF-8 text"},
		{model.DiagnosticInvalidEncoding, "c.rpgle", "contains a NUL byte"},
		{model.DiagnosticUnreadableFile, "f/gone.rpgle", ""}, // text of the system
		{model.DiagnosticParserFailure, "h.rpgle", ""},       // a line in this file
	}
	if len(notices) != len(want) {
		t.Fatalf("got %+v", notices)
	}
	if detail := notices[2].Detail; detail == "" || strings.Contains(detail, "gone") || strings.Contains(detail, filepath.Base(root)) {
		t.Errorf("got the reason %q", detail)
	}
	if !place.MatchString(notices[3].Detail) {
		t.Errorf("got the place %q", notices[3].Detail)
	}
	notices[2].Detail, notices[3].Detail = "", ""
	if !reflect.DeepEqual(notices, want) {
		t.Errorf("got %+v, want %+v", notices, want)
	}

	// The same without a callback.
	noError(t, os.WriteFile(filepath.Join(root, "f", "gone.rpgle"), []byte(valid), 0o666))
	silent, err := collect(&fakeProject{project: open(t, root), onListed: remove}, r, nil)
	noError(t, err)
	if !reflect.DeepEqual(silent, sources) {
		t.Errorf("got %+v without and %+v with a callback", silent, sources)
	}
}

// customError has a text that nobody knows.
type customError struct {
	text  string
	cause error
}

func (e customError) Error() string { return e.text }
func (e customError) Unwrap() error { return e.cause }

// ISSUE-058: errors can contain paths and more, at any depth. Only texts that
// are known to be harmless get into a notice.
func TestReasonOfReadErrors(t *testing.T) {
	const unknown = "unknown error"
	root := writeProject(t, map[string]string{"APP.rpgle": "secret source"})
	pathError := func(path string, err error) error { return &fs.PathError{Op: "open", Path: path, Err: err} }
	system := syscall.Errno(5) // the text depends on the system
	paths := []string{filepath.Join(root, "APP.rpgle"), `C:\Users\someone\APP.rpgle`, "/home/someone/APP.rpgle", `\\server\share\APP.rpgle`, `\\?\C:\private\APP.rpgle`, "file:///home/someone/APP.rpgle", "secret source"}
	for _, path := range paths {
		for name, tt := range map[string]struct {
			err  error
			want string
		}{
			"one":                    {pathError(path, fs.ErrPermission), "permission denied"},
			"two":                    {pathError("APP.rpgle", pathError(path, fs.ErrPermission)), "permission denied"},
			"three":                  {pathError("APP.rpgle", pathError(path, pathError(path, fs.ErrNotExist))), "file does not exist"},
			"text around":            {fmt.Errorf("cannot read %s: %w", path, pathError(path, fs.ErrPermission)), "permission denied"},
			"text between":           {pathError(path, fmt.Errorf("cannot read %s: %w", path, pathError(path, fs.ErrClosed))), "file already closed"},
			"system":                 {pathError(path, system), system.Error()},
			"system, deep":           {pathError(path, fmt.Errorf("%s: %w", path, &os.SyscallError{Syscall: path, Err: system})), system.Error()},
			"link error":             {&os.LinkError{Op: "link", Old: path, New: path, Err: system}, system.Error()},
			"custom error":           {customError{path, system}, system.Error()},
			"joined":                 {errors.Join(errors.New(path), pathError(path, fs.ErrPermission)), "permission denied"},
			"joined, first wins":     {errors.Join(pathError(path, fs.ErrNotExist), pathError(path, system)), "file does not exist"},
			"joined, inside":         {pathError(path, errors.Join(errors.New(path), fmt.Errorf("%s: %w", path, system), fs.ErrClosed)), system.Error()},
			"joined, all unknown":    {errors.Join(errors.New(path), customError{path, nil}), unknown},
			"unknown":                {errors.New("cannot open " + path), unknown},
			"unknown, inside":        {pathError("APP.rpgle", errors.New("cannot open "+path)), unknown},
			"reason only in a text":  {fmt.Errorf("%s: %v", path, fs.ErrPermission), unknown},
			"nothing":                {pathError(path, nil), unknown},
			"scanner":                {scanner.ErrNotRegular, "not a regular file, or reached through a link"},
			"scanner, inside":        {pathError(path, scanner.ErrNotRegular), "not a regular file, or reached through a link"},
			"uncomparable error":     {uncomparable{path}, unknown},
			"other errors of fs":     {pathError(path, fs.ErrInvalid), "invalid argument"},
			"other errors of fs (2)": {pathError(path, fs.ErrExist), "file already exists"},
		} {
			var got []Notice
			files := &fakeProject{project: open(t, root), failures: map[string]error{"APP.rpgle": &scanner.ReadError{Path: "APP.rpgle", Code: model.DiagnosticUnreadableFile, Err: tt.err}}}
			sources, err := collect(files, registry(t), func(n Notice) { got = append(got, n) })
			noError(t, err)
			if !slices.Equal(got, []Notice{{model.DiagnosticUnreadableFile, "APP.rpgle", tt.want}}) {
				t.Errorf("%s, %s: got %+v, want %q", name, path, got, tt.want)
			}
			if message := sources[0].Diagnostics[0].Message; message != "The file cannot be read." {
				t.Errorf("%s: the reason is in the diagnostic: %q", name, message)
			}
		}
	}
}

// uncomparable errors must not be compared with ==.
type uncomparable []string

func (u uncomparable) Error() string { return u[0] }

// Nothing of a source or of the location of the project gets into a notice.
func TestNoticesDoNotQuoteTheSource(t *testing.T) {
	root := writeProject(t, map[string]string{"a.rpgle": "secret\xff", "b.rpgle": "secret\x00", "c.rpgle": "\xffsecret\x00"})
	var got []Notice
	result, err := Analyze(root, Options{OnNotice: func(n Notice) { got = append(got, n) }})
	noError(t, err)
	want := []Notice{
		{model.DiagnosticInvalidEncoding, "a.rpgle", "not valid UTF-8 text"},
		{model.DiagnosticInvalidEncoding, "b.rpgle", "contains a NUL byte"},
		{model.DiagnosticInvalidEncoding, "c.rpgle", "not valid UTF-8 text"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
	text := write(t, result)
	for _, private := range []string{"secret", filepath.Base(root)} {
		if strings.Contains(text, private) {
			t.Errorf("%q is in the report", private)
		}
	}
	// The report has one text for both reasons.
	if d := result.Diagnostics; len(d) != 3 || d[0].Message != d[1].Message {
		t.Errorf("got the diagnostics %+v", d)
	}
}

// The real messages of the system are kept.
func TestReasonOfTheSystem(t *testing.T) {
	root := writeProject(t, map[string]string{"dir/APP.rpgle": valid})
	name := filepath.Join(root, "dir", "APP.rpgle")
	files := &fakeProject{project: open(t, root), onListed: func([]string) { noError(t, os.Remove(name)) }}
	_, missing := os.Lstat(name + "x")
	want := missing.(*fs.PathError).Err.Error()
	var got []string
	_, err := collect(files, registry(t), func(n Notice) { got = append(got, n.Detail) })
	noError(t, err)
	if !slices.Equal(got, []string{want}) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Files are processed in order, and the callback is called in between.
func TestNoticesAreSynchronous(t *testing.T) {
	var events []string
	r := testRegistry(t, func(file model.SourceFile, text string) model.ParsedUnit {
		events = append(events, "parse "+file.Path)
		if file.Path != "c.rpgle" {
			panic("x")
		}
		return rpgle.Parse(file, text)
	})
	files := &fakeProject{project: open(t, writeProject(t, map[string]string{"a.rpgle": "", "b.rpgle": "\xff", "c.rpgle": "", "d.rpgle": ""}))}
	_, err := collect(files, r, func(n Notice) {
		if files.closed != 0 {
			t.Error("the project was closed before the notice")
		}
		events = append(events, "notice "+n.Path)
	})
	noError(t, err)
	if want := []string{"parse a.rpgle", "notice a.rpgle", "notice b.rpgle", "parse c.rpgle", "parse d.rpgle", "notice d.rpgle"}; !slices.Equal(events, want) {
		t.Errorf("got %q, want %q", events, want)
	}
}

// There is no notice about a problem that has no diagnostic.
func TestNoNoticeAboutFatalErrors(t *testing.T) {
	for _, failure := range []error{scanner.ErrInvalidPath, &scanner.ReadError{Code: "NO_SUCH_CODE", Err: errSecret}} {
		files := &fakeProject{project: open(t, writeProject(t, map[string]string{"a.rpgle": valid})), failures: map[string]error{"a.rpgle": failure}}
		if _, err := collect(files, registry(t), func(n Notice) { t.Errorf("got %+v", n) }); err == nil {
			t.Error("no error")
		}
	}
}

func TestPanicOfTheCallbackIsVisible(t *testing.T) {
	for name, content := range map[string]string{"encoding": "\xff", "parser": ""} {
		files := &fakeProject{project: open(t, writeProject(t, map[string]string{"a.rpgle": content}))}
		func() {
			defer func() {
				if got := recover(); got != "mistake" || files.closed != 1 {
					t.Errorf("%s: got the panic %v, closed %d times", name, got, files.closed)
				}
			}()
			_, _ = collect(files, testRegistry(t, func(model.SourceFile, string) model.ParsedUnit { panic("x") }), func(Notice) { panic("mistake") })
			t.Errorf("%s: no panic", name)
		}()
	}
}

type recursive struct{ next *recursive }

func (r *recursive) depth(n int) int {
	if n == 0 {
		return r.next.next.depth(0) // nil pointer
	}
	return r.depth(n - 1)
}

// The place is in the code of LegacyScope, never in the standard library, and
// nothing else gets into the notice.
func TestPlaceOfTheFailure(t *testing.T) {
	const secret = "secret source"
	for name, tt := range map[string]struct {
		fail func(text string)
		want string
	}{
		"here":                {func(text string) { panic(text) }, `^pipeline/notice_test\.go:\d+$`},
		"error":               {func(text string) { panic(errors.New(text)) }, `^pipeline/notice_test\.go:\d+$`},
		"nil":                 {func(string) { panic(nil) }, `^pipeline/notice_test\.go:\d+$`},
		"runtime":             {func(text string) { _ = text[len(text)+len(os.Args):] }, `^pipeline/notice_test\.go:\d+$`},
		"deep":                {func(string) { new(recursive).depth(1000) }, `^pipeline/notice_test\.go:\d+$`},
		"standard library":    {func(text string) { _ = strings.Repeat(text, -len(os.Args)) }, `^pipeline/notice_test\.go:\d+$`},
		"callback of library": {func(text string) { strings.Map(func(rune) rune { panic(text) }, text) }, `^pipeline/notice_test\.go:\d+$`},
		"other package":       {func(string) { (*graph.Graph)(nil).NodeCount() }, `^graph/[a-z]+\.go:\d+$`},
	} {
		t.Run(name, func(t *testing.T) {
			var got []Notice
			_, err := collectSources(writeProject(t, map[string]string{"a.rpgle": secret}), testRegistry(t, func(_ model.SourceFile, text string) model.ParsedUnit {
				tt.fail(text)
				return model.ParsedUnit{}
			}), func(n Notice) { got = append(got, n) })
			noError(t, err)
			if len(got) != 1 || !regexp.MustCompile(tt.want).MatchString(got[0].Detail) {
				t.Errorf("got %+v, want %s", got, tt.want)
			}
		})
	}
}

func TestLineOfTheFailure(t *testing.T) {
	line := 0
	for name, fail := range map[string]func(unit *model.ParsedUnit) string{
		"panic":       func(*model.ParsedUnit) string { _, _, line, _ = runtime.Caller(0); panic("x") },
		"nil pointer": func(unit *model.ParsedUnit) string { _, _, line, _ = runtime.Caller(0); return unit.Path },
	} {
		_, place := parseSafely(func(model.SourceFile, string) model.ParsedUnit { return model.ParsedUnit{Path: fail(nil)} }, model.SourceFile{}, "")
		if want := fmt.Sprintf("pipeline/notice_test.go:%d", line); place != want {
			t.Errorf("%s: got %q, want %q", name, place, want)
		}
	}
}

// Without any code of a parser, there is no place.
func TestUnknownPlace(t *testing.T) {
	if unit, place := parseSafely(nil, model.SourceFile{}, ""); unit != nil || place != "" {
		t.Errorf("got %v, %q", unit, place)
	}
}
