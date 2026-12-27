package pipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
	"legacyscope/internal/scanner"
	"legacyscope/internal/tempdir"
)

func noError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func registry(t testing.TB) *parser.Registry {
	t.Helper()
	r, err := parser.NewRegistry(languages()...)
	noError(t, err)
	return r
}

// writeProject creates a project with the files and returns its directory.
func writeProject(t testing.TB, files map[string]string) string {
	t.Helper()
	root := tempdir.New(t)
	for name, text := range files {
		name = filepath.Join(root, filepath.FromSlash(name))
		noError(t, os.MkdirAll(filepath.Dir(name), 0o777))
		noError(t, os.WriteFile(name, []byte(text), 0o666))
	}
	return root
}

// describe returns the status of each source, the codes of the problems before
// the parser, whether there is a hash and the number of declarations.
func describe(t testing.TB, sources []resolver.Source) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, s := range sources {
		text := string(s.File.Language) + " " + string(s.File.Status)
		for _, d := range s.Diagnostics {
			text += " " + string(d.Code)
			if d.FileID != s.File.ID || d.Location != nil || d.ID != "" {
				t.Errorf("%s: unexpected diagnostic %+v", s.File.Path, d)
			}
		}
		if s.File.SHA256 != nil {
			text += " hash"
		}
		if s.Unit != nil {
			text += " " + strings.Repeat("x", len(s.Unit.Declarations))
		}
		if s.File.ID != model.FileID(s.File.Path) || s.File.Role != nil {
			t.Errorf("unexpected file %+v", s.File)
		}
		got[s.File.Path] = text
	}
	if len(got) != len(sources) || !slices.IsSortedFunc(sources, func(a, b resolver.Source) int { return strings.Compare(a.File.Path, b.File.Path) }) {
		t.Errorf("%d sources are not sorted or not unique", len(sources))
	}
	return got
}

func check(t testing.TB, sources []resolver.Source, want map[string]string) {
	t.Helper()
	if got := describe(t, sources); !maps.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if _, err := resolver.Resolve(sources, resolver.DefaultConfig()); err != nil {
		t.Errorf("the resolver does not accept the sources: %v", err)
	}
}

const (
	valid  = "**FREE\ndcl-s x char(1);\ndcl-s y char(1);\n"
	parsed = "RPGLE PARSED hash xx" // the description of valid
)

func TestRegisteredLanguages(t *testing.T) {
	r := registry(t)
	hasParser := map[model.Language]bool{model.LanguageRPGLE: true}
	languages := map[string]model.Language{
		".rpgle": model.LanguageRPGLE, ".sqlrpgle": model.LanguageRPGLE, ".rpgleinc": model.LanguageRPGLE, ".rpg": model.LanguageRPG,
		".cbl": model.LanguageCOBOL, ".cob": model.LanguageCOBOL, ".cblle": model.LanguageCOBOL, ".sqlcblle": model.LanguageCOBOL,
		".clp": model.LanguageCL, ".clle": model.LanguageCL, ".pf": model.LanguageDDS, ".lf": model.LanguageDDS, ".dspf": model.LanguageDDS, ".prtf": model.LanguageDDS, ".sql": model.LanguageSQL,
		".bak": "", ".md": "", ".json": "", ".txt": "", ".": "", "": "", ".rpgl": "", ".sqlrpg": "", ".cpy": "", ".c": "", ".sqlclle": "",
	}
	for extension, want := range languages {
		for _, name := range []string{"ORDER" + extension, "ORDER" + strings.ToUpper(extension), "src.v2/order.PGM" + extension} {
			if name == "src.v2/order.PGM" {
				continue
			}
			got, parse := r.Lookup(name)
			if got != want || (parse != nil) != hasParser[want] {
				t.Errorf("%s: got %q and parser %t, want %q", name, got, parse != nil, want)
			}
		}
	}
}

func TestCollectSources(t *testing.T) {
	for name, tt := range map[string]struct{ files, want map[string]string }{
		"empty project":              {nil, map[string]string{}},
		"only unknown extensions":    {map[string]string{"README.md": "x", "report.json": "{}", "ORDER": valid, "ORDER.": valid, "ORDER.rpgle.bak": valid}, map[string]string{}},
		"only hidden files":          {map[string]string{".git/a.rpgle": valid, ".rpgle": valid}, map[string]string{}},
		"only COBOL":                 {map[string]string{"a.cbl": "x", "dir/b.SQLCBLLE": "y"}, map[string]string{"a.cbl": skipped("COBOL"), "dir/b.SQLCBLLE": skipped("COBOL")}},
		"upper and lower case":       {map[string]string{"A.RPGLE": valid, "b.RpGlE": valid, "C.SqlRpgle": valid, "d.RPGLEINC": valid, "E.Pf": ""}, map[string]string{"A.RPGLE": parsed, "b.RpGlE": parsed, "C.SqlRpgle": parsed, "d.RPGLEINC": parsed, "E.Pf": skipped("DDS")}},
		"several dots":               {map[string]string{"order.pgm.rpgle": valid, "src.v2/a.cbl.rpgle": valid, "a.rpgle.sql": "", "a.rpgle.txt": valid}, map[string]string{"order.pgm.rpgle": parsed, "src.v2/a.cbl.rpgle": parsed, "a.rpgle.sql": skipped("SQL")}},
		"valid RPGLE":                {map[string]string{"Заказ 日本.rpgle": valid, "crlf.rpgle": strings.ReplaceAll(valid, "\n", "\r\n"), "bom.rpgle": "\ufeff" + valid}, map[string]string{"Заказ 日本.rpgle": parsed, "crlf.rpgle": parsed, "bom.rpgle": parsed}},
		"empty source":               {map[string]string{"a.rpgle": ""}, map[string]string{"a.rpgle": "RPGLE PARSED hash "}},
		"no UTF-8":                   {map[string]string{"a.rpgle": valid + "\xff", "b.rpgle": valid}, map[string]string{"a.rpgle": "RPGLE FAILED INVALID_ENCODING hash", "b.rpgle": parsed}},
		"NUL":                        {map[string]string{"a.rpgle": valid + "\x00", "b.rpgle": valid}, map[string]string{"a.rpgle": "RPGLE FAILED INVALID_ENCODING hash", "b.rpgle": parsed}},
		"invalid unsupported source": {map[string]string{"a.cbl": "\xff\x00", "b.rpgle": valid}, map[string]string{"a.cbl": skipped("COBOL"), "b.rpgle": parsed}},
		"all languages": {
			map[string]string{"a.rpgle": valid, "b.rpg": "x", "c.cbl": "x", "d.clle": "x", "e.dspf": "x", "f.sql": "x", "g.txt": "x"},
			map[string]string{"a.rpgle": parsed, "b.rpg": skipped("RPG"), "c.cbl": skipped("COBOL"), "d.clle": skipped("CL"), "e.dspf": skipped("DDS"), "f.sql": skipped("SQL")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			sources, err := collectSources(writeProject(t, tt.files), registry(t), nil)
			noError(t, err)
			check(t, sources, tt.want)
			for _, s := range sources {
				if hash := sha256.Sum256([]byte(tt.files[s.File.Path])); s.File.SHA256 != nil && *s.File.SHA256 != hex.EncodeToString(hash[:]) {
					t.Errorf("%s: wrong hash %s", s.File.Path, *s.File.SHA256)
				}
			}
		})
	}
}

func skipped(language string) string { return language + " SKIPPED UNSUPPORTED_LANGUAGE" }

// The parser reports its own problems, and the resolver decides the status.
func TestDiagnosticsOfTheParser(t *testing.T) {
	const text = "**FREE\ndcl-s x char(1;\n"
	const limited = "      * comment\n     C     x             add       1\n      /copy member\n"
	sources, err := collectSources(writeProject(t, map[string]string{"a.rpgle": text, "b.rpgle": limited}), registry(t), nil)
	noError(t, err)
	if len(sources) != 2 {
		t.Fatalf("got %d sources", len(sources))
	}
	for i, text := range []string{text, limited} {
		s := sources[i]
		want := rpgle.Parse(s.File, text)
		if len(want.Diagnostics) == 0 || !reflect.DeepEqual(*s.Unit, want) || len(s.Diagnostics) != 0 || s.File.Status != model.SourceStatusParsed || s.Unit.CopybookOnly != (i == 1) {
			t.Errorf("got %+v with %+v", s, s.Unit)
		}
	}
	p, err := resolver.Resolve(sources, resolver.DefaultConfig())
	noError(t, err)
	if p.Files[0].Status != model.SourceStatusPartial || p.Files[1].Status != model.SourceStatusSkipped {
		t.Errorf("got %+v", p.Files)
	}
}

func TestMessages(t *testing.T) {
	files := &fakeProject{project: open(t, writeProject(t, map[string]string{"a.cbl": "", "b.rpgle": "\xff", "c.rpgle": ""})), failures: map[string]error{"c.rpgle": &scanner.ReadError{Path: "c.rpgle", Code: model.DiagnosticUnreadableFile, Err: errSecret}}}
	sources, err := collect(files, registry(t), nil)
	noError(t, err)
	want := []string{"There is no parser for COBOL.", "The file is not valid UTF-8 text or contains a NUL byte.", "The file cannot be read."}
	for i, s := range sources {
		if len(s.Diagnostics) != 1 || s.Diagnostics[0].Message != want[i] {
			t.Errorf("%s: got %+v, want %q", s.File.Path, s.Diagnostics, want[i])
		}
	}
	if len(sources) != len(want) {
		t.Errorf("got %d sources", len(sources))
	}
}

func TestInvalidRoots(t *testing.T) {
	root := writeProject(t, map[string]string{"a.rpgle": valid, "dir-\uFFFD/b.rpgle": valid})
	for name, tt := range map[string]struct{ root, want string }{
		"missing": {filepath.Join(root, "missing"), "cannot open the project directory"},
		"file":    {filepath.Join(root, "a.rpgle"), "cannot open the project directory"},
		"empty":   {"", "cannot open the project directory"},
	} {
		sources, err := collectSources(tt.root, registry(t), nil)
		if sources != nil || err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v, %v", name, sources, err)
		}
	}
	sources, err := collectSources(filepath.Join(root, "dir-\uFFFD"), registry(t), nil)
	noError(t, err)
	check(t, sources, map[string]string{"b.rpgle": parsed})
}

var errSecret = errors.New("C:\\secret\\path")

// fakeProject fails if it is told to, and counts what is done.
type fakeProject struct {
	project
	discoverError, closeError error
	failures                  map[string]error // by path, for Read
	onListed                  func(paths []string)
	reads                     []string
	closed                    int
}

func (f *fakeProject) Discover() ([]string, error) {
	if f.discoverError != nil {
		return nil, f.discoverError
	}
	paths, err := f.project.Discover()
	if f.onListed != nil {
		f.onListed(paths)
	}
	return paths, err
}

func (f *fakeProject) Read(path string) (scanner.SourceData, error) {
	f.reads = append(f.reads, path)
	if err := f.failures[path]; err != nil {
		return scanner.SourceData{Path: path}, err
	}
	return f.project.Read(path)
}

func (f *fakeProject) Close() error {
	f.closed++
	return errors.Join(f.project.Close(), f.closeError)
}

func open(t testing.TB, root string) *scanner.Scanner {
	t.Helper()
	s, err := scanner.New(root)
	noError(t, err)
	return s
}

func TestFileDisappears(t *testing.T) {
	root := writeProject(t, map[string]string{"a.rpgle": valid, "b.rpgle": valid, "c.rpgle": valid})
	files := &fakeProject{project: open(t, root), onListed: func([]string) { noError(t, os.Remove(filepath.Join(root, "b.rpgle"))) }}
	sources, err := collect(files, registry(t), nil)
	noError(t, err)
	check(t, sources, map[string]string{"a.rpgle": parsed, "b.rpgle": "RPGLE FAILED UNREADABLE_FILE", "c.rpgle": parsed})
}

// Only sources with a parser are read, and each of them once.
func TestReads(t *testing.T) {
	files := &fakeProject{project: open(t, writeProject(t, map[string]string{"a.rpgle": valid, "b.cbl": "x", "c.txt": "x", "d.rpgle": "\xff", "e.pf": "x"}))}
	_, err := collect(files, registry(t), nil)
	noError(t, err)
	if want := []string{"a.rpgle", "d.rpgle"}; !slices.Equal(files.reads, want) || files.closed != 1 {
		t.Errorf("got %q and closed %d times, want %q", files.reads, files.closed, want)
	}
}

func TestErrorsOfTheProject(t *testing.T) {
	unknown := &scanner.ReadError{Path: "a.rpgle", Code: "NO_SUCH_CODE", Err: errSecret}
	other := errors.New("other")
	for name, tt := range map[string]struct {
		files fakeProject
		want  []error
	}{
		"list":           {fakeProject{discoverError: errSecret}, []error{errSecret}},
		"list and close": {fakeProject{discoverError: errSecret, closeError: other}, []error{errSecret, other}},
		"read":           {fakeProject{failures: map[string]error{"a.rpgle": scanner.ErrInvalidPath}}, []error{scanner.ErrInvalidPath}},
		"unknown code":   {fakeProject{failures: map[string]error{"a.rpgle": unknown}}, nil},
		"close":          {fakeProject{closeError: errSecret}, []error{errSecret}},
	} {
		files := tt.files
		files.project = open(t, writeProject(t, map[string]string{"a.rpgle": valid, "b.rpgle": valid}))
		sources, err := collect(&files, registry(t), nil)
		if err == nil || sources != nil || files.closed != 1 {
			t.Errorf("%s: got %v, %v, closed %d times", name, sources, err, files.closed)
		}
		for _, want := range tt.want {
			if !errors.Is(err, want) {
				t.Errorf("%s: got %v, want %v", name, err, want)
			}
		}
	}
}

// The place of a project and the way to it have no influence.
func TestResultDoesNotDependOnThePlace(t *testing.T) {
	files := map[string]string{"src/a.rpgle": valid, "src/b.rpgle": "**FREE\ndcl-s x char(1;\n", "c.cbl": "x", "d.rpgle": "\xff", "QRPGLESRC/e.rpgle": "      /copy src,a\n"}
	first, second := writeProject(t, files), writeProject(t, files)
	want, err := collectSources(first, registry(t), nil)
	noError(t, err)
	if len(want) != len(files) {
		t.Fatalf("got %d sources", len(want))
	}
	t.Chdir(filepath.Dir(second))
	for _, root := range []string{second, second + string(filepath.Separator), filepath.Base(second), filepath.Join(second, "src") + string(filepath.Separator) + ".."} {
		got, err := collectSources(root, registry(t), nil)
		noError(t, err)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", root, got, want)
		}
	}
}
