package resolver

// components finds the groups of nodes that can reach each other (strongly
// connected components, Tarjan's algorithm). Two nodes are in the same group
// if they have the same number. A node without a cycle is a group of its own.
//
// The open nodes are kept in a list and not on the stack of the program, so
// that no chain is too long.
func components(edges [][]int) []int {
	const unknown = -1
	type step struct {
		node int
		next int // position of the next edge
	}
	var (
		number    = make([]int, len(edges)) // order of the first visit, from 1
		lowest    = make([]int, len(edges)) // lowest number that the node can reach in its group
		component = make([]int, len(edges))
		pending   []int // visited nodes whose group is not known yet
		steps     []step
		visited   int
		count     int
	)
	for i := range component {
		component[i] = unknown
	}
	visit := func(node int) {
		visited++
		number[node], lowest[node] = visited, visited
		pending = append(pending, node)
		steps = append(steps, step{node: node})
	}
	for start := range edges {
		if number[start] > 0 {
			continue
		}
		visit(start)
		for len(steps) > 0 {
			current := &steps[len(steps)-1]
			node := current.node
			if current.next < len(edges[node]) {
				target := edges[node][current.next]
				current.next++
				if number[target] == 0 {
					visit(target)
				} else if component[target] == unknown {
					lowest[node] = min(lowest[node], number[target])
				}
				continue
			}
			steps = steps[:len(steps)-1]
			if len(steps) > 0 {
				before := steps[len(steps)-1].node
				lowest[before] = min(lowest[before], lowest[node])
			}
			if lowest[node] == number[node] {
				for component[node] == unknown {
					last := len(pending) - 1
					component[pending[last]] = count
					pending = pending[:last]
				}
				count++
			}
		}
	}
	return component
}

// groupsOf returns a number for each file, and the files with each number. It is
// the same for files that include each other. All others have a larger one than
// what they include. Directives in procedures do not count.
func groupsOf(scopes [][]*scope) (group []int, files [][]int) {
	edges := make([][]int, len(scopes))
	for i, inFile := range scopes {
		if inFile != nil {
			edges[i] = inFile[0].included
		}
	}
	group = components(edges)
	for file, number := range group {
		for len(files) <= number {
			files = append(files, nil)
		}
		files[number] = append(files[number], file)
	}
	return group, files
}
