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
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/cli"
	"legacyscope/internal/model"
)

// result is what the analysis of one scenario gives.
type result struct {
	byKind      map[string]*metrics
	supported   counts // diagnostics for supported code
	unsupported counts // diagnostics for code that is not supported
	items       counts // items of all impact results
	complete    counts // complete of all impact results
	falsely     int    // results that promise to be complete, but are not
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
		got = append(got, dependency{d.Source, string(d.Type), d.Target, place(d.Evidence), d.Resolution == model.ResolutionAmbiguous, d.AllColumns})
	}
	isWarned := func(evidence string) bool {
		return slices.ContainsFunc(warnings, func(d model.Diagnostic) bool { return covers(d, evidence) })
	}
	c := compareDependencies(s.dependencies, got, isWarned, message == "" && len(warnings) == 0)
	r.byKind = c.byKind
	r.differences = append(r.differences, c.differences...)

	for _, want := range s.impacts {
		report, message := run(t, "impact", s.directory(), "--target", want.target)
		if report == nil {
			// The target is not in the project, so all items are missing.
			differ("impact of %s: %s", want.target, message)
			r.items.missing += len(want.items)
			r.complete.missing++
			continue
		}
		var items []item
		for _, i := range report.Impact.Items {
			items = append(items, item{i.Distance, i.EntityID})
			if err := checkPath(report, i); err != nil {
				differ("impact of %s: %v", want.target, err)
			}
		}
		right, missing, extra := compareLists(want.items, items)
		r.items.add(counts{right, len(extra), len(missing)})
		for _, i := range missing {
			differ("impact of %s: missing item: %s", want.target, i)
		}
		for _, i := range extra {
			differ("impact of %s: extra item: %s", want.target, i)
		}
		if report.Impact.Complete == want.complete {
			r.complete.right++
		} else {
			r.complete.missing++
			if report.Impact.Complete {
				r.falsely++
			}
			differ("impact of %s: %s", want.target, completeness(report.Impact.Complete))
		}
	}
	return r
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

// checkPath follows the path of an item from the target to the entity with
// nothing but the dependencies of the report.
func checkPath(report *model.AnalysisResult, i model.ImpactItem) error {
	owners := map[string]string{}
	for _, p := range report.Procedures {
		if p.OwnerID != nil {
			owners[p.ID] = *p.OwnerID
		}
	}
	// A change of the target is also a change of its parts. The identifier of
	// a column starts with the key of its table.
	target := report.Impact.Target
	isStart := func(d model.Dependency) bool {
		table, isTable := strings.CutPrefix(d.Target, "table:")
		column, isColumn := strings.CutPrefix(target, "column:")
		part, isPart := strings.CutPrefix(d.Target, "column:")
		whole, isWhole := strings.CutPrefix(target, "table:")
		return d.Target == target || owners[d.Target] == target ||
			isTable && isColumn && d.AllColumns && strings.HasPrefix(column, table+".") ||
			isPart && isWhole && strings.HasPrefix(part, whole+".")
	}
	if i.Distance != len(i.Path) {
		return fmt.Errorf("the distance of %s is %d, but its path has %d dependencies", i.EntityID, i.Distance, len(i.Path))
	}
	current := ""
	for step, id := range i.Path {
		at := slices.IndexFunc(report.Dependencies, func(d model.Dependency) bool { return d.ID == id })
		if at < 0 {
			return fmt.Errorf("there is no dependency %s", id)
		}
		d := report.Dependencies[at]
		if step == 0 && !isStart(d) || step > 0 && d.Target != current && d.Target != owners[current] {
			return fmt.Errorf("the path to %s is interrupted at %s", i.EntityID, id)
		}
		current = d.Source
	}
	if current == "" {
		current = target
	}
	if i.EntityID != current && i.EntityID != owners[current] {
		return fmt.Errorf("the path to %s ends at %s", i.EntityID, current)
	}
	return nil
}

// tables returns the metrics in Markdown.
func tables(scenarios []*scenario, results []result) string {
	byCategory, byKind := map[string]*metrics{}, map[string]*metrics{}
	perCategory, passed := map[string]int{}, map[string]int{}
	var all metrics
	var supported, unsupported, items, complete counts
	falsely := 0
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
		falsely += results[i].falsely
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
		{"`complete` of the impact analysis", complete},
	} {
		fmt.Fprintf(&b, "| %s | %d | %d | %d |\n", row.name, row.right, row.extra, row.missing)
	}
	fmt.Fprintf(&b, "\n%d of the wrong values of `complete` are `true`.\n", falsely)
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
