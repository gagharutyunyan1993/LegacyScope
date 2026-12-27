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
			sources, err := collectSources(root, r)
			noError(t, err)
			check(t, sources, map[string]string{"a.rpgle": parsed, "b.rpgle": failed, "c.rpgle": parsed})
			if calls != 3 {
				t.Errorf("the parser was called %d times", calls)
			}
			want, err := collectSources(root, registry(t))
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

// Mistakes of the pipeline are not hidden as failures of a parser.
func TestOtherPanicsAreVisible(t *testing.T) {
	files := &panickingProject{}
	defer func() {
		if got := recover(); got != "mistake" || files.closed != 1 {
			t.Errorf("got the panic %v, closed %d times", got, files.closed)
		}
	}()
	sources, err := collect(files, registry(t))
	t.Errorf("no panic: %v, %v", sources, err)
}

type panickingProject struct{ closed int }

func (*panickingProject) Discover() ([]string, error)             { return []string{"a.rpgle"}, nil }
func (*panickingProject) Read(string) (scanner.SourceData, error) { panic("mistake") }
func (p *panickingProject) Close() error                          { p.closed++; return nil }
