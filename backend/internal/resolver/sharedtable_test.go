package resolver

import (
	"cmp"
	"maps"
	"slices"
	"testing"

	"legacyscope/internal/measure"
)

// FuzzSharedTables makes tables from each other in any way and compares them with
// maps. No step may change a table that already exists.
func FuzzSharedTables(f *testing.F) {
	f.Add([]byte{3, 1, 0, 0, 0, 1, 1, 0, 1, 2, 0, 1, 2})
	f.Add([]byte("tables that are made from other tables"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 0 && len(program) <= 400 {
			checkSharedTables(t, program)
			checkInterruptedMerges(t, program)
		}
	})
}

func TestSharedTables(t *testing.T) {
	for _, limit := range []byte{0, 1, 2, 3, 7, 8, 9, 100} {
		randomPrograms(uint64(limit), 20, 1000, func(program []byte) {
			program[0] = limit
			checkSharedTables(t, program)
			checkInterruptedMerges(t, program)
		})
	}
}

func checkSharedTables(t *testing.T, program []byte) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	limit := take(256)
	s := newSharedTables(limit, func(a, b int) int { return cmp.Or(a, b) })
	tables, want := []*sharedTable[int]{nil}, []map[int]int{{}}
	for len(program) > 0 {
		i := take(len(tables))
		var added *sharedTable[int]
		expected := maps.Clone(want[i])
		if limit > 0 && take(2) == 0 {
			number, value := take(limit), 1+take(3)
			added = s.with(tables[i], number, value)
			expected[number] = value
		} else {
			k := take(len(tables))
			added = s.merge(tables[i], tables[k])
			for number, value := range want[k] {
				if expected[number] == 0 {
					expected[number] = value
				}
			}
			if maps.Equal(expected, want[i]) && added != tables[i] {
				t.Fatalf("limit %d: table %d is copied, although table %d adds nothing", limit, i, k)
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

// checkInterruptedMerges works on several merges in turns. They must find the
// same as merges without interruptions and need no node more.
func checkInterruptedMerges(t *testing.T, program []byte) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	type open struct {
		merging[int]
		first, second int // tables
	}
	limit := 1 + take(255)
	join := func(a, b int) int { return cmp.Or(a, b) }
	s, whole := newSharedTables(limit, join), newSharedTables(limit, join)
	tables, want := []*sharedTable[int]{nil}, []*sharedTable[int]{nil}
	var merges []*open
	finish := func(i int) {
		m := merges[i]
		merges = slices.Delete(merges, i, i+1)
		tables, want = append(tables, m.result), append(want, whole.merge(want[m.first], want[m.second]))
	}
	for len(program) > 0 || len(merges) > 0 {
		action := 2 // at the end, all merges are finished
		if len(program) > 0 {
			action = take(4)
		}
		switch {
		case action == 0:
			i, number, value := take(len(tables)), take(limit), 1+take(3)
			tables, want = append(tables, s.with(tables[i], number, value)), append(want, whole.with(want[i], number, value))
		case action == 1:
			m := &open{first: take(len(tables)), second: take(len(tables))}
			merges = append(merges, m)
			if s.begin(&m.merging, tables[m.first], tables[m.second]) {
				finish(len(merges) - 1)
			}
		case len(merges) > 0:
			i, before := take(len(merges)), s.nodes
			isComplete := s.advance(&merges[i].merging)
			if s.nodes-before > 1 || !isComplete && s.nodes == before {
				t.Fatalf("%d new nodes in one step", s.nodes-before)
			}
			if isComplete {
				finish(i)
			}
		}
	}
	for i := range tables {
		for number := range limit {
			if got, want := s.get(tables[i], number), whole.get(want[i], number); got != want {
				t.Fatalf("limit %d, table %d: number %d has the value %d, want %d", limit, i, number, got, want)
			}
		}
	}
	if s.nodes != whole.nodes || len(s.open) > 0 {
		t.Fatalf("limit %d: %d nodes, want %d; %d are still open", limit, s.nodes, whole.nodes, len(s.open))
	}
}

// Thousands of procedures can need the same merge, and each of them only has the
// time for a small part of it. Together they must finish it.
func TestCommonMerge(t *testing.T) {
	const count = 1000
	tables := func() (s *sharedTables[int], a, b *sharedTable[int]) {
		s = newSharedTables(2*count, func(a, b int) int { return cmp.Or(a, b) })
		for i := range count {
			a, b = s.with(a, 2*i, 1), s.with(b, 2*i+1, 1)
		}
		s.nodes = 0
		return s, a, b
	}
	whole, a, b := tables()
	whole.merge(a, b)
	s, a, b := tables()
	merges := 1
	for m := (merging[int]{}); !s.begin(&m, a, b) && !s.advance(&m); m = (merging[int]{}) {
		merges++
	}
	if s.nodes != whole.nodes || merges > whole.nodes {
		t.Errorf("%d merges and %d nodes, want %d", merges, s.nodes, whole.nodes)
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
