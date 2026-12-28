package correctness

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// answers are the numbers of right and wrong values of complete.
type answers struct{ right, wrongTrue, wrongFalse, missing int }

func (a *answers) add(other answers) {
	a.right += other.right
	a.wrongTrue += other.wrongTrue
	a.wrongFalse += other.wrongFalse
	a.missing += other.missing
}

// checkedImpact is the comparison of one impact result with the expectations.
type checkedImpact struct {
	items       counts
	complete    answers
	differences []string
}

// checkImpact compares an impact result with the expected one. The message is
// that of the command if there is no report. A result for another target is
// no answer, whatever it contains.
func checkImpact(want impact, report *model.AnalysisResult, message string) checkedImpact {
	c := checkedImpact{}
	differ := func(format string, args ...any) {
		c.differences = append(c.differences, "impact of "+want.target+": "+fmt.Sprintf(format, args...))
	}
	switch {
	case report == nil:
		differ("%s", message)
	case report.Impact == nil:
		differ("the report contains no impact")
	case report.Impact.Target != want.target:
		differ("the target is %q", report.Impact.Target)
	}
	if len(c.differences) > 0 {
		c.items.missing = len(want.items)
		c.complete.missing = 1
		return c
	}

	var items []item
	for _, i := range report.Impact.Items {
		items = append(items, item{i.Distance, i.EntityID})
		if err := checkPath(report, want.target, i); err != nil {
			differ("%v", err)
		}
	}
	right, missing, extra := compareLists(want.items, items)
	c.items = counts{right, len(extra), len(missing)}
	for _, i := range missing {
		differ("missing item: %s", i)
	}
	for _, i := range extra {
		differ("extra item: %s", i)
	}
	switch isComplete := report.Impact.Complete; {
	case isComplete == want.complete:
		c.complete.right = 1
	case isComplete:
		c.complete.wrongTrue = 1
		differ("%s", completeness(isComplete))
	default:
		c.complete.wrongFalse = 1
		differ("%s", completeness(isComplete))
	}
	return c
}

// tableOf returns the identifier of the table that has a column, or nothing if
// the identifier is not that of a column. A dot in a name is written as %2E, so
// each dot separates two names: [schema.]table.column.
func tableOf(column string) string {
	names, isColumn := strings.CutPrefix(column, "column:")
	parts := strings.Split(names, ".")
	if !isColumn || len(parts) < 2 || len(parts) > 3 || slices.Contains(parts, "") {
		return ""
	}
	return "table:" + strings.Join(parts[:len(parts)-1], ".")
}

// checkPath follows the path of an item from the target to the entity with
// nothing but the dependencies of the report.
func checkPath(report *model.AnalysisResult, target string, i model.ImpactItem) error {
	owners := map[string]string{}
	for _, p := range report.Procedures {
		if p.OwnerID != nil {
			owners[p.ID] = *p.OwnerID
		}
	}
	// A change of the target is also a change of its parts, and a use of all
	// columns is a use of each one.
	isStart := func(d model.Dependency) bool {
		return d.Target == target || owners[d.Target] == target || tableOf(d.Target) == target ||
			d.AllColumns && tableOf(target) == d.Target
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

// TestPathStart contains names that look alike: a dot can separate a schema
// from a table, or a table from a column.
func TestPathStart(t *testing.T) {
	for _, tt := range []struct {
		target, dependency string
		allColumns         bool
		isValid            bool
	}{
		// A change of a table concerns the uses of its columns.
		{"table:SALES", "column:SALES.ID", false, true},
		{"table:SALES", "column:SALES.ORDERS%2EID", false, true},
		{"table:SALES", "column:SALES.ORDERS.ID", false, false},
		{"table:SALES", "column:SALES%2EORDERS.ID", false, false},
		{"table:SALES.ORDERS", "column:SALES.ORDERS.ID", false, true},
		{"table:SALES.ORDERS", "column:SALES.ORDERS.A%25B", false, true},
		{"table:SALES.ORDERS", "column:SALES.ORDERS%2EID", false, false},
		{"table:SALES.ORDERS", "column:SALES%2EORDERS.ID", false, false},
		{"table:SALES.ORDERS", "column:SALES.ID", false, false},
		{"table:SALES%2EORDERS", "column:SALES%2EORDERS.ID", false, true},
		{"table:SALES%2EORDERS", "column:SALES.ORDERS.ID", false, false},
		{"table:SALES%2EORDERS", "column:SALES.ID", false, false},
		// A change of a column concerns the uses of all columns of its table.
		{"column:SALES.ID", "table:SALES", true, true},
		{"column:SALES.ID", "table:SALES", false, false},
		{"column:SALES.ID", "table:SALES.ORDERS", true, false},
		{"column:SALES.ORDERS.ID", "table:SALES.ORDERS", true, true},
		{"column:SALES.ORDERS.ID", "table:SALES.ORDERS", false, false},
		{"column:SALES.ORDERS.ID", "table:SALES", true, false},
		{"column:SALES.ORDERS.ID", "table:SALES%2EORDERS", true, false},
		{"column:SALES%2EORDERS.ID", "table:SALES%2EORDERS", true, true},
		{"column:SALES%2EORDERS.ID", "table:SALES", true, false},
		{"column:SALES%2EORDERS.ID", "table:SALES.ORDERS", true, false},
		{"column:SALES.ORDERS%2EID", "table:SALES", true, true},
		{"column:SALES.ORDERS%2EID", "table:SALES.ORDERS", true, false},
		{"column:SALES.ORDERS.A%25B", "table:SALES.ORDERS", true, true},
		{"column:SALES.ORDERS.A%25B", "table:SALES", true, false},
		// Entities themselves, and names that only begin in the same way.
		{"table:SALES", "table:SALES", false, true},
		{"table:SALES", "table:SALES.ORDERS", true, false},
		{"column:SALES.ID", "column:SALES.ID", false, true},
		{"column:SALES.ID", "column:SALES.ID2", false, false},
		{"table:SALES", "column:SALES2.ID", false, false},
		// These are no columns.
		{"table:SALES", "column:SALES", false, false},
		{"table:A.B.C", "column:A.B.C.D", false, false},
	} {
		// The report does not list the column: a target that no code names is valid.
		report := &model.AnalysisResult{Dependencies: []model.Dependency{{ID: "dep:1", Source: "program:APP", Target: tt.dependency, AllColumns: tt.allColumns}}}
		err := checkPath(report, tt.target, model.ImpactItem{EntityID: "program:APP", Distance: 1, Path: []string{"dep:1"}})
		if (err == nil) != tt.isValid {
			t.Errorf("from %s through %s (all columns: %v): got the error %v", tt.target, tt.dependency, tt.allColumns, err)
		}
	}
}

func TestCheckImpact(t *testing.T) {
	want := impact{target: "table:T", complete: true, items: []item{{1, "program:A"}, {2, "program:B"}}}
	valid := func() *model.AnalysisResult {
		return &model.AnalysisResult{
			Dependencies: []model.Dependency{{ID: "dep:1", Source: "program:A", Target: "table:T"}, {ID: "dep:2", Source: "program:B", Target: "program:A"}},
			Impact: &model.ImpactResult{Target: "table:T", Complete: true, Items: []model.ImpactItem{
				{EntityID: "program:A", Distance: 1, Path: []string{"dep:1"}}, {EntityID: "program:B", Distance: 2, Path: []string{"dep:1", "dep:2"}},
			}},
		}
	}
	all, none := counts{right: 2}, counts{missing: 2}
	for _, tt := range []struct {
		name       string
		change     func(*model.AnalysisResult)
		items      counts
		complete   answers
		difference string // of the only one
	}{
		{"valid", func(*model.AnalysisResult) {}, all, answers{right: 1}, ""},
		{"no impact", func(r *model.AnalysisResult) { r.Impact = nil }, none, answers{missing: 1}, "the report contains no impact"},
		{"another target", func(r *model.AnalysisResult) { r.Impact.Target = "program:WRONG" }, none, answers{missing: 1}, `the target is "program:WRONG"`},
		{"no target", func(r *model.AnalysisResult) { r.Impact.Target = "" }, none, answers{missing: 1}, `the target is ""`},
		{"incomplete", func(r *model.AnalysisResult) { r.Impact.Complete = false }, all, answers{wrongFalse: 1}, "incomplete"},
		{"lost item", func(r *model.AnalysisResult) { r.Impact.Items = r.Impact.Items[:1] }, counts{right: 1, missing: 1}, answers{right: 1}, "missing item: 2 | program:B"},
		{"repeated item", func(r *model.AnalysisResult) { r.Impact.Items = append(r.Impact.Items, r.Impact.Items[0]) }, counts{right: 2, extra: 1}, answers{right: 1}, "extra item: 1 | program:A"},
		{"wrong path", func(r *model.AnalysisResult) { r.Impact.Items[1].Path[1] = "dep:1" }, all, answers{right: 1}, "the path to program:B is interrupted at dep:1"},
		{"short path", func(r *model.AnalysisResult) { r.Impact.Items[1].Path = []string{"dep:1"} }, all, answers{right: 1}, "the distance of program:B is 2, but its path has 1 dependencies"},
	} {
		report := valid()
		tt.change(report)
		checkDifference(t, tt.name, checkImpact(want, report, ""), tt.items, tt.complete, "table:T", tt.difference)
	}
	checkDifference(t, "failed command", checkImpact(want, nil, "message"), none, answers{missing: 1}, "table:T", "message")

	// Without items there is no path that would show another target.
	empty := impact{target: "program:X", complete: false}
	report := &model.AnalysisResult{Impact: &model.ImpactResult{Target: "program:X"}}
	checkDifference(t, "empty", checkImpact(empty, report, ""), counts{}, answers{right: 1}, "program:X", "")
	report.Impact.Target = "program:WRONG"
	checkDifference(t, "empty with another target", checkImpact(empty, report, ""), counts{}, answers{missing: 1}, "program:X", `the target is "program:WRONG"`)
	report.Impact.Target, report.Impact.Complete = "program:X", true
	checkDifference(t, "empty and complete", checkImpact(empty, report, ""), counts{}, answers{wrongTrue: 1}, "program:X", "complete")
}

func checkDifference(t *testing.T, name string, got checkedImpact, items counts, complete answers, target, difference string) {
	t.Helper()
	var want []string
	if difference != "" {
		want = []string{"impact of " + target + ": " + difference}
	}
	if got.items != items || got.complete != complete || !slices.Equal(got.differences, want) {
		t.Errorf("%s: got %+v", name, got)
	}
}
