package impact

import (
	"encoding/json"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
)

// rules answers questions about a project from its lists, without the graph.
// Two slow implementations of the search are built on it.
type rules struct {
	in      graph.Input
	owner   map[string]string // of procedures
	changed map[string]bool   // the target and what is part of it
	table   string            // of a target column
	first   string            // owner of a target procedure
}

func rulesFor(in graph.Input, target string) *rules {
	r := &rules{in: in, owner: map[string]string{}, changed: map[string]bool{target: true}}
	for _, p := range in.Procedures {
		if p.OwnerID != nil {
			r.owner[p.ID] = *p.OwnerID
			if *p.OwnerID == target {
				r.changed[p.ID] = true
			}
		}
	}
	for _, c := range in.Columns {
		if c.TableID == target {
			r.changed[c.ID] = true
		}
		if c.ID == target {
			r.table = c.TableID
		}
	}
	if r.table == "" && strings.HasPrefix(target, "column:") { // not in the project
		r.table = "table:" + target[len("column:"):strings.LastIndex(target, ".")]
	}
	r.first = r.owner[target]
	return r
}

// begins reports whether a path can begin with the dependency.
func (r *rules) begins(d model.Dependency) bool {
	return r.changed[d.Target] || r.first != "" && d.Target == r.first || d.AllColumns && d.Target == r.table
}

func isBetter(a, b []string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	for i := range a {
		x, _ := new(big.Int).SetString(strings.TrimPrefix(a[i], "dep:"), 10)
		y, _ := new(big.Int).SetString(strings.TrimPrefix(b[i], "dep:"), 10)
		if order := x.Cmp(y); order != 0 {
			return order < 0
		}
	}
	return false
}

// paths contains the best path to each affected entity.
type paths map[string][]string

// offer adds a path to the source of its last dependency and to the owner.
func (r *rules) offer(best paths, source string, path []string) bool {
	changes := false
	for _, id := range []string{source, r.owner[source]} {
		if known, ok := best[id]; id != "" && !r.changed[id] && (!ok || isBetter(path, known)) {
			best[id], changes = slices.Clone(path), true
		}
	}
	return changes
}

func (r *rules) begin() paths {
	if r.first != "" {
		return paths{r.first: {}}
	}
	return paths{}
}

// tryAll goes along every path that meets no entity twice.
func (r *rules) tryAll() paths {
	best := r.begin()
	var follow func(source string, path []string, seen map[string]bool)
	follow = func(source string, path []string, seen map[string]bool) {
		r.offer(best, source, path)
		seen[source] = true
		for _, d := range r.in.Dependencies {
			if (d.Target == source || d.Target == r.owner[source]) && !seen[d.Source] {
				follow(d.Source, append(slices.Clone(path), d.ID), seen)
			}
		}
		delete(seen, source)
	}
	for _, d := range r.in.Dependencies {
		if r.begins(d) {
			follow(d.Source, []string{d.ID}, map[string]bool{})
		}
	}
	return best
}

// improve starts with any paths and improves them until nothing changes.
func (r *rules) improve() paths {
	best := r.begin()
	for changes := true; changes; {
		changes = false
		for _, d := range r.in.Dependencies {
			if r.begins(d) && r.offer(best, d.Source, []string{d.ID}) {
				changes = true
			}
			if path, ok := best[d.Target]; ok && r.offer(best, d.Source, append(slices.Clone(path), d.ID)) {
				changes = true
			}
		}
	}
	return best
}

func pathsOf(result *model.ImpactResult) paths {
	all := paths{}
	for _, item := range result.Items {
		all[item.EntityID] = item.Path
	}
	return all
}

// checkResult checks everything that can be said about a result without
// knowing the right one.
func checkResult(t *testing.T, g *graph.Graph, in graph.Input, result *model.ImpactResult) {
	t.Helper()
	r := rulesFor(in, result.Target)
	fail := func(problem string, item any) {
		t.Helper()
		t.Fatalf("%s: %s %+v in %+v", result.Target, problem, item, in)
	}
	seen := map[string]bool{}
	for i, item := range result.Items {
		node, ok := g.Node(item.EntityID)
		if !ok || node.Kind != graph.KindProgram && node.Kind != graph.KindProcedure && node.Role != model.SourceRoleCopybook {
			fail("impossible entity", item)
		}
		if seen[item.EntityID] || r.changed[item.EntityID] {
			fail("repeated or changed entity", item)
		}
		seen[item.EntityID] = true
		if item.Distance != len(item.Path) || item.Path == nil {
			fail("wrong distance", item)
		}
		if i > 0 && (item.Distance < result.Items[i-1].Distance || item.Distance == result.Items[i-1].Distance && item.EntityID <= result.Items[i-1].EntityID) {
			fail("wrong order", item)
		}
		reached := ""
		for step, id := range item.Path {
			d, ok := g.Dependency(id)
			if !ok || step == 0 && !r.begins(d) || step > 0 && d.Target != reached && d.Target != r.owner[reached] {
				fail("broken path", item)
			}
			reached = d.Source
		}
		if item.EntityID != reached && item.EntityID != r.owner[reached] && (len(item.Path) > 0 || item.EntityID != r.first) {
			fail("path to another entity", item)
		}
	}
	if text, err := json.Marshal(result); err != nil || strings.Contains(string(text), "null") {
		fail("wrong JSON", string(text))
	}
}

// targetsOf returns all existing targets and one missing column for each table
// where it is possible.
func targetsOf(in graph.Input) (existing, missing []string) {
	for _, f := range in.Files {
		if f.Role != nil && *f.Role == model.SourceRoleCopybook {
			existing = append(existing, f.ID)
		}
	}
	for _, p := range in.Programs {
		existing = append(existing, p.ID)
	}
	for _, p := range in.Procedures {
		existing = append(existing, p.ID)
	}
	for _, table := range in.Tables {
		existing = append(existing, table.ID)
		if slices.ContainsFunc(in.Dependencies, func(d model.Dependency) bool { return d.AllColumns && d.Target == table.ID }) {
			missing = append(missing, "column:"+strings.TrimPrefix(table.ID, "table:")+".NOT_NAMED")
		}
	}
	for _, c := range in.Columns {
		existing = append(existing, c.ID)
	}
	return existing, missing
}

// checkAll compares the results for all targets with the given implementation.
func checkAll(t *testing.T, in graph.Input, find func(*rules) paths) {
	t.Helper()
	g := build(t, in)
	existing, missing := targetsOf(in)
	for _, target := range append(existing, missing...) {
		result := analyze(t, g, target)
		checkResult(t, g, in, result)
		if got, want := pathsOf(result), find(rulesFor(in, target)); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, want %v in %+v", target, got, want, in)
		}
	}
	if !reflect.DeepEqual(g, build(t, in)) {
		t.Fatal("the graph was changed")
	}
}
