package resolver

import (
	"cmp"
	"maps"
	"math/rand/v2"
	"testing"

	"legacyscope/internal/measure"
)

// Many tables are made from each other in a random way and compared with maps.
// No step may change a table that already exists.
func TestSharedTables(t *testing.T) {
	random := rand.New(rand.NewPCG(5, 6))
	for _, limit := range []int{0, 1, 2, 3, 7, 8, 9, 100} {
		s := newSharedTables(limit, func(a, b int) int { return cmp.Or(a, b) })
		tables, want := []*sharedTable[int]{nil}, []map[int]int{{}}
		for range 300 {
			i, k := random.IntN(len(tables)), random.IntN(len(tables))
			var added *sharedTable[int]
			expected := maps.Clone(want[i])
			if limit > 0 && random.IntN(2) == 0 {
				number, value := random.IntN(limit), 1+random.IntN(3)
				added = s.with(tables[i], number, value)
				expected[number] = value
			} else {
				added = s.merge(tables[i], tables[k])
				for number, value := range want[k] {
					if expected[number] == 0 {
						expected[number] = value
					}
				}
			}
			tables, want = append(tables, added), append(want, expected)
		}
		for i, table := range tables {
			for number := range limit {
				if got := s.get(table, number); got != want[i][number] {
					t.Fatalf("limit %d, table %d: number %d has the value %d, want %d", limit, i, number, got, want[i][number])
				}
			}
		}
	}
}

func TestMergedTablesAreShared(t *testing.T) {
	s := newSharedTables(100, func(a, b int) int { return max(a, b) })
	var small, large *sharedTable[int]
	for i := range 100 {
		large = s.with(large, i, 2)
		if i%7 == 0 {
			small = s.with(small, i, 1)
		}
	}
	if s.merge(small, large) != large || s.merge(large, small) != large || s.merge(large, large) != large || s.merge(nil, large) != large || s.merge(large, nil) != large {
		t.Error("a table that contains the other one is copied")
	}
	other := s.with(small, 5, 3)
	if both := s.merge(other, large); both == large || both != s.merge(other, large) || both.parts[1] != large.parts[1] {
		t.Error("the parts that are equal are not shared")
	}
}

// Every table has one number more than the one before it. A copy of all numbers
// for each of them would need a hundred times the memory for ten times as many.
func TestMemoryOfSharedTables(t *testing.T) {
	build := func(count int) func() {
		return func() {
			s := newSharedTables(count, func(a, b int) int { return max(a, b) })
			var all, table *sharedTable[int]
			for i := range count {
				table = s.with(table, i, 1)
				all = s.merge(all, s.with(table, count-1-i, 2))
			}
		}
	}
	measure.MemoryGrowth(t, "tables", 8, build(1000), build(8000))
}
