package integration

import (
	"fmt"
	"slices"
	"testing"

	"legacyscope/internal/model"
)

func expectMassDependency(programs int, files sources) *expectation {
	e := expect(files)
	e.copybook("common.rpgleinc")
	e.program("program:POSTENTRY", "POSTENTRY", "POSTENTRY.rpgle")
	e.orders()
	e.impact["program:APP0000"] = nil // nothing calls it
	for i := range programs {
		name, path := appName(i), appName(i)+".sqlrpgle"
		id := "program:" + name
		e.program(id, name, path)
		e.amount("variable:"+name+".AMOUNT", id, path)
		call, copied := edge{id, model.DependencyCalls, "program:POSTENTRY"}, edge{id, model.DependencyIncludes, "file:common.rpgleinc"}
		e.depends(call, model.ResolutionExact, path, callPosting)
		e.depends(copied, model.ResolutionExact, path, include)
		e.selects(id, path, selectInLine)

		amount := edge{id, model.DependencyReads, "column:ORDERS.AMOUNT"}
		for target, d := range map[string]edge{
			"program:POSTENTRY": call, "file:common.rpgleinc": copied, "column:ORDERS.AMOUNT": amount, "column:ORDERS.ID": {id, model.DependencyReferences, "column:ORDERS.ID"},
			"table:ORDERS": amount, // a change of the table is one of its columns, too, and this dependency has the lowest number
		} {
			e.impact[target] = append(e.impact[target], affected{id, []edge{d}})
		}
	}
	e.damage()
	return e.number()
}

func TestMassDependency(t *testing.T) {
	for _, n := range massSizes {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			files := massDependency(n)
			e := expectMassDependency(n, files)
			root := create(t, files)
			reports := e.check(t, root)
			e.reject(t, root, "column:ORDERS.UNKNOWN", "program:"+appName(n), "table:AMOUNT")

			want := counts{Files: n + 2, Programs: n + 1, Procedures: 0, Variables: n, Tables: 1, Columns: 2, ExactCalls: n, Includes: n, Reads: 2 * n, References: n, Dependencies: 5 * n}
			paths := 0
			for i, report := range reports {
				r := parse(t, report)
				if got := countsOf(r); got != want {
					t.Errorf("got  %+v\nwant %+v", got, want)
				}
				if i == 0 {
					continue
				}
				target := e.targets()[i-1]
				wantDistances := []int{0, n}
				if target == "program:APP0000" {
					wantDistances = nil
				}
				if got := distances(r); !slices.Equal(got, wantDistances) || !r.Impact.Complete {
					t.Errorf("%s: got the distances %v, complete: %t", target, got, r.Impact.Complete)
				}
				checkPaths(t, target, r)
				paths += len(r.Impact.Items)
			}
			if paths != 5*n {
				t.Errorf("got %d paths for 5 targets", paths)
			}
		})
	}
}

// checkPaths follows every path from its target with nothing but the report
// itself: each dependency leads to an entity that is affected so far.
func checkPaths(t testing.TB, target string, r model.AnalysisResult) {
	t.Helper()
	dependencies := map[string]model.Dependency{}
	for _, d := range r.Dependencies {
		dependencies[d.ID] = d
	}
	owner, parts := map[string]string{}, map[string][]string{}
	for _, p := range r.Procedures {
		owner[p.ID], parts[*p.OwnerID] = *p.OwnerID, append(parts[*p.OwnerID], p.ID)
	}
	for _, c := range r.Columns {
		parts[c.TableID] = append(parts[c.TableID], c.ID)
	}
	for _, item := range r.Impact.Items {
		changed := append([]string{target}, parts[target]...)
		if owner[target] != "" {
			changed = append(changed, owner[target])
		}
		for _, id := range item.Path {
			d, ok := dependencies[id]
			if !ok || !slices.Contains(changed, d.Target) {
				t.Fatalf("%s: the path %v of %s does not go on at %s", target, item.Path, item.EntityID, id)
			}
			changed = []string{d.Source, owner[d.Source]}
		}
		if !slices.Contains(changed, item.EntityID) || item.Distance != len(item.Path) {
			t.Fatalf("%s: the path %v does not end at %s", target, item.Path, item.EntityID)
		}
	}
}
