package pipeline

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
	"legacyscope/internal/scanner"
)

// testRegistry knows RPGLE with the given parser.
func testRegistry(t testing.TB, parse parser.Func) *parser.Registry {
	t.Helper()
	r, err := parser.NewRegistry(parser.Registration{Language: model.LanguageRPGLE, Extensions: []string{".rpgle"}, Parse: parse})
	noError(t, err)
	return r
}

// One file cannot stop the analysis of the others, whatever its parser does.
func TestPanicOfTheParser(t *testing.T) {
	const failed = "RPGLE FAILED PARSER_FAILURE hash"
	files := map[string]string{"a.rpgle": valid, "b.rpgle": valid + "// secret source", "c.rpgle": valid}
	for name, fail := range map[string]func(unit *model.ParsedUnit){
		"at once":              func(*model.ParsedUnit) { panic("secret message") },
		"error":                func(*model.ParsedUnit) { panic(errSecret) },
		"nil":                  func(*model.ParsedUnit) { panic(nil) },
		"error of the runtime": func(unit *model.ParsedUnit) { _ = unit.Declarations[len(unit.Declarations)] },
		"nil pointer":          func(unit *model.ParsedUnit) { unit = nil; unit.Path = "secret" },
		"after changes":        func(unit *model.ParsedUnit) { unit.Declarations = unit.Declarations[:1]; panic("secret message") },
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			r := testRegistry(t, func(file model.SourceFile, text string) model.ParsedUnit {
				calls++
				unit := rpgle.Parse(file, text)
				if file.Path == "b.rpgle" {
					fail(&unit)
				}
				return unit
			})
			root := writeProject(t, files)
			sources, err := collectSources(root, r, nil)
			noError(t, err)
			check(t, sources, map[string]string{"a.rpgle": parsed, "b.rpgle": failed, "c.rpgle": parsed})
			if calls != 3 {
				t.Errorf("the parser was called %d times", calls)
			}
			want, err := collectSources(root, registry(t), nil)
			noError(t, err)
			if !reflect.DeepEqual(sources[0], want[0]) || !reflect.DeepEqual(sources[2], want[2]) || *sources[1].File.SHA256 != *want[1].File.SHA256 {
				t.Error("the failure changed something else")
			}
			if d := sources[1].Diagnostics; len(d) != 1 || d[0].Message != "The parser failed unexpectedly." {
				t.Errorf("got %+v", d)
			}
			// Nothing about the reason or the computer gets into the report.
			p, err := resolver.Resolve(sources, resolver.DefaultConfig())
			noError(t, err)
			text, err := json.Marshal(p)
			noError(t, err)
			for _, private := range []string{"secret", "goroutine", "runtime", "legacyscope", ".go", strings.ToLower(filepath.Base(filepath.Dir(root)))} {
				if strings.Contains(strings.ToLower(string(text)), private) {
					t.Errorf("the result contains %q: %s", private, text)
				}
			}
		})
	}
}

// ISSUE-055: a parser gets its own copy of what is known about the file, so
// it cannot change the report, whatever it does and when.
func TestParserCannotChangeTheFile(t *testing.T) {
	const failed = "RPGLE FAILED PARSER_FAILURE hash"
	var kept *string // by the parser
	for name, tt := range map[string]struct {
		change func(file *model.SourceFile)
		want   string
	}{
		"hash":           {func(file *model.SourceFile) { *file.SHA256 = "altered" }, parsed},
		"hash and panic": {func(file *model.SourceFile) { *file.SHA256 = "altered"; panic("private") }, failed},
		"hash later":     {func(file *model.SourceFile) { kept = file.SHA256 }, parsed},
		"no hash":        {func(file *model.SourceFile) { file.SHA256 = nil }, parsed},
		"other fields": {func(file *model.SourceFile) {
			*file = model.SourceFile{ID: "file:x", Path: "x", Language: "x", Role: new(model.SourceRoleCopybook), Status: "x", SHA256: new("x")}
		}, parsed},
		"other fields and panic": {func(file *model.SourceFile) { *file = model.SourceFile{Path: "x"}; panic("private") }, failed},
	} {
		t.Run(name, func(t *testing.T) {
			kept = nil
			root := writeProject(t, map[string]string{"a.rpgle": valid, "b.rpgle": valid + "// b", "c.rpgle": valid + "// c"})
			original, err := collectSources(root, registry(t), nil)
			noError(t, err)
			sources, err := collectSources(root, testRegistry(t, func(file model.SourceFile, text string) model.ParsedUnit {
				unit := rpgle.Parse(file, text)
				if file.Path == "b.rpgle" {
					tt.change(&file)
				}
				return unit
			}), nil)
			noError(t, err)
			if kept != nil {
				*kept = "altered"
			}
			check(t, sources, map[string]string{"a.rpgle": parsed, "b.rpgle": tt.want, "c.rpgle": parsed})
			p, err := resolver.Resolve(sources, resolver.DefaultConfig())
			noError(t, err)
			for i, s := range sources {
				want := original[i].File
				if tt.want == failed && i == 1 {
					want.Status = model.SourceStatusFailed
				}
				if !reflect.DeepEqual(s.File, want) || *p.Files[i].SHA256 != *want.SHA256 {
					t.Errorf("got %+v with the hash %s, want %+v with %s", s.File, *s.File.SHA256, want, *want.SHA256)
				}
			}
		})
	}
}

// The copy that the parser gets is complete.
func TestFileForTheParser(t *testing.T) {
	var got []model.SourceFile
	sources, err := collectSources(writeProject(t, map[string]string{"dir/a.rpgle": valid, "b.rpgle": ""}), testRegistry(t, func(file model.SourceFile, text string) model.ParsedUnit {
		got = append(got, file)
		return rpgle.Parse(file, text)
	}), nil)
	noError(t, err)
	if len(got) != 2 || !reflect.DeepEqual(got, []model.SourceFile{sources[0].File, sources[1].File}) || got[1].Path != "dir/a.rpgle" || got[1].Status != model.SourceStatusParsed {
		t.Errorf("got %+v, want the files of %+v", got, sources)
	}
}

// Mistakes of the pipeline are not hidden as failures of a parser.
func TestOtherPanicsAreVisible(t *testing.T) {
	files := &panickingProject{}
	defer func() {
		if got := recover(); got != "mistake" || files.closed != 1 {
			t.Errorf("got the panic %v, closed %d times", got, files.closed)
		}
	}()
	sources, err := collect(files, registry(t), nil)
	t.Errorf("no panic: %v, %v", sources, err)
}

type panickingProject struct{ closed int }

func (*panickingProject) Discover() ([]string, error)             { return []string{"a.rpgle"}, nil }
func (*panickingProject) Read(string) (scanner.SourceData, error) { panic("mistake") }
func (p *panickingProject) Close() error                          { p.closed++; return nil }
