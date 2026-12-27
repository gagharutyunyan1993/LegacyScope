package integration

import (
	"fmt"
	"slices"
	"testing"

	"legacyscope/internal/model"
)

// posting contains the identifiers of a program POSTENTRY.
type posting struct{ path, program, procedure, variable string }

// postingsOf returns the programs POSTENTRY. If there are several, their
// identifiers contain the path.
func postingsOf(libraries []string) []posting {
	var found []posting
	for _, library := range libraries {
		path := postingFile(library)
		key, separator := "POSTENTRY", "."
		if len(libraries) > 1 {
			key, separator = "POSTENTRY@"+path, ":"
		}
		found = append(found, posting{path, "program:" + key, "procedure:" + key + separator + "LOADAMOUNT", "variable:" + key + separator + "LOADAMOUNT.AMOUNT"})
	}
	return found
}

// expectSettlement expects the libraries in the order of their names. If
// callsPosting is false, SETTLE only declares the prototype.
func expectSettlement(programs int, files sources, callsPosting bool, libraries ...string) *expectation {
	e := expect(files)
	e.copybook("common.rpgleinc")
	e.program("program:SETTLE", "SETTLE", "SETTLE.rpgle")
	e.orders()

	var calls []edge // of SETTLE
	for i := range programs {
		name, path := appName(i), appName(i)+".rpgle"
		id := "program:" + name
		e.program(id, name, path)
		call, copied := edge{id, model.DependencyCalls, "program:SETTLE"}, edge{id, model.DependencyIncludes, "file:common.rpgleinc"}
		calls = append(calls, call)
		e.depends(call, model.ResolutionExact, path, callSettle)
		e.depends(copied, model.ResolutionExact, path, include)
		e.impact["program:SETTLE"] = append(e.impact["program:SETTLE"], affected{id, []edge{call}})
		e.impact["file:common.rpgleinc"] = append(e.impact["file:common.rpgleinc"], affected{id, []edge{copied}})
	}
	e.impact["program:APP0000"] = nil

	// reaches adds SETTLE and its callers for a target, if a path leads to the
	// given program POSTENTRY.
	reaches := func(target string, p posting, before ...edge) {
		if !callsPosting {
			return
		}
		path := append(before, edge{"program:SETTLE", model.DependencyCalls, p.program})
		e.impact[target] = append(e.impact[target], affected{"program:SETTLE", path})
		for _, call := range calls {
			e.impact[target] = append(e.impact[target], affected{call.source, append(slices.Clone(path), call)})
		}
	}
	resolution := model.ResolutionExact
	if len(libraries) > 1 {
		resolution = model.ResolutionAmbiguous
	}
	for i, p := range postingsOf(libraries) {
		e.program(p.program, "POSTENTRY", p.path)
		e.result.Procedures = append(e.result.Procedures, model.Procedure{ID: p.procedure, Name: "LOADAMOUNT", OwnerID: &p.program, Location: new(e.at(p.path, loadAmount))})
		e.amount(p.variable, p.procedure, p.path)
		e.depends(edge{p.program, model.DependencyCalls, p.procedure}, model.ResolutionExact, p.path, callLoad)
		e.selects(p.procedure, p.path, selectInLines)
		if callsPosting {
			e.depends(edge{"program:SETTLE", model.DependencyCalls, p.program}, resolution, "SETTLE.rpgle", callPosting)
		}

		amount := edge{p.procedure, model.DependencyReads, "column:ORDERS.AMOUNT"}
		for target, d := range map[string]edge{"column:ORDERS.AMOUNT": amount, "table:ORDERS": amount, "column:ORDERS.ID": {p.procedure, model.DependencyReferences, "column:ORDERS.ID"}} {
			// The owner has the same path as its procedure.
			e.impact[target] = append(e.impact[target], affected{p.procedure, []edge{d}}, affected{p.program, []edge{d}})
			if i == 0 { // the dependencies of the first library have the lowest numbers
				reaches(target, p, d)
			}
		}
		e.impact[p.program] = nil // its procedure is changed, and not affected
		reaches(p.program, p)
		e.impact[p.procedure] = []affected{{p.program, nil}}
		reaches(p.procedure, p)
	}
	if callsPosting && len(libraries) > 1 {
		e.result.Diagnostics = append(e.result.Diagnostics, model.Diagnostic{Severity: model.SeverityWarning, Code: model.DiagnosticAmbiguousReference, FileID: "file:SETTLE.rpgle", Location: new(e.at("SETTLE.rpgle", callPosting))})
	}
	e.damage()
	return e.number()
}

// variants are the two versions of the project: with one program POSTENTRY and
// with two.
var variants = [][]string{{"LIBA"}, {"LIBA", "LIBB"}}

func TestSettlement(t *testing.T) {
	for _, n := range settlementSizes {
		for _, libraries := range variants {
			k := len(libraries)
			t.Run(fmt.Sprintf("%d programs, %d libraries", n, k), func(t *testing.T) {
				files := settlement(n, libraries...)
				e := expectSettlement(n, files, true, libraries...)
				root := create(t, files)
				reports := e.check(t, root)
				if k == 1 {
					e.reject(t, root, "program:POSTENTRY@LIBA/POSTENTRY.sqlrpgle")
				} else {
					e.reject(t, root, "program:POSTENTRY", "procedure:POSTENTRY.LOADAMOUNT")
				}

				want := counts{Files: n + 2 + k, Programs: n + 1 + k, Procedures: k, Variables: k, Tables: 1, Columns: 2, ExactCalls: n + 2, Includes: n, Reads: 2 * k, References: k, Dependencies: 2*n + 5}
				if k == 2 {
					want.AmbiguousCalls, want.Dependencies, want.Diagnostics = 2, 2*n+10, 1
				}
				for i, report := range reports {
					r := parse(t, report)
					if got := countsOf(r); got != want {
						t.Errorf("got  %+v\nwant %+v", got, want)
					}
					if i == 0 {
						continue
					}
					checkPaths(t, e.targets()[i-1], r)
					if e.targets()[i-1] == "column:ORDERS.AMOUNT" {
						if got := distances(r); !slices.Equal(got, []int{0, 2 * k, 1, n}) || !r.Impact.Complete {
							t.Errorf("got the distances %v, complete: %t", got, r.Impact.Complete)
						}
					}
				}
			})
		}
	}
}

// A file that cannot be read makes the result incomplete, but nothing that was
// found before is lost or changed.
func TestDamagedSettlement(t *testing.T) {
	const n = 32
	for _, libraries := range variants {
		k := len(libraries)
		t.Run(fmt.Sprintf("%d libraries", k), func(t *testing.T) {
			intact, files := settlement(n, libraries...), settlement(n, libraries...).damaged()
			before := expectSettlement(n, intact, true, libraries...).check(t, create(t, intact))
			e := expectSettlement(n, files, true, libraries...)
			for i, report := range e.check(t, create(t, files)) {
				old, now := parse(t, before[i]), parse(t, report)
				if len(now.Files) != n+3+k || len(now.Dependencies) != 69+5*(k-1) || len(now.Diagnostics) != k {
					t.Errorf("got %+v", countsOf(now))
				}
				compareLists(t, "programs", now.Programs, old.Programs)
				compareLists(t, "dependencies", now.Dependencies, old.Dependencies)
				if now.Impact != nil {
					compareLists(t, "items", now.Impact.Items, old.Impact.Items)
					if now.Impact.Complete || !old.Impact.Complete {
						t.Errorf("complete: %t before, %t with the damaged file", old.Impact.Complete, now.Impact.Complete)
					}
				}
			}
		})
	}
}
