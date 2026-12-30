package resolver

import (
	"fmt"
	"math"
	"math/rand/v2"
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

func (n *nearest) work() (walks, answers int) {
	walks = (n.ofFile.steps + n.ofProcedure.steps) % (math.MaxInt / 2)
	if n.answers.parts != nil {
		answers = n.answers.work()
	}
	return walks, answers
}

// workOfCalls returns the number of steps for all calls of a project.
func workOfCalls(t testing.TB, sources []Source, choose func(n *nearest)) (walks, answers int) {
	files, entities := builtEntities(t, sources)
	r := newCallResolver(files, entities, DefaultConfig())
	choose(r.nearest)
	choose(r.modules)
	for i, reading := range files.Readings {
		if reading.Unit != nil {
			r.resolveCalls(i, reading.Unit.References)
		}
	}
	for _, n := range []*nearest{r.nearest, r.modules} {
		w, a := n.work()
		walks, answers = walks+w, answers+a
	}
	return walks, answers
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

// ISSUE-034, 126 and 127: whatever a project looks like, a search with both ways
// needs at most about twice as long as the better one of them.
func TestShorterWay(t *testing.T) {
	check := func(name string, sources []Source) {
		var work [3]int
		for i, way := range ways {
			walks, answers := workOfCalls(t, sources, way.choose)
			work[i] = walks + answers
			if way.name == "walks" && answers > 0 {
				t.Fatalf("%s: the walks need no answers", name)
			}
		}
		both, best := work[0], min(work[1], work[2])
		// A last step can be as large as all names of one file.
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
	random := rand.New(rand.NewPCG(1, 27))
	for i := range 300 {
		check(fmt.Sprintf("random graph %d", i), randomGraph(random, 2+random.IntN(300)))
	}
}
