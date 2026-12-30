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

	open map[[2]*sharedTable[V]]*openNode[V] // see merging

	nodes int // number of nodes that were created, a measure of the work
}

// merging is a merge that can be interrupted after each new node. Several of them
// can come to the same two parts before these are joined. Then they work on the
// same node, so that nothing is done twice.
type merging[V comparable] struct {
	path   []*openNode[V] // from the top of the tree to the parts that are joined at the moment
	result *sharedTable[V]
}

// openNode is a node that is not complete yet.
type openNode[V comparable] struct {
	from   [2]*sharedTable[V]
	parts  [2]*sharedTable[V]
	count  int             // of the complete parts
	joined *sharedTable[V] // nil until all are complete
}

func newSharedTables[V comparable](limit int, join func(a, b V) V) *sharedTables[V] {
	return &sharedTables[V]{depth: bits.Len(uint(max(limit-1, 0))), join: join, joined: map[[2]*sharedTable[V]]*sharedTable[V]{}, open: map[[2]*sharedTable[V]]*openNode[V]{}}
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
	if merged, isKnown := s.known(a, b); isKnown {
		return merged
	}
	s.nodes++
	merged := &sharedTable[V]{}
	for i := range merged.parts {
		merged.parts[i] = s.merge(a.parts[i], b.parts[i])
	}
	return s.complete(a, b, merged)
}

// known returns the result of a merge if it needs no new node.
func (s *sharedTables[V]) known(a, b *sharedTable[V]) (merged *sharedTable[V], isKnown bool) {
	switch {
	case a == nil || a == b:
		return b, true
	case b == nil:
		return a, true
	}
	merged = s.joined[[2]*sharedTable[V]{a, b}]
	return merged, merged != nil
}

// complete finishes a merge after its parts.
func (s *sharedTables[V]) complete(a, b, merged *sharedTable[V]) *sharedTable[V] {
	merged.value = s.join(a.value, b.value)
	switch *merged {
	case *a:
		merged = a
	case *b:
		merged = b
	}
	s.joined[[2]*sharedTable[V]{a, b}] = merged
	return merged
}

// begin starts a merge that can be interrupted. It returns true if the result is
// complete, otherwise advance has to be called until it returns true.
func (s *sharedTables[V]) begin(m *merging[V], a, b *sharedTable[V]) bool {
	merged, isKnown := s.known(a, b)
	m.result, m.path = merged, nil
	if !isKnown {
		s.enter(m, [2]*sharedTable[V]{a, b})
	}
	return isKnown
}

// advance continues a merge until it needs one more node. It returns true if the
// result is complete.
func (s *sharedTables[V]) advance(m *merging[V]) bool {
	for len(m.path) > 0 {
		node := m.path[len(m.path)-1]
		if node.joined == nil && node.count < len(node.parts) {
			from := [2]*sharedTable[V]{node.from[0].parts[node.count], node.from[1].parts[node.count]}
			if part, isKnown := s.known(from[0], from[1]); isKnown {
				node.parts[node.count] = part
				node.count++
			} else if s.enter(m, from) {
				return false
			}
			continue
		}
		if node.joined == nil {
			node.joined = s.complete(node.from[0], node.from[1], &sharedTable[V]{parts: node.parts})
			delete(s.open, node.from)
		}
		m.result, m.path = node.joined, m.path[:len(m.path)-1]
	}
	return true
}

// enter goes to the node for two parts. It returns true if this is a new one.
func (s *sharedTables[V]) enter(m *merging[V], from [2]*sharedTable[V]) (isNew bool) {
	node := s.open[from]
	if isNew = node == nil; isNew {
		s.nodes++
		node = &openNode[V]{from: from}
		s.open[from] = node
	}
	m.path = append(m.path, node)
	return isNew
}
