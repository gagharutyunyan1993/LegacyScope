package resolver

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

func languageOf(name string) model.Language {
	return map[string]model.Language{
		".rpgle": model.LanguageRPGLE, ".sqlrpgle": model.LanguageRPGLE, ".rpgleinc": model.LanguageRPGLE, ".rpg": model.LanguageRPG, ".cbl": model.LanguageCOBOL, ".cblle": model.LanguageCOBOL, ".cob": model.LanguageCOBOL,
		".sqlcblle": model.LanguageCOBOL, ".clp": model.LanguageCL, ".clle": model.LanguageCL, ".pf": model.LanguageDDS, ".lf": model.LanguageDDS, ".dspf": model.LanguageDDS, ".prtf": model.LanguageDDS, ".sql": model.LanguageSQL,
	}[strings.ToLower(path.Ext(name))]
}

// parsed returns a parsed file. Each directive is a list of patterns that are
// separated by "|". The first one stands in line 1, the next one in line 2.
func parsed(name string, directives ...string) Source {
	unit := &model.ParsedUnit{Path: name, Declarations: []model.Declaration{}, References: []model.Reference{}, Diagnostics: []model.Diagnostic{}}
	for i, directive := range directives {
		patterns := []string{}
		if directive != "" {
			patterns = strings.Split(directive, "|")
		}
		location := model.SourceLocation{File: name, StartLine: i + 1, EndLine: i + 1}
		unit.References = append(unit.References,
			model.Reference{Type: model.DependencyCalls, TargetKind: model.TargetCallable, Scope: []string{}, Location: location, Name: model.NameExpression{Kind: model.NameLiteral, Text: "OTHER"}},
			model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, TargetKind: model.TargetFile, Scope: []string{}, Location: location, Name: model.NameExpression{Kind: model.NameLiteral, Text: directive}, PathPatterns: patterns})
	}
	return Source{File: model.SourceFile{ID: model.FileID(name), Path: name, Language: languageOf(name), Status: model.SourceStatusParsed}, Unit: unit}
}

// limited returns a parsed file in a format that only copybooks can have.
func limited(name string, directives ...string) Source {
	source := parsed(name, directives...)
	source.Unit.CopybookOnly = true
	return source
}

func unparsed(name string, status model.SourceStatus, code model.DiagnosticCode) Source {
	diagnostic, _ := model.NewDiagnostic(code, model.FileID(name), nil, "Test.")
	return Source{File: model.SourceFile{ID: model.FileID(name), Path: name, Language: languageOf(name), Status: status}, Diagnostics: []model.Diagnostic{diagnostic}}
}

func skipped(name string) Source {
	return unparsed(name, model.SourceStatusSkipped, model.DiagnosticUnsupportedLanguage)
}

func failed(name string) Source {
	return unparsed(name, model.SourceStatusFailed, model.DiagnosticInvalidEncoding)
}

// found adds a diagnostic of the parser in line 1.
func (s Source) found(code model.DiagnosticCode) Source {
	diagnostic, _ := model.NewDiagnostic(code, s.File.ID, &model.SourceLocation{File: s.File.Path, StartLine: 1, EndLine: 1}, "Test.")
	s.Unit.Diagnostics = append(s.Unit.Diagnostics, diagnostic)
	return s
}

func toJSON(t testing.TB, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// resolve checks what must be true for any project: the input stays as it is,
// its order has no influence, and the result has no contradictions.
func resolve(t testing.TB, sources []Source) *Result {
	t.Helper()
	before := toJSON(t, sources)
	result, err := ResolveIncludes(sources)
	if err != nil {
		t.Fatal(err)
	}
	if toJSON(t, sources) != before {
		t.Fatal("the input was changed")
	}
	shuffled := slices.Clone(sources)
	for range 3 {
		rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if other, err := ResolveIncludes(shuffled); err != nil || !reflect.DeepEqual(result, other) {
			t.Fatalf("the order of the files changes the result:\n%s\n%s", describe(result), describe(other))
		}
	}

	if len(result.Files) != len(sources) || !slices.IsSortedFunc(result.Files, func(a, b File) int { return strings.Compare(a.Path, b.Path) }) {
		t.Fatalf("the list of files is wrong:\n%s", describe(result))
	}
	included := make([][]int, len(result.Files))
	for i, include := range result.Includes {
		file, target := result.Files[include.File], result.Files[include.Target]
		if i > 0 && include.File < result.Includes[i-1].File || file.Unit == nil || target.Role == nil || *target.Role != model.SourceRoleCopybook || include.Location.File != file.Path {
			t.Fatalf("include %d is wrong: %+v\n%s", i, include, describe(result))
		}
		if !slices.Contains(included[include.File], include.Target) {
			included[include.File] = append(included[include.File], include.Target)
		}
	}
	for i, file := range result.Files {
		if !slices.Equal(file.Included, included[i]) {
			t.Fatalf("%s: included files are %v, want %v", file.Path, file.Included, included[i])
		}
		isParsed := file.Status == model.SourceStatusParsed || file.Status == model.SourceStatusPartial
		if (file.Unit != nil) != isParsed || isParsed && file.Role == nil || file.ID != model.FileID(file.Path) {
			t.Fatalf("%s: the fields do not fit: %+v", file.Path, file)
		}
	}
	return result
}

func describeFile(file model.SourceFile) string {
	role := "-"
	if file.Role != nil {
		role = string(*file.Role)
	}
	return fmt.Sprintf("%s %s %s", file.Path, role, file.Status)
}

func describePlace(file string, location *model.SourceLocation) string {
	if location == nil {
		return file
	}
	return fmt.Sprintf("%s:%d", location.File, location.StartLine)
}

func describeIncludes(result *Result) string {
	var lines []string
	for _, include := range result.Includes {
		lines = append(lines, fmt.Sprintf("%s -> %s %s", describePlace("", &include.Location), result.Files[include.Target].Path, include.Resolution))
	}
	return strings.Join(lines, "\n")
}

func describeDiagnostics(result *Result) string {
	var lines []string
	for _, d := range result.Diagnostics {
		lines = append(lines, fmt.Sprintf("%s %s", describePlace(d.FileID, d.Location), d.Code))
	}
	return strings.Join(lines, "\n")
}

func describe(result *Result) string {
	var lines []string
	for _, file := range result.Files {
		lines = append(lines, describeFile(file.SourceFile))
	}
	return strings.TrimSpace(strings.Join(lines, "\n") + "\n" + describeIncludes(result) + "\n" + describeDiagnostics(result))
}

type projectCase struct {
	name    string
	sources []Source
	want    string // one line for each include, then one for each diagnostic
}

func checkProjects(t *testing.T, tests []projectCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := resolve(t, tt.sources)
			if got := strings.TrimSpace(describeIncludes(result) + "\n" + describeDiagnostics(result)); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestEmptyProject(t *testing.T) {
	for _, sources := range [][]Source{nil, {}} {
		if result := resolve(t, sources); len(result.Files) != 0 || len(result.Includes) != 0 || len(result.Diagnostics) != 0 {
			t.Errorf("got %+v", result)
		}
	}
}

// Contradictions between the sources are mistakes of the caller.
func TestInvalidSources(t *testing.T) {
	other := parsed("a.rpgle")
	other.Unit.Path = "b.rpgle"
	failedWithUnit := parsed("a.rpgle")
	failedWithUnit.File.Status = model.SourceStatusFailed
	withoutUnit := parsed("a.rpgle")
	withoutUnit.Unit = nil
	withoutID, wrongFile, wrongLine, wrongRange, early := parsed("a.rpgle"), parsed("a.rpgle").found(model.DiagnosticSyntaxError), parsed("a.rpgle").found(model.DiagnosticSyntaxError), parsed("a.rpgle").found(model.DiagnosticSyntaxError), skipped("a.rpgle")
	withoutID.File.ID = ""
	wrongFile.Unit.Diagnostics[0].FileID = "file:b.rpgle"
	wrongLine.Unit.Diagnostics[0].Location.StartLine = 0
	wrongRange.Unit.Diagnostics[0].Location.StartLine = 2
	early.Diagnostics[0].Location = &model.SourceLocation{File: "b.rpgle", StartLine: 1, EndLine: 1}
	for name, sources := range map[string][]Source{
		"wrong identifier": {withoutID}, "diagnostic of another file": {wrongFile}, "diagnostic without a line": {wrongLine}, "diagnostic that ends before it starts": {wrongRange}, "early diagnostic in another file": {early},
		"file twice": {parsed("a.rpgle"), parsed("b.rpgle"), skipped("a.rpgle")}, "result of another file": {other}, "failed file with a result": {failedWithUnit}, "parsed file without a result": {withoutUnit},
	} {
		if result, err := ResolveIncludes(sources); err == nil || result != nil || !strings.Contains(err.Error(), "a.rpgle") {
			t.Errorf("%s: got %+v and error %v", name, result, err)
		}
	}
}

// The severity and the influence on completeness follow from the code of a
// diagnostic, so data that says something else is a mistake of the caller.
func TestInvalidDiagnostics(t *testing.T) {
	for name, change := range map[string]func(*model.Diagnostic){
		"unknown code": func(d *model.Diagnostic) { d.Code = "NO_SUCH_CODE" }, "no code": func(d *model.Diagnostic) { d.Code = "" },
		"unknown code without properties": func(d *model.Diagnostic) { d.Code, d.Severity, d.MayHideDependencies = "NO_SUCH_CODE", "", false },
		"wrong severity":                  func(d *model.Diagnostic) { d.Severity = model.SeverityInfo }, "no severity": func(d *model.Diagnostic) { d.Severity = "" },
		"wrong influence": func(d *model.Diagnostic) { d.MayHideDependencies = !d.MayHideDependencies },
		"no message":      func(d *model.Diagnostic) { d.Message = "" }, "blank message": func(d *model.Diagnostic) { d.Message = " \t" },
	} {
		early, late := failed("a.rpgle"), parsed("a.rpgle").found(model.DiagnosticSyntaxError)
		change(&early.Diagnostics[0])
		change(&late.Unit.Diagnostics[0])
		for _, source := range []Source{early, late} {
			if p, err := Resolve([]Source{source, parsed("b.rpgle")}, DefaultConfig()); err == nil || p != nil || !strings.Contains(err.Error(), "a.rpgle") {
				t.Errorf("%s: got %+v and error %v", name, p, err)
			}
		}
	}
}

// Diagnostics that differ only in a value that follows from the code cannot
// both be right, whatever their order is.
func TestContradictoryDiagnostics(t *testing.T) {
	source := parsed("a.rpgle").found(model.DiagnosticSyntaxError)
	right := source.Unit.Diagnostics[0]
	wrong := right
	wrong.MayHideDependencies = false
	for _, diagnostics := range [][]model.Diagnostic{{right, wrong}, {wrong, right}} {
		source.Unit.Diagnostics = diagnostics
		if p, err := Resolve([]Source{source}, DefaultConfig()); err == nil || p != nil {
			t.Errorf("got %+v and error %v", p, err)
		}
	}
	source.Unit.Diagnostics = []model.Diagnostic{right, right}
	if p := project(t, source); len(p.Diagnostics) != 1 {
		t.Errorf("got %+v, want one diagnostic", p.Diagnostics)
	}
}

func TestScopeAndLocation(t *testing.T) {
	order := parsed("src/ORDER.sqlrpgle", "src/A.*", "src/A.*")
	order.Unit.References[1].Scope = []string{"CALC"}
	order.Unit.References[1].Owner = 1
	order.Unit.References[1].Location.EndLine = 5
	result := resolve(t, []Source{order, parsed("src/a.rpgle")})
	want := []Include{
		{File: 0, Target: 1, Included: 1, Resolution: model.ResolutionExact, Scope: []string{"CALC"}, Owner: 1, Location: model.SourceLocation{File: "src/ORDER.sqlrpgle", StartLine: 1, EndLine: 5}},
		{File: 0, Target: 1, Included: 1, Resolution: model.ResolutionExact, Scope: []string{}, Location: model.SourceLocation{File: "src/ORDER.sqlrpgle", StartLine: 2, EndLine: 2}},
	}
	if !reflect.DeepEqual(result.Includes, want) || !slices.Equal(result.Files[0].Included, []int{1}) {
		t.Errorf("got %+v and %v", result.Includes, result.Files[0].Included)
	}
}

func TestDiagnosticsOfIncludes(t *testing.T) {
	result := resolve(t, []Source{parsed("a.rpgle", "x.*", "c.*", "a.rpgle"), parsed("lib/c.rpgle"), parsed("c.rpgle"), parsed("C.rpgleinc")})
	want := []struct {
		code           model.DiagnosticCode
		line           int
		message        string
		mayHideTargets bool
	}{
		{model.DiagnosticUnresolvedInclude, 1, `No recognized file matches the include directive for "x.*".`, true},
		{model.DiagnosticAmbiguousReference, 2, `The include directive for "c.*" matches 2 files. All of them are taken as included.`, false},
		{model.DiagnosticCircularInclude, 3, "The file includes itself, directly or through other files.", false},
	}
	if len(result.Diagnostics) != len(want) {
		t.Fatalf("got\n%s", describeDiagnostics(result))
	}
	for i, d := range result.Diagnostics {
		if w := want[i]; d.Code != w.code || d.Message != w.message || d.MayHideDependencies != w.mayHideTargets || d.ID != "" || d.FileID != "file:a.rpgle" || *d.Location != (model.SourceLocation{File: "a.rpgle", StartLine: w.line, EndLine: w.line}) {
			t.Errorf("got %+v, want %+v", d, w)
		}
	}
}
