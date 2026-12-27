package integration

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/cli"
	"legacyscope/internal/model"
	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// The default suite runs the command line in the process of the tests, with
// small projects. The build tag integration changes both, see binary_test.go.
var (
	massSizes       = []int{1, 10}
	settlementSizes = []int{1, 32}

	execute = func(args ...string) (code int, stdout, stderr string, err error) {
		var out, messages bytes.Buffer
		code = cli.Run(args, &out, &messages)
		return code, out.String(), messages.String(), nil
	}
)

const damagedNotice = "warning: " + badFile + ": INVALID_ENCODING: contains a NUL byte\n"

func noError(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// create writes a project into a new directory.
func create(t testing.TB, files sources) string {
	t.Helper()
	root := tempdir.New(t)
	files.write(t, root, files.paths())
	return root
}

// succeed runs a command that must create a report. The standard error must
// contain exactly the given messages.
func succeed(t testing.TB, messages string, args ...string) string {
	t.Helper()
	code, stdout, stderr, err := execute(args...)
	noError(t, err)
	if code != 0 || stderr != messages {
		t.Fatalf("%q: got the exit code %d and %q", args, code, stderr)
	}
	return stdout
}

func parse(t testing.TB, report string) model.AnalysisResult {
	t.Helper()
	result, err := decode(report)
	noError(t, err)
	return result
}

// decode reads a report. The text must contain exactly one JSON value; only
// white space may follow it.
func decode(report string) (model.AnalysisResult, error) {
	var result model.AnalysisResult
	decoder := json.NewDecoder(strings.NewReader(report))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return result, fmt.Errorf("the report is not valid: %w", err)
	}
	// The decoder stops after the first value and would ignore everything else.
	end := decoder.InputOffset()
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return result, fmt.Errorf("something follows the report, which ends after %d bytes", end)
	}
	return result, nil
}

// expectation is a complete report. Dependencies have no numbers in it until
// number is called; until then, a path contains dependencies.
type expectation struct {
	files  sources
	result model.AnalysisResult
	impact map[string][]affected // by target
}

// affected is an expected item of the impact analysis.
type affected struct {
	id   string
	path []edge // from the target
}

// edge is a dependency without its number. In the generated projects, there is
// only one with this type between two entities.
type edge struct {
	source string
	kind   model.DependencyType
	target string
}

func expect(files sources) *expectation {
	return &expectation{files: files, result: model.NewAnalysisResult(version.Schema, version.Application), impact: map[string][]affected{}}
}

// at returns the lines of a text that a file contains once.
func (e *expectation) at(path, text string) model.SourceLocation {
	before, after, ok := strings.Cut(strings.ReplaceAll(e.files[path], "\r\n", "\n"), text)
	if !ok || strings.Contains(after, text) {
		panic(fmt.Sprintf("%s does not contain %q once", path, text))
	}
	start := strings.Count(before, "\n") + 1
	return model.SourceLocation{File: path, StartLine: start, EndLine: start + strings.Count(text, "\n")}
}

func (e *expectation) file(path string, role *model.SourceRole, status model.SourceStatus) {
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(e.files[path])))
	e.result.Files = append(e.result.Files, model.SourceFile{ID: "file:" + path, Path: path, Language: model.LanguageRPGLE, Role: role, Status: status, SHA256: &hash})
}

func (e *expectation) copybook(path string) {
	e.file(path, new(model.SourceRoleCopybook), model.SourceStatusParsed)
}

func (e *expectation) program(id, name, path string) {
	e.file(path, new(model.SourceRoleProgramSource), model.SourceStatusParsed)
	e.result.Programs = append(e.result.Programs, model.Program{ID: id, Name: name, FileID: new("file:" + path)})
}

// amount is the variable for the result of the SELECT.
func (e *expectation) amount(id, owner, path string) {
	e.result.Variables = append(e.result.Variables, model.Variable{ID: id, Name: "AMOUNT", Kind: model.VariableKindVariable, DataType: new("packed(11:2)"), OwnerID: owner, Location: e.at(path, declareAmount)})
}

// orders is the only table.
func (e *expectation) orders() {
	e.result.Tables = []model.DatabaseTable{{ID: "table:ORDERS", Name: "ORDERS"}}
	e.result.Columns = []model.DatabaseColumn{{ID: "column:ORDERS.AMOUNT", Name: "AMOUNT", TableID: "table:ORDERS"}, {ID: "column:ORDERS.ID", Name: "ID", TableID: "table:ORDERS"}}
}

func (e *expectation) depends(d edge, resolution model.Resolution, path, statement string) {
	e.result.Dependencies = append(e.result.Dependencies, model.Dependency{Source: d.source, Target: d.target, Type: d.kind, Resolution: resolution, Evidence: e.at(path, statement)})
}

// selects are the dependencies of the SELECT statement: the table and the
// column in the list are read, the column in the condition is only used.
func (e *expectation) selects(source, path, statement string) {
	for _, d := range []edge{{source, model.DependencyReads, "table:ORDERS"}, {source, model.DependencyReads, "column:ORDERS.AMOUNT"}, {source, model.DependencyReferences, "column:ORDERS.ID"}} {
		e.depends(d, model.ResolutionExact, path, statement)
	}
}

// damage adds what the file without text changes: a file and a diagnostic.
func (e *expectation) damage() {
	if _, ok := e.files[badFile]; !ok {
		return
	}
	e.file(badFile, nil, model.SourceStatusFailed)
	e.result.Diagnostics = append(e.result.Diagnostics, model.Diagnostic{Severity: model.SeverityError, Code: model.DiagnosticInvalidEncoding, MayHideDependencies: true, FileID: "file:" + badFile})
}

// number sorts all lists as the data model says and numbers the dependencies
// and diagnostics.
func (e *expectation) number() *expectation {
	r := &e.result
	slices.SortFunc(r.Files, func(a, b model.SourceFile) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(r.Programs, func(a, b model.Program) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(r.Procedures, func(a, b model.Procedure) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(r.Variables, func(a, b model.Variable) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(r.Dependencies, func(a, b model.Dependency) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Type, b.Type), cmp.Compare(a.Target, b.Target))
	})
	slices.SortFunc(r.Diagnostics, func(a, b model.Diagnostic) int { return cmp.Compare(a.FileID, b.FileID) }) // one per file
	for i := range r.Dependencies {
		r.Dependencies[i].ID = fmt.Sprintf("dep:%d", i+1)
	}
	for i := range r.Diagnostics {
		r.Diagnostics[i].ID = fmt.Sprintf("diag:%d", i+1)
	}
	return e
}

// withImpact returns the expected report for a target.
func (e *expectation) withImpact(target string) model.AnalysisResult {
	numbers := map[edge]string{}
	for _, d := range e.result.Dependencies {
		numbers[edge{d.Source, d.Type, d.Target}] = d.ID
	}
	items := []model.ImpactItem{}
	for _, a := range e.impact[target] {
		path := []string{}
		for _, d := range a.path {
			if numbers[d] == "" {
				panic(fmt.Sprintf("there is no dependency %v", d))
			}
			path = append(path, numbers[d])
		}
		items = append(items, model.ImpactItem{EntityID: a.id, Distance: len(path), Path: path})
	}
	slices.SortFunc(items, func(a, b model.ImpactItem) int {
		return cmp.Or(cmp.Compare(a.Distance, b.Distance), cmp.Compare(a.EntityID, b.EntityID))
	})
	_, isDamaged := e.files[badFile]
	result := e.result
	result.Impact = &model.ImpactResult{Target: target, Complete: !isDamaged, Items: items}
	return result
}

// messages returns the expected standard error of a successful run.
func (e *expectation) messages() string {
	if _, isDamaged := e.files[badFile]; isDamaged {
		return damagedNotice
	}
	return ""
}

// check runs the analysis alone and with every target, and compares the
// complete reports. It returns them, the one without a target first.
func (e *expectation) check(t testing.TB, root string) []string {
	t.Helper()
	report := succeed(t, e.messages(), "analyze", root)
	compare(t, "analyze", parse(t, report), e.result)
	reports := []string{report}
	for _, target := range e.targets() {
		report := succeed(t, e.messages(), "impact", root, "--target", target)
		compare(t, target, parse(t, report), e.withImpact(target))
		reports = append(reports, report)
	}
	return reports
}

func (e *expectation) targets() []string {
	var targets []string
	for target := range e.impact {
		targets = append(targets, target)
	}
	slices.Sort(targets)
	return targets
}

// reject checks that targets are not in the project.
func (e *expectation) reject(t testing.TB, root string, targets ...string) {
	t.Helper()
	for _, target := range targets {
		code, stdout, stderr, err := execute("impact", root, "--target", target)
		noError(t, err)
		want := e.messages() + `legacyscope: cannot analyze the impact: the target "` + target + `" does not exist`
		if code != 1 || stdout != "" || !strings.HasPrefix(stderr, want) {
			t.Errorf("%s: got the exit code %d, a report of %d bytes and %q", target, code, len(stdout), stderr)
		}
	}
}

// compare reports the first difference of each list. The texts of diagnostics
// are not defined in the data model, so only what they name is checked.
func compare(t testing.TB, name string, got, want model.AnalysisResult) {
	t.Helper()
	got.Diagnostics = slices.Clone(got.Diagnostics)
	for i := range got.Diagnostics {
		d := &got.Diagnostics[i]
		if d.Message == "" || d.Code == model.DiagnosticAmbiguousReference && !(strings.Contains(d.Message, `"POSTENTRY"`) && strings.Contains(d.Message, "2 programs")) {
			t.Errorf("%s: got the message %q", name, d.Message)
		}
		d.Message = ""
	}
	compareLists(t, name+": files", got.Files, want.Files)
	compareLists(t, name+": programs", got.Programs, want.Programs)
	compareLists(t, name+": procedures", got.Procedures, want.Procedures)
	compareLists(t, name+": variables", got.Variables, want.Variables)
	compareLists(t, name+": tables", got.Tables, want.Tables)
	compareLists(t, name+": columns", got.Columns, want.Columns)
	compareLists(t, name+": dependencies", got.Dependencies, want.Dependencies)
	compareLists(t, name+": diagnostics", got.Diagnostics, want.Diagnostics)
	if got.Impact != nil && want.Impact != nil {
		compareLists(t, name+": items", got.Impact.Items, want.Impact.Items)
	}
	if !t.Failed() && !reflect.DeepEqual(got, want) {
		got.Files, got.Programs, got.Procedures, got.Variables, got.Dependencies = nil, nil, nil, nil, nil
		t.Errorf("%s: got another report: %s", name, toJSON(got))
	}
}

func compareLists[T any](t testing.TB, name string, got, want []T) {
	t.Helper()
	for i := range min(len(got), len(want)) {
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Errorf("%s: number %d is\n%s, not\n%s", name, i+1, toJSON(got[i]), toJSON(want[i]))
			break
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: got %d, want %d", name, len(got), len(want))
	}
}

func toJSON(v any) string {
	text, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(text)
}

// counts are the control numbers of a report.
type counts struct {
	Files, Programs, Procedures, Variables, Tables, Columns, ExactCalls, AmbiguousCalls, Includes, Reads, References, Dependencies, Diagnostics int
}

func countsOf(r model.AnalysisResult) counts {
	c := counts{Files: len(r.Files), Programs: len(r.Programs), Procedures: len(r.Procedures), Variables: len(r.Variables), Tables: len(r.Tables), Columns: len(r.Columns), Dependencies: len(r.Dependencies), Diagnostics: len(r.Diagnostics)}
	for _, d := range r.Dependencies {
		switch {
		case d.Type == model.DependencyCalls && d.Resolution == model.ResolutionAmbiguous:
			c.AmbiguousCalls++
		case d.Resolution != model.ResolutionExact:
			// Only calls are ambiguous here, so another one makes the sum wrong.
		case d.Type == model.DependencyCalls:
			c.ExactCalls++
		case d.Type == model.DependencyIncludes:
			c.Includes++
		case d.Type == model.DependencyReads:
			c.Reads++
		case d.Type == model.DependencyReferences:
			c.References++
		}
	}
	return c
}

// distances returns how many items have the distance 0, 1, 2 and so on.
func distances(r model.AnalysisResult) []int {
	var found []int
	for _, item := range r.Impact.Items {
		for len(found) <= item.Distance {
			found = append(found, 0)
		}
		found[item.Distance]++
	}
	return found
}

func readFile(t testing.TB, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	noError(t, err)
	return string(text)
}
