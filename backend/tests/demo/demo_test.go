// Package demo analyzes the demo project in demos/northstar-parts with the
// command line. The expectations are written by hand: testdata/dependencies.txt
// and the documents of the project itself.
package demo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"legacyscope/internal/cli"
	"legacyscope/internal/model"
	"legacyscope/internal/tempdir"
)

var (
	project = filepath.Join("..", "..", "..", "demos", "northstar-parts")
	sources = filepath.Join(project, "src")
)

// projectName is the name in the commands of the README.
const projectName = "Northstar Parts"

// step is a dependency without its number.
type step struct {
	source, kind, target, evidence string // written as in dependencies.txt
	resolution                     model.Resolution
	allColumns                     bool
}

// exact returns an expected dependency. Nothing in the project is ambiguous or
// uses columns that it does not name.
func exact(source, kind, target, evidence string) step {
	return step{source, kind, target, evidence, model.ResolutionExact, false}
}

// analyze runs the command line, which must succeed without a warning. An
// impact must be there if the command asks for it, and only then.
func analyze(t *testing.T, args ...string) *model.AnalysisResult {
	t.Helper()
	var out, messages bytes.Buffer
	if code := cli.Run(args, &out, &messages); code != 0 || messages.Len() > 0 {
		t.Fatalf("%q: exit code %d, %s", args, code, &messages)
	}
	report, err := decode(out.String())
	if err != nil {
		t.Fatalf("%q: %v", args, err)
	}
	if (report.Impact != nil) != (args[0] == "impact") {
		t.Fatalf("%q: got the impact %+v", args, report.Impact)
	}
	numbers := map[string]bool{}
	for _, d := range report.Dependencies {
		if numbers[d.ID] {
			t.Errorf("%q: there are several dependencies %s", args, d.ID)
		}
		numbers[d.ID] = true
	}
	return report
}

// decode reads a report. The text must contain exactly one JSON value; only
// white space may follow it.
func decode(text string) (*model.AnalysisResult, error) {
	report := &model.AnalysisResult{}
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(report); err != nil {
		return nil, fmt.Errorf("the report is not valid: %w", err)
	}
	// The decoder stops after the first value and would ignore everything else.
	end := decoder.InputOffset()
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return nil, fmt.Errorf("something follows the report, which ends after %d bytes", end)
	}
	return report, nil
}

// read returns a document of the project.
func read(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// stepOf returns a dependency of a report in the form of the expectations.
func stepOf(d model.Dependency) step {
	evidence := fmt.Sprintf("%s:%d", d.Evidence.File, d.Evidence.StartLine)
	if d.Evidence.EndLine != d.Evidence.StartLine {
		evidence += fmt.Sprintf("-%d", d.Evidence.EndLine)
	}
	return step{d.Source, string(d.Type), d.Target, evidence, d.Resolution, d.AllColumns}
}

// sameElements reports the differences between two lists in any order.
func sameElements[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()
	count := map[T]int{}
	for _, x := range got {
		count[x]++
	}
	for _, x := range want {
		count[x]--
	}
	for x, n := range count {
		if n > 0 {
			t.Errorf("unexpected %s: %v", what, x)
		} else if n < 0 {
			t.Errorf("missing %s: %v", what, x)
		}
	}
}

func TestProject(t *testing.T) {
	report := analyze(t, "analyze", sources)
	for _, d := range report.Diagnostics {
		t.Errorf("diagnostic: %s %s", d.Code, d.Message)
	}

	var files, programs, procedures []string
	for _, f := range report.Files {
		role := "unknown"
		if f.Role != nil {
			role = string(*f.Role)
		}
		files = append(files, f.Path+" "+role+" "+string(f.Status))
	}
	sameElements(t, "file", files, []string{
		"BOOKORDER.sqlrpgle PROGRAM_SOURCE PARSED",
		"CREDITCHK.sqlrpgle PROGRAM_SOURCE PARSED",
		"EDI850.sqlrpgle PROGRAM_SOURCE PARSED",
		"EDIIMPORT.rpgle PROGRAM_SOURCE PARSED",
		"HOLDORDER.sqlrpgle PROGRAM_SOURCE PARSED",
		"LIMITRPT.sqlrpgle PROGRAM_SOURCE PARSED",
		"NIGHTRUN.rpgle PROGRAM_SOURCE PARSED",
		"ORDENTRY.rpgle PROGRAM_SOURCE PARSED",
		"RECHECK.sqlrpgle PROGRAM_SOURCE PARSED",
		"RESERVE.sqlrpgle PROGRAM_SOURCE PARSED",
		"credit.rpgleinc COPYBOOK PARSED",
		"orders.rpgleinc COPYBOOK PARSED",
	})
	for _, p := range report.Programs {
		programs = append(programs, p.ID)
		if p.External {
			t.Errorf("%s is external", p.ID)
		}
	}
	sameElements(t, "program", programs, []string{
		"program:BOOKORDER", "program:CREDITCHK", "program:EDI850", "program:EDIIMPORT", "program:HOLDORDER",
		"program:LIMITRPT", "program:NIGHTRUN", "program:ORDENTRY", "program:RECHECK", "program:RESERVE",
	})
	for _, p := range report.Procedures {
		procedures = append(procedures, p.ID)
		if p.External {
			t.Errorf("%s is external", p.ID)
		}
	}
	sameElements(t, "procedure", procedures, []string{
		"procedure:BOOKORDER.SAVESTATUS", "procedure:CREDITCHK.LOADLIMIT", "procedure:EDI850.REMOVEMESSAGE",
		"procedure:ORDENTRY.DESCRIBE", "procedure:RECHECK.RELEASEORDER",
	})
}

func TestDependencies(t *testing.T) {
	var want []step
	for line := range strings.Lines(read(t, filepath.Join("testdata", "dependencies.txt"))) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, " | ")
		if len(parts) != 4 {
			t.Fatalf("wrong line %q", line)
		}
		want = append(want, exact(parts[0], parts[1], parts[2], parts[3]))
	}

	var got []step
	kinds := map[model.DependencyType]bool{}
	for _, d := range analyze(t, "analyze", sources).Dependencies {
		got = append(got, stepOf(d))
		kinds[d.Type] = true
	}
	sameElements(t, "dependency", got, want)

	// The demo project shows every type of dependency.
	sameElements(t, "type", slices.Collect(maps.Keys(kinds)), []model.DependencyType{
		"CALLS", "DELETES", "INCLUDES", "READS", "REFERENCES", "UPDATES", "WRITES",
	})
}

// item is an affected entity with its complete path from the target.
type item struct {
	entity   string
	distance int
	path     []step
}

var (
	itemLine = regexp.MustCompile("^\\| (\\d+) \\| `([^`]+)` \\| (contains|[A-Z]+) `([^`]+)` \\| (.*?) ?\\|$")
	linkText = regexp.MustCompile(`^\[([^\]]+)\]\(src/([^)]+)\)$`)
)

// readImpact returns the tables of expected-impact.md by target. Each row names
// only the previous step, so the paths are put together here.
func readImpact(t *testing.T) map[string][]item {
	t.Helper()
	_, text, _ := strings.Cut(read(t, filepath.Join(project, "expected-impact.md")), "\n## ")
	result := map[string][]item{}
	for section := range strings.SplitSeq(text, "\n## ") {
		target, body, _ := strings.Cut(section, "\n")
		paths := map[string][]step{target: nil}
		items := []item{}
		for line := range strings.Lines(body) {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| Distance") {
				continue
			}
			m := itemLine.FindStringSubmatch(line)
			if m == nil {
				t.Fatalf("%s: wrong row %s", target, line)
			}
			entity, reason, previous := m[2], m[3], m[4]
			before, isKnown := paths[previous]
			if !isKnown {
				t.Fatalf("%s: %s follows %s, which is not above it", target, entity, previous)
			}
			evidence := evidenceOf(t, m[5])
			path := slices.Clone(before)
			if reason != "contains" {
				path = append(path, exact(entity, reason, previous, evidence))
			} else if len(path) > 0 && path[len(path)-1].evidence != evidence || len(path) == 0 && evidence != "" {
				t.Errorf("%s: %s has other evidence than its procedure", target, entity)
			}
			distance, _ := strconv.Atoi(m[1])
			if distance != len(path) {
				t.Errorf("%s: %s has the distance %d, but %d steps", target, entity, distance, len(path))
			}
			paths[entity] = path
			items = append(items, item{entity, distance, path})
		}
		result[target] = items
	}
	return result
}

// evidenceOf returns the place that a link names, for example "A.rpgle:5-6" for
// [A.rpgle:5-6](src/A.rpgle#L5-L6). Text and address must agree.
func evidenceOf(t *testing.T, link string) string {
	t.Helper()
	if link == "" {
		return ""
	}
	m := linkText.FindStringSubmatch(link)
	if m == nil {
		t.Fatalf("wrong link %s", link)
	}
	file, lines, _ := strings.Cut(m[1], ":")
	if address := file + "#L" + strings.Replace(lines, "-", "-L", 1); address != m[2] {
		t.Errorf("the link %s leads to other lines", link)
	}
	return m[1]
}

// mainTarget is the change that the project is about.
const mainTarget = "column:CUSTOMERS.CREDIT_LIMIT"

// These numbers were given with the task, before the project existed.
var targets = []struct {
	target          string
	items, distance int
}{
	{mainTarget, 9, 4},
	{"program:CREDITCHK", 6, 3},
	{"procedure:CREDITCHK.LOADLIMIT", 7, 3},
	{"column:STOCK.AVAILABLE", 5, 4},
	{"file:credit.rpgleinc", 6, 3},
	{"program:EDIIMPORT", 0, 0},
}

func TestImpact(t *testing.T) {
	expected := readImpact(t)
	document := read(t, filepath.Join(project, "expected-impact.md"))
	plain := analyze(t, "analyze", sources)
	named := analyze(t, "analyze", sources, "--name", projectName)
	checkName(t, plain, "")
	checkName(t, named, projectName)
	if !reflect.DeepEqual(withoutName(plain), withoutName(named)) {
		t.Error("the name of the project changes the analysis")
	}

	for _, tt := range targets {
		t.Run(tt.target, func(t *testing.T) {
			want, isThere := expected[tt.target]
			delete(expected, tt.target)
			if !isThere || len(want) != tt.items || tt.items > 0 && want[tt.items-1].distance != tt.distance {
				t.Errorf("the document has other items: %v", want)
			}
			if row := fmt.Sprintf("| `%s` | %d | %d |\n", tt.target, tt.items, tt.distance); !strings.Contains(document, row) {
				t.Errorf("the document does not contain %s", row)
			}
			plainImpact := analyze(t, "impact", sources, "--target", tt.target)
			checkImpact(t, plainImpact, plain, tt.target, want)
			namedImpact := analyze(t, "impact", sources, "--name", projectName, "--target", tt.target)
			checkImpact(t, namedImpact, named, tt.target, want)
			if !reflect.DeepEqual(withoutName(plainImpact), withoutName(namedImpact)) {
				t.Error("the name of the project changes the result")
			}
		})
	}
	for target := range expected {
		t.Errorf("%s is not checked", target)
	}
}

// checkImpact compares the complete report of an impact analysis. Apart from the
// impact, it must be the report of analyze.
func checkImpact(t *testing.T, report, analysis *model.AnalysisResult, target string, want []item) {
	t.Helper()
	rest := *report
	rest.Impact = nil
	if !reflect.DeepEqual(&rest, analysis) {
		t.Errorf("%s: the rest of the report is not that of analyze", target)
	}
	if report.Impact.Target != target || !report.Impact.Complete {
		t.Errorf("%s: got the target %s, complete %v", target, report.Impact.Target, report.Impact.Complete)
	}
	dependencies := map[string]step{}
	for _, d := range report.Dependencies {
		dependencies[d.ID] = stepOf(d)
	}
	got := []item{}
	for _, i := range report.Impact.Items {
		path := []step(nil)
		for _, id := range i.Path {
			d, isKnown := dependencies[id]
			if !isKnown {
				t.Errorf("%s: %s has the unknown dependency %s", target, i.EntityID, id)
			}
			path = append(path, d)
		}
		got = append(got, item{i.EntityID, i.Distance, path})
	}
	for n := range max(len(got), len(want)) {
		if g, w := at(got, n), at(want, n); g.entity != w.entity || g.distance != w.distance || !slices.Equal(g.path, w.path) {
			t.Errorf("%s: item %d is different\ngot  %v\nwant %v", target, n+1, g, w)
		}
	}
}

// checkName compares the name of the project; it is empty if there is none.
func checkName(t *testing.T, report *model.AnalysisResult, want string) {
	t.Helper()
	if got := report.Project.Name; (got != nil) != (want != "") || got != nil && *got != want {
		t.Errorf("got the project %+v instead of %q", report.Project, want)
	}
}

func withoutName(report *model.AnalysisResult) model.AnalysisResult {
	result := *report
	result.Project.Name = nil
	return result
}

func at(items []item, n int) item {
	if n < len(items) {
		return items[n]
	}
	return item{}
}

// TestAllTargets analyzes every entity that can be a target. The two numbers come
// from the review of the project, in which an independent program followed the
// dependencies.
func TestAllTargets(t *testing.T) {
	analysis := analyze(t, "analyze", sources)
	var all []string
	for _, f := range analysis.Files {
		if f.Role != nil && *f.Role == model.SourceRoleCopybook {
			all = append(all, f.ID)
		}
	}
	for _, p := range analysis.Programs {
		all = append(all, p.ID)
	}
	for _, p := range analysis.Procedures {
		all = append(all, p.ID)
	}
	for _, table := range analysis.Tables {
		all = append(all, table.ID)
	}
	for _, c := range analysis.Columns {
		all = append(all, c.ID)
	}
	items := 0
	for _, target := range all {
		report := analyze(t, "impact", sources, "--name", projectName, "--target", target)
		if report.Impact.Target != target || !report.Impact.Complete {
			t.Errorf("%s: got %+v", target, report.Impact)
		}
		items += len(report.Impact.Items)
	}
	if len(all) != 44 || items != 195 {
		t.Errorf("got %d targets and %d items", len(all), items)
	}
}

// TestDictionary compares the tables and columns that the code uses with the
// data dictionary, so neither of them can be forgotten there.
func TestDictionary(t *testing.T) {
	column := regexp.MustCompile("^\\| `([A-Z_]+)` \\| `([A-Z]+(?:\\([0-9,]+\\))?)` \\| ")
	var want []string
	table := ""
	for line := range strings.Lines(read(t, filepath.Join(project, "data-dictionary.md"))) {
		if name, isTable := strings.CutPrefix(strings.TrimSpace(line), "## "); isTable {
			table = name
			want = append(want, "table:"+table)
		} else if m := column.FindStringSubmatch(line); m != nil {
			want = append(want, "column:"+table+"."+m[1])
		}
	}
	report := analyze(t, "analyze", sources)
	var got []string
	for _, t := range report.Tables {
		got = append(got, t.ID)
	}
	for _, c := range report.Columns {
		got = append(got, c.ID)
	}
	sameElements(t, "table or column", got, want)
	if len(report.Tables) != 5 {
		t.Errorf("got %d tables", len(report.Tables))
	}
}

// TestCommands runs the commands of the README as they are, in backend/, and
// compares the complete results.
func TestCommands(t *testing.T) {
	want := readImpact(t)[mainTarget]
	plain := analyze(t, "analyze", sources)
	readme := strings.ReplaceAll(read(t, filepath.Join(project, "README.md")), "\\\n", " ")
	t.Chdir(filepath.Join("..", ".."))
	word := regexp.MustCompile(`"([^"]*)"|\S+`)
	var reports []*model.AnalysisResult
	for _, block := range strings.Split(readme, "```bash\n")[1:] {
		block, _, _ = strings.Cut(block, "```")
		arguments, isKnown := strings.CutPrefix(strings.TrimSpace(block), "go run ./cmd/legacyscope ")
		if !isKnown || strings.Contains(arguments, "\n") {
			t.Fatalf("unknown command %q", block)
		}
		var args []string
		for _, m := range word.FindAllStringSubmatch(arguments, -1) {
			if m[1] != "" {
				args = append(args, m[1])
			} else {
				args = append(args, m[0])
			}
		}
		reports = append(reports, analyze(t, args...))
	}
	if len(reports) != 2 || reports[0].Impact != nil || reports[1].Impact == nil {
		t.Fatalf("the README has other commands: %d", len(reports))
	}
	checkName(t, reports[0], projectName)
	if !reflect.DeepEqual(withoutName(reports[0]), *plain) {
		t.Error("the README analyzes another project")
	}
	checkImpact(t, reports[1], reports[0], mainTarget, want)
	if len(want) != 9 {
		t.Errorf("the document has %d items", len(want))
	}
}

// TestSourcesAreUnchanged compares all files of the project before and after
// the analysis, also after attempts to write a report over each source.
func TestSourcesAreUnchanged(t *testing.T) {
	// The original must not be in danger, whatever the program does.
	copied := filepath.Join(tempdir.New(t), "src")
	if err := os.CopyFS(copied, os.DirFS(sources)); err != nil {
		t.Fatal(err)
	}
	original := readTree(t, sources)
	if len(original) != 12 {
		t.Errorf("got %d files", len(original))
	}
	analyze(t, "analyze", sources)
	analyze(t, "impact", sources, "--target", mainTarget)
	if after := readTree(t, sources); !maps.Equal(original, after) {
		t.Error("the analysis has changed the project")
	}

	for path := range original {
		var out, messages bytes.Buffer
		code := cli.Run([]string{"analyze", copied, "--output", filepath.Join(copied, path), "--overwrite"}, &out, &messages)
		if code != 1 || !strings.Contains(messages.String(), "it is an analyzed source file") {
			t.Errorf("%s: exit code %d, %s", path, code, &messages)
		}
	}
	if after := readTree(t, copied); !maps.Equal(original, after) {
		t.Error("a report has replaced a source")
	}
}

// readTree returns the content of all files in a directory.
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		text, err := os.ReadFile(filepath.Join(root, path))
		files[path] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}
