package resolver

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/scanner"
)

const (
	samplesDir  = "../../../samples/rpgle"
	expectedDir = "../../tests/fixtures/expected"
)

// readProject does what the pipeline will do before the resolver.
func readProject(t testing.TB, root string) []Source {
	t.Helper()
	project, err := scanner.New(root)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	paths, err := project.Discover()
	if err != nil {
		t.Fatal(err)
	}
	var sources []Source
	for _, name := range paths {
		language := languageOf(name)
		if language == "" {
			continue
		}
		if language != model.LanguageRPGLE {
			sources = append(sources, skipped(name))
			continue
		}
		data, err := project.Read(name)
		var readError *scanner.ReadError
		if errors.As(err, &readError) {
			sources = append(sources, unparsed(name, model.SourceStatusFailed, readError.Code))
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		file := model.SourceFile{ID: model.FileID(name), Path: name, Language: language, Status: model.SourceStatusParsed, SHA256: &data.SHA256}
		unit := rpgle.Parse(file, data.Text)
		sources = append(sources, Source{File: file, Unit: &unit})
	}
	return sources
}

type expectedDependency struct {
	Source, Target, Type, Resolution string
	AllColumns                       bool
	Evidence                         model.SourceLocation
}

type expectations struct {
	files    map[string]string
	includes map[expectedDependency]bool
	codes    map[model.DiagnosticCode]int
}

// readExpected reads the part of the expected results that is decided here.
func readExpected(t *testing.T, scenario string) expectations {
	t.Helper()
	type state struct {
		Path, Status string
		Role         *model.SourceRole
	}
	var content struct {
		Expected struct {
			FileStates      []state
			Dependencies    []expectedDependency
			DiagnosticCodes []model.DiagnosticCode
		}
		Files        []state
		Dependencies []expectedDependency
		Diagnostics  []struct{ Code model.DiagnosticCode }
	}
	name := "expectations.json"
	if scenario == "11-order-demo" {
		name = "analyze.json"
	}
	text, err := os.ReadFile(path.Join(expectedDir, scenario, name))
	if err == nil {
		err = json.Unmarshal(text, &content)
	}
	if err != nil {
		t.Fatal(err)
	}
	want := expectations{files: map[string]string{}, includes: map[expectedDependency]bool{}, codes: map[model.DiagnosticCode]int{}}
	for _, s := range append(content.Expected.FileStates, content.Files...) {
		want.files[s.Path] = describeFile(model.SourceFile{Path: s.Path, Role: s.Role, Status: model.SourceStatus(s.Status)})
	}
	for _, d := range append(content.Expected.Dependencies, content.Dependencies...) {
		if d.Type == string(model.DependencyIncludes) {
			want.includes[d] = true
		}
	}
	for _, code := range content.Expected.DiagnosticCodes {
		want.codes[code]++
	}
	for _, d := range content.Diagnostics {
		want.codes[d.Code]++
	}
	return want
}

// sourceID returns the entity that contains a directive. TASK-009.2 will do
// this for all references.
func sourceID(file File, scope []string) string {
	unit := model.CopybookUnit(file.Path)
	if *file.Role == model.SourceRoleProgramSource {
		name, _, _ := strings.Cut(path.Base(file.Path), ".")
		unit = model.ProgramUnit(name)
	}
	if len(scope) > 0 {
		return unit.Procedure(scope[0]).ID()
	}
	return unit.ID()
}

func TestSamples(t *testing.T) {
	entries, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	total := map[string]int{}
	copybooks, links := map[string]int{}, map[string]int{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		scenario := entry.Name()
		want := readExpected(t, scenario)
		sources := readProject(t, path.Join(samplesDir, scenario))
		result := resolve(t, sources)
		for _, source := range sources {
			if source.Unit != nil {
				for _, r := range source.Unit.References {
					if r.Type == model.DependencyIncludes {
						total["directives"]++
					}
				}
			}
		}

		files := map[string]string{}
		for _, file := range result.Files {
			files[file.Path] = describeFile(file.SourceFile)
			total["files"]++
			total[string(file.Status)]++
			if file.Role == nil {
				total["no role"]++
				continue
			}
			total[string(*file.Role)]++
			if *file.Role == model.SourceRoleCopybook {
				copybooks[scenario]++
			}
		}
		if !maps.Equal(files, want.files) {
			t.Errorf("%s: got files\n%v\nwant\n%v", scenario, files, want.files)
		}

		includes := map[expectedDependency]bool{}
		directives := map[model.SourceLocation]bool{}
		for _, include := range result.Includes {
			directives[include.Location] = true
			total[string(include.Resolution)]++
			links[scenario]++
			includes[expectedDependency{
				Source: sourceID(result.Files[include.File], include.Scope), Target: result.Files[include.Target].ID, Type: string(model.DependencyIncludes), Resolution: string(include.Resolution), Evidence: include.Location,
			}] = true
		}
		if !maps.Equal(includes, want.includes) {
			t.Errorf("%s: got includes\n%v\nwant\n%v", scenario, includes, want.includes)
		}

		codes := map[model.DiagnosticCode]int{}
		for _, d := range result.Diagnostics {
			codes[d.Code]++
			total[string(d.Code)]++
		}
		total["active directives"] += len(directives) + codes[model.DiagnosticUnresolvedInclude]
		for code := range codes {
			// The other codes also have causes that are found later.
			if code != model.DiagnosticAmbiguousReference && codes[code] != want.codes[code] {
				t.Errorf("%s: got %d of %s, want %d", scenario, codes[code], code, want.codes[code])
			}
		}
		for _, code := range []model.DiagnosticCode{model.DiagnosticUnsupportedFormat, model.DiagnosticUnsupportedLanguage, model.DiagnosticUnresolvedInclude, model.DiagnosticCircularInclude, model.DiagnosticInvalidEncoding, model.DiagnosticSyntaxError, model.DiagnosticConditionalCompilation} {
			if codes[code] != want.codes[code] {
				t.Errorf("%s: got %d of %s, want %d", scenario, codes[code], code, want.codes[code])
			}
		}
	}

	for name, want := range map[string]int{
		"files": 49, "PROGRAM_SOURCE": 29, "COPYBOOK": 13, "no role": 7, "PARSED": 34, "PARTIAL": 7, "SKIPPED": 7, "FAILED": 1,
		"directives": 15, "active directives": 13, "EXACT": 11, "AMBIGUOUS": 2, "UNRESOLVED_INCLUDE": 1, "CIRCULAR_INCLUDE": 1, "AMBIGUOUS_REFERENCE": 1,
	} {
		if total[name] != want {
			t.Errorf("%s: got %d, want %d", name, total[name], want)
		}
	}
	if want := map[string]int{"04-copybooks": 8, "08-circular-dependencies": 2, "10-ambiguous-references": 2, "11-order-demo": 1}; !maps.Equal(copybooks, want) {
		t.Errorf("got copybooks %v, want %v", copybooks, want)
	}
	if want := map[string]int{"04-copybooks": 7, "08-circular-dependencies": 3, "10-ambiguous-references": 2, "11-order-demo": 1}; !maps.Equal(links, want) {
		t.Errorf("got includes %v, want %v", links, want)
	}
}

// The places of the diagnostics are not part of the expected results. They
// are taken from the sources by hand.
func TestPlacesInSamples(t *testing.T) {
	for scenario, want := range map[string][]string{
		"04-copybooks":             {"QRPGLESRC/ORDERS.rpgle:13 UNRESOLVED_INCLUDE", "file:QRPGLESRC/PAYROLL.rpgle UNSUPPORTED_FORMAT", "file:QRPGLESRC/PAYUTIL.rpgle UNSUPPORTED_FORMAT"},
		"08-circular-dependencies": {"copybooks/address.rpgleinc:6 CIRCULAR_INCLUDE"},
		"09-unsupported-syntax":    {"file:PAYROLL.rpgle UNSUPPORTED_FORMAT"},
		"10-ambiguous-references":  {"BILLING.sqlrpgle:7 AMBIGUOUS_REFERENCE"},
	} {
		var got []string
		for _, d := range resolve(t, readProject(t, path.Join(samplesDir, scenario))).Diagnostics {
			switch d.Code {
			case model.DiagnosticUnresolvedInclude, model.DiagnosticCircularInclude, model.DiagnosticAmbiguousReference, model.DiagnosticUnsupportedFormat:
				got = append(got, fmt.Sprintf("%s %s", describePlace(d.FileID, d.Location), d.Code))
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", scenario, got, want)
		}
	}
}

// source parses a text in fully free form.
func source(name, text string) Source {
	file := model.SourceFile{ID: model.FileID(name), Path: name, Language: languageOf(name), Status: model.SourceStatusParsed}
	unit := rpgle.Parse(file, "**FREE\n"+text)
	return Source{File: file, Unit: &unit}
}

// The parser and the resolver must understand patterns in the same way.
func TestDirectivesOfTheParser(t *testing.T) {
	result := resolve(t, []Source{
		source("src/ORDER.sqlrpgle", "/copy LIB/QCPY,A\n/copy qcpy,a\n/copy b\n/copy inc/c\n/copy ../d.rpgleinc\n/copy 'my dir/e 1.rpgle'\nexec sql include f;\ndcl-proc p;\n  /include B\n  exec sql include F;\nend-proc;\n/copy ../../x.rpgle\n/copy none\n"),
		source("lib/qcpy/A.rpgleinc", ""), source("other/QCPY/a.rpgle", ""), source("QRPGLESRC/B.pgm.rpgle", ""), source("src/inc/c.rpgleinc", ""), source("d.rpgleinc", ""), source("My Dir/E 1.rpgle", ""), source("src/f.rpgle", "/copy src/order.sqlrpgle\n"),
	})
	want := `src/ORDER.sqlrpgle:2 -> lib/qcpy/A.rpgleinc EXACT
src/ORDER.sqlrpgle:3 -> lib/qcpy/A.rpgleinc AMBIGUOUS
src/ORDER.sqlrpgle:3 -> other/QCPY/a.rpgle AMBIGUOUS
src/ORDER.sqlrpgle:4 -> QRPGLESRC/B.pgm.rpgle EXACT
src/ORDER.sqlrpgle:5 -> src/inc/c.rpgleinc EXACT
src/ORDER.sqlrpgle:6 -> d.rpgleinc EXACT
src/ORDER.sqlrpgle:7 -> My Dir/E 1.rpgle EXACT
src/ORDER.sqlrpgle:8 -> src/f.rpgle EXACT
src/ORDER.sqlrpgle:10 -> QRPGLESRC/B.pgm.rpgle EXACT
src/ORDER.sqlrpgle:11 -> src/f.rpgle EXACT
src/f.rpgle:2 -> src/ORDER.sqlrpgle EXACT
src/ORDER.sqlrpgle:3 AMBIGUOUS_REFERENCE
src/ORDER.sqlrpgle:13 UNRESOLVED_INCLUDE
src/ORDER.sqlrpgle:14 UNRESOLVED_INCLUDE
src/ORDER.sqlrpgle:8 CIRCULAR_INCLUDE`
	if got := describeIncludes(result) + "\n" + describeDiagnostics(result); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	for i, include := range result.Includes {
		if inProcedure := include.Location.StartLine == 10 || include.Location.StartLine == 11; inProcedure != (len(include.Scope) == 1 && include.Scope[0] == "P") {
			t.Errorf("include %d has the scope %q", i, include.Scope)
		}
	}
}
