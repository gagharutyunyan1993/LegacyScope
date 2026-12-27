package impact

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/graph"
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

// readSample does what the pipeline will do before the impact analysis.
func readSample(t testing.TB, scenario string) (graph.Input, []model.Diagnostic) {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	project, err := scanner.New(path.Join(samplesDir, scenario))
	check(err)
	defer project.Close()
	names, err := project.Discover()
	check(err)
	var sources []resolver.Source
	for _, name := range names {
		file := model.SourceFile{ID: model.FileID(name), Path: name, Language: languages[strings.ToLower(path.Ext(name))]}
		withProblem := func(status model.SourceStatus, code model.DiagnosticCode) {
			problem, err := model.NewDiagnostic(code, file.ID, nil, "Test.")
			check(err)
			file.Status = status
			sources = append(sources, resolver.Source{File: file, Diagnostics: []model.Diagnostic{problem}})
		}
		switch file.Language {
		case "": // no source file
		case model.LanguageRPGLE:
			data, err := project.Read(name)
			var unreadable *scanner.ReadError
			if errors.As(err, &unreadable) {
				withProblem(model.SourceStatusFailed, unreadable.Code)
				continue
			}
			check(err)
			file.Status = model.SourceStatusParsed
			unit := rpgle.Parse(file, data.Text)
			sources = append(sources, resolver.Source{File: file, Unit: &unit})
		default:
			withProblem(model.SourceStatusSkipped, model.DiagnosticUnsupportedLanguage)
		}
	}
	p, err := resolver.Resolve(sources, resolver.DefaultConfig())
	check(err)
	return graph.Input{Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables, Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies}, p.Diagnostics
}

func TestAllTargetsOfSamples(t *testing.T) {
	type numbers struct {
		targets, empty, items int
		complete              bool
	}
	want := map[string]numbers{
		"01-basic": {1, 1, 0, true}, "02-procedures": {7, 1, 9, false}, "03-program-calls": {6, 1, 8, false}, "04-copybooks": {14, 3, 13, false}, "05-embedded-sql": {25, 2, 26, true}, "06-native-files": {14, 3, 13, false},
		"07-dynamic-references": {5, 2, 3, false}, "08-circular-dependencies": {6, 0, 17, true}, "09-unsupported-syntax": {8, 2, 7, false}, "10-ambiguous-references": {21, 2, 22, true}, "11-order-demo": {7, 1, 7, false},
	}
	entries, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	compared, total := 0, map[string]int{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		compared++
		in, diagnostics := readSample(t, entry.Name())
		g := build(t, in)
		checkAll(t, in, (*rules).tryAll)
		checkAll(t, in, (*rules).improve)

		existing, missing := targetsOf(in)
		got := numbers{targets: len(existing), complete: want[entry.Name()].complete}
		for _, target := range existing {
			result, err := Analyze(g, diagnostics, target)
			if err != nil {
				t.Fatal(err)
			}
			if result.Complete != got.complete {
				t.Errorf("%s: %s: got complete %t", entry.Name(), target, result.Complete)
			}
			total[fmt.Sprintf("complete %t", result.Complete)]++
			if len(result.Items) == 0 {
				got.empty++
			}
			got.items += len(result.Items)
			for _, item := range result.Items {
				total[fmt.Sprintf("distance %d", item.Distance)]++
				total["steps"] += len(item.Path)
			}
		}
		if got != want[entry.Name()] {
			t.Errorf("%s: got %+v, want %+v", entry.Name(), got, want[entry.Name()])
		}
		total["targets"] += got.targets
		total["empty"] += got.empty
		total["items"] += got.items
		total["missing columns"] += len(missing)
		for _, target := range missing {
			total["items of missing columns"] += len(analyze(t, g, target).Items)
		}
	}
	wantTotal := map[string]int{
		"targets": 114, "empty": 18, "items": 125, "distance 0": 14, "distance 1": 99, "distance 2": 9, "distance 3": 2, "distance 4": 1, "steps": 127,
		"complete true": 53, "complete false": 61, "missing columns": 13, "items of missing columns": 15,
	}
	if compared != len(want) || !maps.Equal(total, wantTotal) {
		t.Errorf("got %v in %d projects, want %v", total, compared, wantTotal)
	}
}

func TestExamplesOfSamples(t *testing.T) {
	for _, tt := range []struct {
		scenario   string
		target     string
		isComplete bool
		want       string
	}{
		{"11-order-demo", "program:ORDER", false, ""},
		{"11-order-demo", "program:INVOICE", false, "procedure:ORDER.NOTIFYCUSTOMER 1 [1]\nprogram:ORDER 1 [1]"},
		{"11-order-demo", "procedure:ORDER.NOTIFYCUSTOMER", false, "program:ORDER 0 []"},
		{"11-order-demo", "table:CUSTOMERS", false, "program:ORDER 1 [4]"},
		{"11-order-demo", "column:CUSTOMERS.NAME", false, "program:ORDER 1 [4]"},
		{"11-order-demo", "column:CUSTOMERS.CUSTOMER_ID", false, "program:ORDER 1 [6]"},
		{"11-order-demo", "file:copybooks/invoice.rpgleinc", false, "program:ORDER 1 [3]"},
		{"03-program-calls", "program:LEDGER", false, "procedure:PAYMENT.RECORDPAYMENT 1 [1]\nprogram:PAYMENT 1 [1]\nprogram:ORDER 2 [1 3]"},
		{"08-circular-dependencies", "file:copybooks/address.rpgleinc", true, "file:copybooks/customer.rpgleinc 1 [2]\nprogram:ORDALLOC 2 [2 5]\nprogram:REORDER 3 [2 5 7]\nprogram:STOCKCHK 4 [2 5 7 8]"},
		{"10-ambiguous-references", "procedure:DATELIB.FORMATDATE", true, "program:DATELIB 0 []\nprogram:BILLING 1 [1]"},
		{"10-ambiguous-references", "procedure:DATEUTIL.FORMATDATE", true, "program:DATEUTIL 0 []\nprogram:BILLING 1 [2]"},
		{"10-ambiguous-references", "program:PAYMENT@liba/PAYMENT.rpgle", true, "program:BILLING 1 [3]"},
		{"10-ambiguous-references", "program:PAYMENT@libb/PAYMENT.rpgle", true, "program:BILLING 1 [4]"},
		{"06-native-files", "column:CURRATES.NEW_FIELD", false, "procedure:REGIONLD.LOADRATES 1 [1]\nprogram:REGIONLD 1 [1]"},
		{"05-embedded-sql", "column:SALES%2EORDERS.NET%2ETOTAL", true, "procedure:SALESRPT.READLEGACYTOTAL 1 [1]\nprogram:SALESRPT 1 [1]"},
	} {
		in, diagnostics := readSample(t, tt.scenario)
		result, err := Analyze(build(t, in), diagnostics, tt.target)
		if err != nil {
			t.Fatal(err)
		}
		if got := describe(result); got != tt.want || result.Complete != tt.isComplete {
			t.Errorf("%s: got complete %t and\n%s\nwant %t and\n%s", tt.target, result.Complete, got, tt.isComplete, tt.want)
		}
	}
}

func TestReportOfOrderDemo(t *testing.T) {
	var report model.AnalysisResult
	text, err := os.ReadFile("../../tests/fixtures/expected/11-order-demo/impact.json")
	if err == nil {
		err = json.Unmarshal(text, &report)
	}
	if err != nil {
		t.Fatal(err)
	}
	in, diagnostics := readSample(t, "11-order-demo")
	got, err := Analyze(build(t, in), diagnostics, "column:CUSTOMERS.CUSTOMER_ID")
	if err != nil || !reflect.DeepEqual(got, report.Impact) {
		t.Errorf("got %+v and error %v, want %+v", got, err, report.Impact)
	}
}
