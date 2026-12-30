package resolver

import "math/bits"

// sharedTable assigns values to numbers. It is a binary tree: each node leads to
// the numbers with the next bit 0 and to those with 1, and the values are at the
// end. An empty part is nil.
//
// A table is never changed. One with another value has new nodes only on the way
// to this value and shares everything else with the table it was made from. This
// makes it possible to give thousands of files a table with thousands of names,
// if each of them changes only a few.
type sharedTable[V comparable] struct {
	parts [2]*sharedTable[V]
	value V
}

// sharedTables creates tables for the numbers below a limit.
//
// It remembers what two parts have resulted in. Files that include the same
// copybooks join the same parts, and then only those that differ cost anything.
type sharedTables[V comparable] struct {
	depth int // number of bits

	// join returns the value of a number for which two tables have one. It must
	// return the same value for two that are equal.
	join   func(a, b V) V
	joined map[[2]*sharedTable[V]]*sharedTable[V]

	nodes int // number of nodes that were created, a measure of the work
}

func newSharedTables[V comparable](limit int, join func(a, b V) V) *sharedTables[V] {
	return &sharedTables[V]{depth: bits.Len(uint(max(limit-1, 0))), join: join, joined: map[[2]*sharedTable[V]]*sharedTable[V]{}}
}

// get returns the value of a number, or the zero value if it has none.
func (s *sharedTables[V]) get(t *sharedTable[V], number int) (value V) {
	for bit := s.depth - 1; bit >= 0 && t != nil; bit-- {
		t = t.parts[number>>bit&1]
	}
	if t != nil {
		value = t.value
	}
	return value
}

// with returns a table in which one number has the given value.
func (s *sharedTables[V]) with(t *sharedTable[V], number int, value V) *sharedTable[V] {
	s.nodes += s.depth + 1
	return t.with(number, s.depth-1, value)
}

func (t *sharedTable[V]) with(number, bit int, value V) *sharedTable[V] {
	if bit < 0 {
		return &sharedTable[V]{value: value}
	}
	changed := &sharedTable[V]{}
	if t != nil {
		changed.parts = t.parts
	}
	part := &changed.parts[number>>bit&1]
	*part = (*part).with(number, bit-1, value)
	return changed
}

// merge returns a table with the values of both. If this is one of the two, the
// result is this table and no copy of it, so that it can be recognized.
func (s *sharedTables[V]) merge(a, b *sharedTable[V]) *sharedTable[V] {
	switch {
	case a == nil || a == b:
		return b
	case b == nil:
		return a
	}
	both := [2]*sharedTable[V]{a, b}
	merged := s.joined[both]
	if merged == nil {
		s.nodes++
		merged = &sharedTable[V]{value: s.join(a.value, b.value)}
		for i := range merged.parts {
			merged.parts[i] = s.merge(a.parts[i], b.parts[i])
		}
		switch *merged {
		case *a:
			merged = a
		case *b:
			merged = b
		}
		s.joined[both] = merged
	}
	return merged
}
