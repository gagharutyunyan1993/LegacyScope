package graph

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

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

// readSample does what the pipeline will do before the graph.
func readSample(t testing.TB, scenario string) Input {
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
	return Input{Files: p.Files, Programs: p.Programs, Procedures: p.Procedures, Variables: p.Variables, Tables: p.Tables, Columns: p.Columns, Dependencies: p.Dependencies}
}

func TestSamples(t *testing.T) {
	want := map[string][3]int{ // nodes, edges and nodes without edges
		"01-basic": {21, 0, 21}, "02-procedures": {19, 6, 13}, "03-program-calls": {19, 6, 13}, "04-copybooks": {30, 11, 17}, "05-embedded-sql": {36, 34, 11}, "06-native-files": {21, 12, 7},
		"07-dynamic-references": {14, 3, 9}, "08-circular-dependencies": {20, 8, 14}, "09-unsupported-syntax": {16, 6, 8}, "10-ambiguous-references": {38, 18, 19}, "11-order-demo": {11, 6, 4},
	}
	entries, err := os.ReadDir(samplesDir)
	if err != nil {
		t.Fatal(err)
	}
	total, compared := map[string]int{}, 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		compared++
		in := readSample(t, entry.Name())
		g := build(t, in)
		isolated, pairs := 0, map[[2]string]bool{}
		for _, id := range nodesOf(in) {
			if _, ok := g.Node(id); !ok {
				t.Errorf("%s: %s is missing", entry.Name(), id)
			}
			incoming, outgoing := len(g.Incoming(id)), len(g.Outgoing(id))
			total["incoming"] += incoming
			total["outgoing"] += outgoing
			if incoming > 0 {
				total["nodes with incoming"]++
			}
			if outgoing > 0 {
				total["nodes with outgoing"]++
			}
			if incoming+outgoing == 0 {
				isolated++
			}
		}
		for _, d := range in.Dependencies {
			if file := fileOfSource(in, d.Source); d.Evidence.File != file {
				t.Errorf("%s: %s has evidence in %q, but its source is in %q", entry.Name(), d.ID, d.Evidence.File, file)
			}
			found, _ := g.Dependency(d.ID)
			if found != d || !slices.Contains(g.Outgoing(d.Source), d) || !slices.Contains(g.Incoming(d.Target), d) {
				t.Errorf("%s: %+v is not found everywhere", entry.Name(), d)
			}
			pairs[[2]string{d.Source, d.Target}] = true
			total[string(d.Type)]++
			if d.Source == d.Target {
				total["to itself"]++
			}
			if d.Resolution == model.ResolutionAmbiguous {
				total["ambiguous"]++
			}
			if d.AllColumns {
				total["all columns"]++
			}
		}
		if got := [3]int{g.NodeCount(), g.EdgeCount(), isolated}; got != want[entry.Name()] {
			t.Errorf("%s: got %v, want %v", entry.Name(), got, want[entry.Name()])
		}
		total["nodes"] += g.NodeCount()
		total["edges"] += g.EdgeCount()
		total["isolated"] += isolated
		total["pairs"] += len(pairs)
	}
	wantTotal := map[string]int{
		"nodes": 245, "edges": 110, "isolated": 136, "incoming": 110, "outgoing": 110, "pairs": 96, "nodes with outgoing": 32, "nodes with incoming": 93, "to itself": 1, "ambiguous": 10, "all columns": 16,
		"CALLS": 35, "INCLUDES": 13, "READS": 21, "WRITES": 4, "UPDATES": 5, "DELETES": 4, "REFERENCES": 28,
	}
	if compared != len(want) || fmt.Sprint(total) != fmt.Sprint(wantTotal) {
		t.Errorf("got %v in %d projects, want %v", total, compared, wantTotal)
	}
}

// edgesBetween returns the numbers and lines of the edges, as both directions
// give them.
func edgesBetween(t *testing.T, g *Graph, source, target string) string {
	t.Helper()
	find := func(list []model.Dependency) string {
		var found []string
		for _, d := range list {
			if d.Source == source && d.Target == target {
				found = append(found, fmt.Sprintf("%s %s %s %d", d.ID, d.Type, d.Resolution, d.Evidence.StartLine))
			}
		}
		return strings.Join(found, ", ")
	}
	outgoing, incoming := find(g.Outgoing(source)), find(g.Incoming(target))
	if outgoing != incoming {
		t.Errorf("%s to %s: outgoing %q, but incoming %q", source, target, outgoing, incoming)
	}
	return outgoing
}

func TestEdgesOfSamples(t *testing.T) {
	for _, tt := range []struct{ name, scenario, source, target, want string }{
		{"parallel edges", "03-program-calls", "program:ORDER", "program:PAYMENT", "dep:3 CALLS EXACT 38, dep:4 CALLS EXACT 39"},
		{"call of itself", "08-circular-dependencies", "procedure:REORDER.ORDERPARTS", "procedure:REORDER.ORDERPARTS", "dep:3 CALLS EXACT "},
		{"cycle 1", "08-circular-dependencies", "program:REORDER", "program:ORDALLOC", "dep:7 CALLS EXACT "},
		{"cycle 2", "08-circular-dependencies", "program:ORDALLOC", "program:STOCKCHK", "dep:4 CALLS EXACT "},
		{"cycle 3", "08-circular-dependencies", "program:STOCKCHK", "program:REORDER", "dep:8 CALLS EXACT "},
		{"ambiguous call 1", "10-ambiguous-references", "program:BILLING", "program:PAYMENT@liba/PAYMENT.rpgle", "dep:3 CALLS AMBIGUOUS "},
		{"ambiguous call 2", "10-ambiguous-references", "program:BILLING", "program:PAYMENT@libb/PAYMENT.rpgle", "dep:4 CALLS AMBIGUOUS "},
	} {
		got := edgesBetween(t, build(t, readSample(t, tt.scenario)), tt.source, tt.target)
		if got != tt.want && !(strings.HasSuffix(tt.want, " ") && strings.HasPrefix(got, tt.want) && !strings.Contains(got, ",")) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestOrderDemo(t *testing.T) {
	g := build(t, readSample(t, "11-order-demo"))
	owner, _ := g.Owner("procedure:ORDER.NOTIFYCUSTOMER")
	for _, tt := range []struct{ name, got, want string }{
		{"outgoing of ORDER", ids(g.Outgoing("program:ORDER")), "2 3 4 5 6"},
		{"incoming of INVOICE", ids(g.Incoming("program:INVOICE")), "1"},
		{"incoming of NAME", ids(g.Incoming("column:CUSTOMERS.NAME")), "4"},
		{"incoming of CUSTOMERS", ids(g.Incoming("table:CUSTOMERS")), "5"},
		{"columns", strings.Join(g.Columns("table:CUSTOMERS"), " "), "column:CUSTOMERS.CUSTOMER_ID column:CUSTOMERS.NAME"},
		{"procedures", strings.Join(g.Procedures("program:ORDER"), " "), "procedure:ORDER.NOTIFYCUSTOMER"},
		{"owner", owner, "program:ORDER"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, tt.got, tt.want)
		}
	}
}
