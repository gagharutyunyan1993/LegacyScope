//go:build performance

package graph

import (
	"testing"
	"time"

	"legacyscope/internal/measure"
)

func TestPerformanceBuild(t *testing.T) {
	const factor = 8
	for name, shape := range shapes {
		small, large := shape.build(max(1, shape.size/factor)), shape.build(shape.size)
		measure.TimeGrowth(t, name, factor, func() { build(t, small) }, func() { build(t, large) })
	}
}

// The time of an empty answer must not depend on the number of other members.
// Going through all of them takes hundreds of milliseconds here.
func TestPerformanceOtherMembers(t *testing.T) {
	in := manyMembers(100000)
	g := build(t, in)
	if len(g.Procedures(in.Programs[0].ID)) != 100000 || len(g.Columns(in.Tables[0].ID)) != 100000 {
		t.Fatal("the members are missing")
	}
	measure.TimeLimit(t, "1000 empty answers of each kind", 50*time.Millisecond, func() {
		for range 1000 {
			if len(g.Columns(in.Programs[0].ID))+len(g.Procedures(in.Tables[0].ID)) != 0 {
				t.Fatal("got members of another kind")
			}
		}
	})
}
