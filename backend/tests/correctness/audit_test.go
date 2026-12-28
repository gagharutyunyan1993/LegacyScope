// Package correctness measures how well LegacyScope understands RPGLE. Its
// scenarios are small projects with expectations that are derived from the
// documentation, never from the analysis. See docs/correctness-audit.md.
package correctness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/cli"
	"legacyscope/internal/model"
)

// result is what the analysis of one scenario gives.
type result struct {
	byKind      map[string]*metrics
	supported   counts  // diagnostics for supported code
	unsupported counts  // diagnostics for code that is not supported
	items       counts  // items of all impact results
	complete    answers // complete of all impact results
	differences []string
}

// counts are the numbers of right, additional and missing entries of a list.
type counts struct{ right, extra, missing int }

func (c *counts) add(other counts) {
	c.right += other.right
	c.extra += other.extra
	c.missing += other.missing
}

// TestAudit analyzes all scenarios. A difference between the result and the
// expectations is an error, unless the scenario names it as a known defect.
// A known defect that no longer occurs is an error, too. The metrics must be
// those of the documentation.
func TestAudit(t *testing.T) {
	scenarios := readScenarios(t)
	results := make([]result, len(scenarios))
	for i, s := range scenarios {
		results[i] = analyze(t, s)
	}
	for i, s := range scenarios {
		t.Run(s.name, func(t *testing.T) {
			var want []string
			for _, k := range s.known {
				want = append(want, k.differences...)
			}
			_, missing, extra := compareLists(want, results[i].differences)
			for _, text := range extra {
				t.Errorf("unexpected: %s", text)
			}
			for _, text := range missing {
				t.Errorf("a known difference is gone: %s", text)
			}
		})
	}
	checkDocumentation(t, tables(scenarios, results))
}

// analyze runs the command line for a scenario, without a target and with
// every target, and compares the reports with the expectations.
func analyze(t *testing.T, s *scenario) result {
	t.Helper()
	r := result{}
	differ := func(format string, args ...any) { r.differences = append(r.differences, fmt.Sprintf(format, args...)) }
	report, message := run(t, "analyze", s.directory())
	if report == nil {
		// Everything is missing, but the other scenarios can still be measured.
		differ("no report: %s", message)
		report = &model.AnalysisResult{}
	}
	if report.Impact != nil {
		differ("an impact without a target: %s", report.Impact.Target)
	}

	var found []diagnostic
	warnings := []model.Diagnostic{}
	for _, d := range report.Diagnostics {
		found = append(found, diagnostic{string(d.Code), placeOf(d)})
		if d.MayHideDependencies {
			warnings = append(warnings, d)
		}
	}
	right, missing, extra := compareLists(s.unsupported, found)
	r.unsupported = counts{right: right, missing: len(missing)}
	lost := missing
	right, missing, extra = compareLists(s.diagnostics, extra)
	r.supported = counts{right, len(extra), len(missing)}
	for _, d := range append(lost, missing...) {
		differ("missing diagnostic: %s", d)
	}
	for _, d := range extra {
		differ("extra diagnostic: %s", d)
	}

	var got []dependency
	for _, d := range report.Dependencies {
		if d.Resolution != model.ResolutionExact && d.Resolution != model.ResolutionAmbiguous {
			differ("unknown resolution %q: %s", d.Resolution, d.ID)
		}
		got = append(got, dependency{d.Source, string(d.Type), d.Target, place(d.Evidence), d.Resolution == model.ResolutionAmbiguous, d.AllColumns})
	}
	isWarned := func(evidence string) bool {
		return slices.ContainsFunc(warnings, func(d model.Diagnostic) bool { return covers(d, evidence) })
	}
	c := compareDependencies(s.dependencies, got, isWarned, message == "" && len(warnings) == 0)
	r.byKind = c.byKind
	r.differences = append(r.differences, c.differences...)

	for _, want := range s.impacts {
		withImpact, message := run(t, "impact", s.directory(), "--target", want.target)
		checked := checkImpact(want, withImpact, message)
		r.items.add(checked.items)
		r.complete.add(checked.complete)
		r.differences = append(r.differences, checked.differences...)
		if withImpact != nil && !isSameProject(report, withImpact) {
			differ("impact of %s: the rest of the report is not that of analyze", want.target)
		}
	}
	return r
}

// isSameProject says whether two reports are equal, apart from the impact.
func isSameProject(a, b *model.AnalysisResult) bool {
	first, second := *a, *b
	first.Impact, second.Impact = nil, nil
	return reflect.DeepEqual(first, second)
}

// run returns the report of a command. If the command fails, it returns the
// message instead.
func run(t *testing.T, args ...string) (*model.AnalysisResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cli.Run(args, &stdout, &stderr); code != 0 {
		return nil, strings.TrimSpace(stderr.String())
	}
	report := &model.AnalysisResult{}
	if err := json.Unmarshal(stdout.Bytes(), report); err != nil {
		t.Fatalf("%q: %v", args, err)
	}
	return report, ""
}

func place(l model.SourceLocation) string {
	if l.StartLine == l.EndLine {
		return fmt.Sprintf("%s:%d", l.File, l.StartLine)
	}
	return fmt.Sprintf("%s:%d-%d", l.File, l.StartLine, l.EndLine)
}

func placeOf(d model.Diagnostic) string {
	if d.Location == nil {
		return strings.TrimPrefix(d.FileID, "file:")
	}
	return place(*d.Location)
}

// covers says whether a diagnostic concerns a place or its whole file.
func covers(d model.Diagnostic, evidence string) bool {
	m := placePattern.FindStringSubmatch(evidence)
	if d.Location == nil {
		return d.FileID == "file:"+m[1]
	}
	var first, last int
	fmt.Sscan(m[2], &first)
	last = first
	fmt.Sscan(m[3], &last)
	return d.Location.File == m[1] && d.Location.StartLine <= last && d.Location.EndLine >= first
}

// tables returns the metrics in Markdown.
func tables(scenarios []*scenario, results []result) string {
	byCategory, byKind := map[string]*metrics{}, map[string]*metrics{}
	perCategory, passed := map[string]int{}, map[string]int{}
	var all metrics
	var supported, unsupported, items counts
	var complete answers
	for i, s := range scenarios {
		category := s.category()
		perCategory[category]++
		if len(results[i].differences) == 0 {
			passed[category]++
		}
		if byCategory[category] == nil {
			byCategory[category] = &metrics{}
		}
		for kind, m := range results[i].byKind {
			if byKind[kind] == nil {
				byKind[kind] = &metrics{}
			}
			byCategory[category].add(*m)
			byKind[kind].add(*m)
			all.add(*m)
		}
		supported.add(results[i].supported)
		unsupported.add(results[i].unsupported)
		items.add(results[i].items)
		complete.add(results[i].complete)
	}

	var b strings.Builder
	scenariosPassed := 0
	for _, n := range passed {
		scenariosPassed += n
	}
	quality := func(m metrics) string {
		return fmt.Sprintf("%d | %d | %d | %s | %s | %s", m.TP, m.FP, m.FN, m.precision(), m.recall(), m.f1())
	}
	b.WriteString("| Category | Scenarios | Without differences | TP | FP | FN | Precision | Recall | F1 |\n|---|---:|---:|---:|---:|---:|---:|---:|---:|\n")
	for _, category := range slices.Sorted(maps.Keys(byCategory)) {
		fmt.Fprintf(&b, "| `%s` | %d | %d | %s |\n", category, perCategory[category], passed[category], quality(*byCategory[category]))
	}
	fmt.Fprintf(&b, "| **All** | **%d** | **%d** | %s |\n", len(scenarios), scenariosPassed, quality(all))

	b.WriteString("\n| Type | TP | FP | FN | Precision | Recall | F1 |\n|---|---:|---:|---:|---:|---:|---:|\n")
	for _, kind := range slices.Sorted(maps.Keys(byKind)) {
		fmt.Fprintf(&b, "| `%s` | %s |\n", kind, quality(*byKind[kind]))
	}

	b.WriteString("\n| Kind of error | Dependencies |\n|---|---:|\n")
	for _, row := range []struct {
		name  string
		count int
	}{
		{"Wrong `EXACT`", all.WrongExact},
		{"Wrong `AMBIGUOUS`", all.WrongAmbiguous},
		{"Wrong `allColumns`", all.WrongColumns},
		{"Repeated at the same place", all.Repeated},
		{"Wrong owner", all.WrongOwner},
		{"Wrong evidence", all.WrongEvidence},
		{"Silent miss: no warning at the place", all.SilentMiss},
		{"Silent miss in a report without any warning", all.HiddenMiss},
	} {
		fmt.Fprintf(&b, "| %s | %d |\n", row.name, row.count)
	}

	b.WriteString("\n| Other results | Right | Additional | Missing or wrong |\n|---|---:|---:|---:|\n")
	for _, row := range []struct {
		name string
		counts
	}{
		{"Diagnostics for supported and damaged code", supported},
		{"Diagnostics for code that is not supported", unsupported},
		{"Items of the impact analysis", items},
	} {
		fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", row.name, row.right, row.extra, row.missing)
	}

	b.WriteString("\n| `complete` of the impact analysis | Results |\n|---|---:|\n")
	for _, row := range []struct {
		name  string
		count int
	}{
		{"Right", complete.right},
		{"Wrong `true`: something is missing without a warning", complete.wrongTrue},
		{"Wrong `false`: nothing is missing", complete.wrongFalse},
		{"No result for the target", complete.missing},
	} {
		fmt.Fprintf(&b, "| %s | %d |\n", row.name, row.count)
	}
	return b.String()
}

// checkDocumentation compares the metrics with those in the documentation, so
// that they cannot become outdated.
func checkDocumentation(t *testing.T, tables string) {
	t.Helper()
	t.Logf("metrics:\n%s", tables)
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "correctness-audit.md"))
	if err != nil {
		t.Fatal(err)
	}
	const start, end = "<!-- metrics: start -->\n", "<!-- metrics: end -->\n"
	_, rest, ok := strings.Cut(strings.ReplaceAll(string(text), "\r\n", "\n"), start)
	documented, _, ok2 := strings.Cut(rest, end)
	if !ok || !ok2 || strings.TrimSpace(documented) != strings.TrimSpace(tables) {
		t.Error("docs/correctness-audit.md contains other metrics; run this test with -v to see the current ones")
	}
}
