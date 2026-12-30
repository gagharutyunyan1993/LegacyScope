package resolver

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// ways are the two ways to an answer, and the search that takes both.
var ways = []struct {
	name   string
	choose func(n *nearest)
}{
	{"both", func(*nearest) {}},
	{"walks", func(n *nearest) { n.answers.start = math.MaxInt }},
	{"answers", func(n *nearest) { n.ofFile.steps = math.MaxInt / 2 }},
}

// work counts what was done. It does not use the numbers that the search itself
// compares, because these could be wrong.
func (n *nearest) work() (walks, answers int) {
	walks = (n.ofFile.steps + n.ofProcedure.steps) % (math.MaxInt / 2)
	if a := n.answers; a.parts != nil {
		answers = a.steps + stepsOfNode*(a.first.nodes+a.either.nodes)
	}
	return walks, answers
}

// workOfCalls returns the number of steps for all calls of a project.
func workOfCalls(t testing.TB, sources []Source, choose func(n *nearest)) (walks, answers int) {
	files, entities := builtEntities(t, sources)
	_, walks, answers = resolveIn(files, entities, choose)
	return walks, answers
}

// resolveIn resolves all calls in the given way and counts the steps.
func resolveIn(files *Result, entities *Entities, choose func(n *nearest)) (found *findings, walks, answers int) {
	r := newCallResolver(files, entities, DefaultConfig())
	r.nearest = newNearest(r.scopes, r.nearest.lists)
	choose(r.nearest)
	choose(r.modules)
	r.findHolders(files.Readings) // again, because it also searches
	for i, reading := range files.Readings {
		if reading.Unit != nil {
			r.resolveCalls(i, reading.Unit.References)
		}
	}
	for _, n := range []*nearest{r.nearest, r.modules} {
		w, a := n.work()
		walks, answers = walks+w, answers+a
	}
	return r.found, walks, answers
}

// randomGraph returns copybooks that include random other ones and use names of
// random others, also in procedures.
func randomGraph(random *rand.Rand, count int) []Source {
	names := 1 + random.IntN(count)
	c := code{"REAL.rpgle": ""}
	directives := 1 + random.IntN(4)
	for i := range count {
		text := ""
		include := func() {
			for range random.IntN(directives + 1) {
				if i < count-1 {
					text += fmt.Sprintf("/copy C%d.rpgleinc\n", i+1+random.IntN(count-1-i))
				}
			}
		}
		include()
		for range random.IntN(3) {
			text += fmt.Sprintf("dcl-pr h%d extpgm('REAL') end-pr;\n", random.IntN(names))
		}
		for p := range random.IntN(4) {
			text += fmt.Sprintf("dcl-proc P%d;\n", p)
			include()
			text += fmt.Sprintf("h%d();\nend-proc;\n", random.IntN(names))
		}
		c.add(fmt.Sprintf("C%d.rpgleinc", i), text)
	}
	return c.sources()
}

// ISSUE-034, 126, 127 and 129: whatever a project looks like, a search with both
// ways needs at most about twice as many steps as the better one of them. All
// of them find the same.
func TestShorterWay(t *testing.T) {
	check := func(name string, sources []Source) {
		files, entities := builtEntities(t, sources)
		var work [3]int
		var want *findings
		for i, way := range ways {
			found, walks, answers := resolveIn(files, entities, way.choose)
			if work[i] = walks + answers; i == 0 {
				want = found
			} else if !reflect.DeepEqual(found, want) {
				t.Errorf("%s: %s alone finds something else than both ways", name, way.name)
			}
			if way.name == "walks" && answers > 0 {
				t.Fatalf("%s: the walks need no answers", name)
			}
		}
		both, best := work[0], min(work[1], work[2])
		// The last step of a walk can read all directives of one file.
		if both > 9*best/4+500 {
			t.Errorf("%s: %d steps, but only %d with walks and %d with prepared answers", name, both, work[1], work[2])
		}
	}
	for _, workloads := range [][]workload{includeTrees, unusedProcedures, sparseNames} {
		for _, w := range workloads {
			for _, count := range []int{100, 1000} {
				check(fmt.Sprintf("%s with %d parts", w.name, count), w.build(count))
			}
		}
	}
	for _, w := range largeFiles {
		for _, count := range []int{1, 32, 128, 1024} {
			check(fmt.Sprintf("%s with %d names", w.name, count), w.build(count))
		}
	}
	for _, w := range largeFiles[:2] {
		check(w.name+" with 4096 names", w.build(4096))
	}
	random := rand.New(rand.NewPCG(1, 27))
	for i := range 300 {
		check(fmt.Sprintf("random large files %d", i), randomLargeFiles(random))
	}
	for i := range 300 {
		check(fmt.Sprintf("random graph %d", i), randomGraph(random, 2+random.IntN(300)))
	}
}

// ISSUE-127: an answer is found once for each scope, however often it is needed.
func TestRepeatedSearch(t *testing.T) {
	const k = 8
	steps := func(repetitions int) int {
		program := procedureOfPair(k, filesOfPair+strings.Repeat("h{j}();\n", repetitions))
		walks, answers := workOfCalls(t, pairs(k, leadsOut, toReal, program).sources(), ways[0].choose)
		return walks + answers
	}
	if once, often := steps(1), steps(300); once == 0 || often != once {
		t.Errorf("%d steps for one call in each procedure, but %d for 300", once, often)
	}
}

// Procedures and their file take turns in searches. The walk through the files
// of the file must not begin again for each procedure.
func TestWalkOfFileGoesOn(t *testing.T) {
	const small, factor = 50, 8
	steps := func(count int) int {
		c := code{"REAL.rpgle": "", "OWN.rpgleinc": "dcl-pr own extpgm('REAL') end-pr;\n"}
		for i := range count {
			c.add(fmt.Sprintf("C%d.rpgleinc", i), fmt.Sprintf("/copy C%d.rpgleinc\n", i+1))
		}
		c.add(fmt.Sprintf("C%d.rpgleinc", count), names(count, toReal))
		c.add("APP.rpgle", "/copy C0.rpgleinc\n"+parts(count, "dcl-proc P%[1]d;\n/copy OWN.rpgleinc\nh%[1]d();\nend-proc;"))
		walks, _ := workOfCalls(t, c.sources(), ways[1].choose)
		return walks
	}
	if before, after := steps(small), steps(small*factor); after > 2*factor*before {
		t.Errorf("%d steps, but %d for %d times the size", before, after, factor)
	}
}

// mostOfOneStep returns the largest amount of work that one step of the
// preparation can take: the step and all nodes of one new way through a table.
// It repeats the rule of docs/symbol-resolver.md without the code of the tables.
func mostOfOneStep(lists int) int {
	b := 0
	for 1<<b < lists {
		b++
	}
	return 1 + stepsOfNode*(b+1)
}

// ISSUE-130: the preparation begins exactly when its first cost is allowed, and
// a new way through a table has exactly the size that the documents promise.
func TestStartOfPreparation(t *testing.T) {
	for _, size := range []struct{ count, step int }{
		{0, 9}, {1, 9}, {2, 17}, {3, 25}, {7, 33}, {8, 33}, {9, 41}, {127, 65}, {128, 65}, {129, 73}, {4095, 105}, {4096, 105}, {4097, 113},
	} {
		count, step := size.count, size.step
		if got := mostOfOneStep(count); got != step {
			t.Errorf("%d lists: one step can take %d, want %d", count, got, step)
		}
		// File 0 includes file 1, which declares all names.
		scopes := [][]*scope{{{reading: 0, included: []int{1}}}, {{reading: 1}}}
		lists := make([][]int, count)
		for i := range lists {
			lists[i] = []int{1}
		}
		a := newAnswers(scopes, lists)
		if start := stepsOfNode * (2 + 1 + count); a.start != start {
			t.Fatalf("%d lists: starts after %d steps, want %d", count, a.start, start)
		}
		prepare := func(limit, wantWork int) {
			t.Helper()
			if isComplete := a.prepare(scopes[1][0], limit); isComplete || a.parts == nil || a.work() != wantWork {
				t.Fatalf("%d lists: complete %t after %d steps with a limit of %d, want %d", count, isComplete, a.work(), limit, wantWork)
			}
		}
		for _, limit := range []int{0, a.start - 1} {
			if a.prepare(scopes[1][0], limit) || a.parts != nil || a.steps != 0 {
				t.Fatalf("%d lists: preparation started with a limit of %d instead of %d", count, limit, a.start)
			}
		}
		prepare(a.start, a.start) // everything is read, but no step is left
		if count > 0 {
			prepare(a.start+1, a.start+step) // one name is entered
			prepare(a.start+step, a.start+step)
		}
		if !a.prepare(scopes[0][0], math.MaxInt) {
			t.Fatalf("%d lists: not complete without a limit", count)
		}
		for list := range lists {
			if file, isKnown := a.find(scopes[0][0], list); file != 1 || !isKnown {
				t.Fatalf("%d lists: got file %d for list %d, want 1", count, file, list)
			}
		}
	}
}

// ISSUE-129: the preparation stops at its limit. Only its last step can go
// beyond it, by one way through a table and not by the size of a file.
func TestLimitOfPreparation(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 29))
	check := func(name string, sources []Source) {
		files, entities := builtEntities(t, sources)
		r := newCallResolver(files, entities, DefaultConfig())
		var scopes []*scope
		for _, inFile := range r.scopes {
			for _, s := range inFile {
				if s != nil && len(s.included) > 0 {
					scopes = append(scopes, s)
				}
			}
		}
		for _, n := range []*nearest{r.nearest, r.modules} {
			a, whole := newAnswers(n.scopes, n.lists), newAnswers(n.scopes, n.lists)
			if len(scopes) == 0 {
				continue
			}
			if a.prepare(scopes[0], a.start-1) || a.parts != nil {
				t.Fatalf("%s: preparation started before its limit", name)
			}
			// The scopes take turns, so most of them are interrupted.
			limit := a.start
			for open := slices.Clone(scopes); len(open) > 0; {
				i := random.IntN(len(open))
				isComplete := a.prepare(open[i], limit)
				if work := a.steps + stepsOfNode*(a.first.nodes+a.either.nodes); work >= limit+mostOfOneStep(len(n.lists)) {
					t.Fatalf("%s: %d steps with a limit of %d", name, work, limit)
				} else if !isComplete && work < limit {
					t.Fatalf("%s: stops after %d steps with a limit of %d", name, work, limit)
				}
				if isComplete != a.areComplete(open[i]) {
					t.Fatalf("%s: got complete %t", name, isComplete)
				}
				if isComplete {
					open = slices.Delete(open, i, i+1)
				}
				limit += random.IntN(3 * stepsOfNode)
			}
			// Interruptions change no answer and repeat no work.
			for _, s := range scopes {
				whole.prepare(s, math.MaxInt)
				for list := range n.lists {
					file, isKnown := a.find(s, list)
					if want, isWanted := whole.find(s, list); file != want || isKnown != isWanted {
						t.Fatalf("%s: got file %d for list %d, want %d", name, file, list, want)
					}
				}
			}
			if a.first.nodes != whole.first.nodes || a.either.nodes != whole.either.nodes {
				t.Errorf("%s: %d and %d new nodes, but %d and %d without interruptions", name, a.first.nodes, a.either.nodes, whole.first.nodes, whole.either.nodes)
			}
			if count := len(a.first.open) + len(a.either.open); count > 0 {
				t.Errorf("%s: %d nodes are still open", name, count)
			}
		}
	}
	for _, w := range largeFiles {
		check(w.name, w.build(64))
	}
	for i := range 100 {
		check(fmt.Sprintf("random large files %d", i), randomLargeFiles(random))
		check(fmt.Sprintf("random graph %d", i), randomGraph(random, 2+random.IntN(100)))
	}
}
