package report

import (
	"crypto/sha256"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/impact"
	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
	"legacyscope/internal/scanner"
)

const samplesDir = "../../../samples/rpgle"

var languages = map[string]model.Language{
	".rpgle": model.LanguageRPGLE, ".sqlrpgle": model.LanguageRPGLE, ".rpgleinc": model.LanguageRPGLE, ".rpg": model.LanguageRPG,
	".cbl": model.LanguageCOBOL, ".cblle": model.LanguageCOBOL, ".cob": model.LanguageCOBOL, ".sqlcblle": model.LanguageCOBOL,
	".clp": model.LanguageCL, ".clle": model.LanguageCL, ".pf": model.LanguageDDS, ".lf": model.LanguageDDS, ".dspf": model.LanguageDDS, ".prtf": model.LanguageDDS, ".sql": model.LanguageSQL,
}

// analyzeSample does what the pipeline will do: it returns the result without
// impact and the graph for the impact analysis.
func analyzeSample(t testing.TB, scenario string) (model.AnalysisResult, *graph.Graph) {
	t.Helper()
	noError := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	project, err := scanner.New(path.Join(samplesDir, scenario))
	noError(err)
	defer project.Close()
	names, err := project.Discover()
	noError(err)
	var sources []resolver.Source
	for _, name := range names {
		file := model.SourceFile{ID: model.FileID(name), Path: name, Language: languages[strings.ToLower(path.Ext(name))]}
		withProblem := func(status model.SourceStatus, code model.DiagnosticCode) {
			problem, err := model.NewDiagnostic(code, file.ID, nil, "Test.")
			noError(err)
			file.Status = status
			sources = append(sources, resolver.Source{File: file, Diagnostics: []model.Diagnostic{problem}})
		}
		switch file.Language {
		case "": // no source file
		case model.LanguageRPGLE:
			data, err := project.Read(name)
			if data.SHA256 != "" {
				file.SHA256 = &data.SHA256
			}
			var unreadable *scanner.ReadError
			if errors.As(err, &unreadable) {
				withProblem(model.SourceStatusFailed, unreadable.Code)
				continue
			}
			noError(err)
			file.Status = model.SourceStatusParsed
			unit := rpgle.Parse(file, data.Text)
			sources = append(sources, resolver.Source{File: file, Unit: &unit})
		default:
			withProblem(model.SourceStatusSkipped, model.DiagnosticUnsupportedLanguage)
		}
	}
	p, err := resolver.Resolve(sources, resolver.DefaultConfig())
	noError(err)
	g, err := graph.Build(graph.Input{Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables, Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies})
	noError(err)

	result := model.NewAnalysisResult("1.0", "0.1.0")
	result.Files, result.Programs, result.Procedures, result.Variables = p.Files, p.Programs, p.Procedures, p.Variables
	result.Tables, result.Columns, result.Dependencies, result.Diagnostics = p.Tables, p.Columns, p.Dependencies, p.Diagnostics
	return result, g
}

func TestReportsOfOrderDemo(t *testing.T) {
	result, g := analyzeSample(t, "11-order-demo")
	result.Project.Name = new("order-demo")
	if got := write(t, result); got != golden(t, "analyze.json") {
		t.Errorf("analyze: got\n%s", got)
	}
	affected, err := impact.Analyze(g, result.Diagnostics, "column:CUSTOMERS.CUSTOMER_ID")
	if err != nil {
		t.Fatal(err)
	}
	result.Impact = affected
	if got := write(t, result); got != golden(t, "impact.json") {
		t.Errorf("impact: got\n%s", got)
	}
}

func TestReportsOfAllTargets(t *testing.T) {
	entries, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	all := sha256.New()
	projects, existing, missing, bytes := 0, 0, 0, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		projects++
		result, g := analyzeSample(t, entry.Name())
		checkReport := func() {
			t.Helper()
			got := check(t, result)
			for _, dir := range []string{root, strings.Trim(quote(root), `"`), filepath.ToSlash(root)} {
				if strings.Contains(got, dir) {
					t.Errorf("%s: the report contains the path %s", entry.Name(), dir)
				}
			}
			all.Write([]byte(got))
			bytes += len(got)
		}
		checkReport()

		var targets []string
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
		}
		for _, e := range result.Columns {
			targets = append(targets, e.ID)
		}
		for _, target := range targets {
			// Files that are no copybooks are not supported.
			if result.Impact, err = impact.Analyze(g, result.Diagnostics, target); err == nil {
				existing++
				checkReport()
			}
		}
		for _, e := range result.Tables {
			if result.Impact, err = impact.Analyze(g, result.Diagnostics, model.ColumnID(e.Schema, e.Name, "NOT_IN_THE_CODE")); err == nil {
				missing++
				checkReport()
			}
		}
	}
	if projects != 11 || existing != 114 || missing != 13 {
		t.Errorf("got %d projects, %d targets and %d missing columns", projects, existing, missing)
	}
	// Equal on every platform.
	t.Logf("%d bytes, SHA-256 %x", bytes, all.Sum(nil))
}
