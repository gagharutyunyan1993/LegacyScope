package resolver

import "cmp"

// answers contains the nearest files for all lists together (see nearest). A
// file takes over the answers of the files that it includes, in their order, so
// files and procedures that include the same ones share them, also the answer
// that there is none.
//
// They are prepared step by step, and only for the scopes that are given and
// for the files that these include. What is complete is kept.
type answers struct {
	scopes   [][]*scope
	lists    [][]int
	declared [][]int // numbers of the lists that contain the file

	parts       []*answersPart // of each file; the same for files that include each other
	ofProcedure map[*scope]*answersPart
	first       *sharedTables[int] // the first table comes before the second one
	either      *sharedTables[int] // in files that include each other

	at    *scope         // what is prepared at the moment
	open  []*answersPart // a part comes after those that need it
	start int            // number of steps that must be allowed before anything is prepared
	steps int
}

// answersPart contains the answers for a procedure or a file. Files that include
// each other are one part, because each of them leads to all others.
type answersPart struct {
	scopes []*scope   // nil if nothing is declared in a file
	table  *fileTable // of the scopes that were read
	isDone bool

	next     int        // the scope that is read at the moment
	included int        // number of its files whose answers are in reading
	reading  *fileTable // answers for this scope alone
}

// fileTable contains the answer for each list: the number of the file and one
// more, or uncertain.
type fileTable = sharedTable[int]

// uncertain is the answer if files that include each other do not agree. Then it
// depends on the one where the search starts.
const uncertain = -1

// stepsOfNode is the time for a new node of a table, measured in steps of a
// walk.
const stepsOfNode = 8

func newAnswers(scopes [][]*scope, lists [][]int) *answers {
	a := &answers{scopes: scopes, lists: lists, ofProcedure: map[*scope]*answersPart{}, start: len(scopes)}
	for _, files := range lists {
		a.start += len(files)
	}
	for _, inFile := range scopes {
		if inFile != nil {
			a.start += len(inFile[0].included)
		}
	}
	a.start *= stepsOfNode
	return a
}

// areComplete reports whether all answers for a scope are prepared.
func (a *answers) areComplete(at *scope) bool {
	p := a.ofProcedure[at]
	if at.parent == nil && a.parts != nil {
		p = a.parts[at.reading]
	}
	return p != nil && p.isDone
}

// find returns the answer for a list, or -1 if there is no such file. The second
// result is false if the answers are not complete or do not contain it.
func (a *answers) find(at *scope, list int) (file int, isKnown bool) {
	if !a.areComplete(at) {
		return -1, false
	}
	found := a.first.get(a.partOf(at).table, list)
	return found - 1, found != uncertain
}

// prepare works on the answers for a scope, until they are complete or until the
// number of all steps so far has reached the limit. It returns true if they are
// complete.
func (a *answers) prepare(at *scope, limit int) bool {
	if limit < a.start {
		return false
	}
	if a.parts == nil {
		a.begin()
	}
	wanted := a.partOf(at)
	if a.at != at {
		a.at, a.open = at, append(a.open[:0], wanted)
	}
	for !wanted.isDone && a.work() < limit {
		a.steps++
		if last := len(a.open) - 1; a.open[last].isDone {
			a.open = a.open[:last]
		} else {
			a.advance(a.open[last])
		}
	}
	return wanted.isDone
}

// work returns the number of steps so far.
func (a *answers) work() int { return a.steps + stepsOfNode*(a.first.nodes+a.either.nodes) }

// begin finds the files that include each other.
func (a *answers) begin() {
	a.steps = a.start
	a.declared, a.parts = make([][]int, len(a.scopes)), make([]*answersPart, len(a.scopes))
	for number, files := range a.lists {
		for _, file := range files {
			a.declared[file] = append(a.declared[file], number)
		}
	}
	for _, files := range groupsOf(a.scopes) {
		p := &answersPart{}
		for _, file := range files {
			a.parts[file] = p
			if a.scopes[file] != nil {
				p.scopes = append(p.scopes, a.scopes[file][0])
			}
		}
	}
	a.first = newSharedTables(len(a.lists), func(a, b int) int { return cmp.Or(a, b) })
	a.either = newSharedTables(len(a.lists), func(a, b int) int {
		if a != b {
			return uncertain
		}
		return a
	})
}

func (a *answers) partOf(at *scope) *answersPart {
	if at.parent == nil {
		return a.parts[at.reading]
	}
	p := a.ofProcedure[at]
	if p == nil {
		p = &answersPart{scopes: []*scope{at}}
		a.ofProcedure[at] = p
	}
	return p
}

// advance adds the answers of one included file, or notices that they have to be
// prepared before.
func (a *answers) advance(p *answersPart) {
	if p.next == len(p.scopes) {
		p.isDone, p.reading = true, nil
		return
	}
	s := p.scopes[p.next]
	if p.included == 0 && p.reading == nil && s.parent == nil {
		for _, number := range a.declared[s.reading] {
			p.reading = a.first.with(p.reading, number, s.reading+1) // the file itself comes first
		}
	}
	if p.included == len(s.included) {
		p.table = a.either.merge(p.table, p.reading)
		p.next, p.included, p.reading = p.next+1, 0, nil
		return
	}
	included := a.parts[s.included[p.included]]
	if included != p && !included.isDone {
		a.open = append(a.open, included)
		return
	}
	if included != p { // otherwise the file is read with the others of this part
		p.reading = a.first.merge(p.reading, included.table)
	}
	p.included++
}
