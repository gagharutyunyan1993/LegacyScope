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

// Some errors of the system contain the complete path of the file.
func TestReasonHasNoPath(t *testing.T) {
	root := writeProject(t, map[string]string{"a.rpgle": valid})
	for want, reason := range map[string]error{
		"no access":         &fs.PathError{Op: "read", Path: filepath.Join(root, "a.rpgle"), Err: errors.New("no access")},
		"not regular":       errors.New("not regular"),
		"permission denied": fs.ErrPermission,
	} {
		var got []Notice
		files := &fakeProject{project: open(t, root), failures: map[string]error{"a.rpgle": &scanner.ReadError{Path: "a.rpgle", Code: model.DiagnosticUnreadableFile, Err: reason}}}
		_, err := collect(files, registry(t), func(n Notice) { got = append(got, n) })
		noError(t, err)
		if !slices.Equal(got, []Notice{{model.DiagnosticUnreadableFile, "a.rpgle", want}}) {
			t.Errorf("got %+v, want %q", got, want)
		}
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
