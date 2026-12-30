package resolver

import (
	"cmp"

	"legacyscope/internal/model"
)

// meaning is what a name can stand for in a place. It is 0 if the name is not
// declared.
type meaning uint8

const (
	variable meaning = 1 << iota
	callable         // a procedure or prototype
)

// places are the files and procedures of a project, with all that is needed to
// judge the constants in them. The number of a file is the index of its
// reading. The numbers of the procedures follow.
//
// judge goes through the files once, from the included to the including ones,
// for all names together. The table of a file shares its parts with those of the
// files that it includes, and only what is different costs time and memory.
//
// The meaning in files that include each other depends on the file in which a
// search starts. Trying all of them would take too long, so such a file can
// have both meanings.
type places struct {
	scopes     []*scope // nil if nothing is declared in a file
	procedures map[*scope]int
	declared   []map[*doubtful]meaning // in the place itself, without the constants
	constants  [][]doubtfulConstant

	// groups contains a number for each file. It is the same for files that
	// include each other. All others have a larger one than what they include.
	groups []int

	files    []*nameTable         // what the names mean in a file and in all that it includes
	first    *sharedTables[entry] // the first table comes before the second one
	either   *sharedTables[entry] // both have the same right
	waiting  *sharedTables[*declarationAt]
	verdicts map[declarationAt]verdict

	isReported map[*constantSet]bool  // so that no search goes through them again
	isAsked    map[[2]*nameTable]bool // tables of procedures and files that were compared
}

type doubtfulConstant struct {
	*doubtful
	number int // in the list of the constants with this name
}

// nameTable contains the names by their numbers.
type nameTable = sharedTable[entry]

// entry says what a name means. The constants with this name in the same files
// are waiting: it is not callable here, but it could be in a file that includes
// them.
type entry struct {
	meaning meaning
	waiting *constantSet
}

// constantSet contains constants with the same name by their numbers.
type constantSet = sharedTable[*declarationAt]

func newPlaces(scopes [][]*scope) *places {
	p := &places{procedures: map[*scope]int{}, verdicts: map[declarationAt]verdict{}, isReported: map[*constantSet]bool{}, isAsked: map[[2]*nameTable]bool{}}
	edges := make([][]int, len(scopes))
	for i, inFile := range scopes {
		var file *scope
		if inFile != nil {
			file = inFile[0]
			edges[i] = file.included
		}
		p.scopes = append(p.scopes, file)
	}
	p.groups = components(edges)
	for _, inFile := range scopes {
		for _, s := range inFile {
			if s != nil && len(s.included) > 0 {
				p.add(s)
			}
		}
	}
	return p
}

// add returns the number of a file or a procedure. A procedure that includes
// nothing gets it here.
func (p *places) add(s *scope) int {
	if s.parent == nil {
		return s.reading
	}
	number, isKnown := p.procedures[s]
	if !isKnown {
		number = len(p.scopes)
		p.procedures[s] = number
		p.scopes = append(p.scopes, s)
	}
	return number
}

// enter takes the names over. It must be called once, after all places are
// added.
func (p *places) enter(names []*doubtful) {
	p.declared, p.constants = make([]map[*doubtful]meaning, len(p.scopes)), make([][]doubtfulConstant, len(p.scopes))
	byName, most := make(map[string]*doubtful, len(names)), 0
	for i, d := range names {
		d.number, byName[d.name] = i, d
		most = max(most, len(d.constants))
		for number, place := range d.places {
			p.constants[place] = append(p.constants[place], doubtfulConstant{d, number})
		}
	}
	for place, s := range p.scopes {
		if s == nil {
			continue
		}
		for name := range s.names {
			p.declare(place, byName[name])
		}
		for name := range s.fields {
			p.declare(place, byName[name])
		}
	}
	p.first = newSharedTables(len(names), func(a, b entry) entry {
		return p.judged(entry{cmp.Or(a.meaning, b.meaning), p.waiting.merge(a.waiting, b.waiting)})
	})
	p.either = newSharedTables(len(names), func(a, b entry) entry {
		return p.judged(entry{a.meaning | b.meaning, p.waiting.merge(a.waiting, b.waiting)})
	})
	p.waiting = newSharedTables(most, func(a, _ *declarationAt) *declarationAt { return a })
}

// declare enters what a name stands for in the place itself.
func (p *places) declare(place int, d *doubtful) {
	if d == nil {
		return
	}
	found := p.scopes[place].find(d.name)
	if found == nil {
		return
	}
	if p.declared[place] == nil {
		p.declared[place] = map[*doubtful]meaning{}
	}
	p.declared[place][d] = callable
	if found.Kind == model.DeclarationVariable {
		p.declared[place][d] = variable
	}
}

// judge returns the verdicts on all constants.
func (p *places) judge() map[declarationAt]verdict {
	var groups [][]int
	for file, group := range p.groups {
		for len(groups) <= group {
			groups = append(groups, nil)
		}
		groups[group] = append(groups[group], file)
	}
	p.files = make([]*nameTable, len(p.groups))
	for _, files := range groups {
		p.judgeFiles(files)
	}
	for place := len(p.files); place < len(p.scopes); place++ {
		p.judgeProcedure(place)
	}
	return p.verdicts
}

// judgeFiles judges the constants in a file, or in files that include each
// other, and in all that they include.
func (p *places) judgeFiles(files []int) {
	var all *nameTable
	for _, file := range files {
		all = p.either.merge(all, p.read(file))
	}
	for _, file := range files {
		for _, c := range p.constants[file] {
			if e := p.first.get(all, c.doubtful.number); p.judgeConstant(file, c, e.meaning) {
				e.waiting = p.waiting.with(e.waiting, c.number, &c.constants[c.number])
				all = p.first.with(all, c.doubtful.number, e)
			}
		}
	}
	for _, file := range files {
		p.files[file] = all
		if len(files) > 1 {
			p.files[file] = p.declareAll(all, file)
		}
	}
}

func (p *places) judgeProcedure(place int) {
	t, file := p.read(place), p.files[p.scopes[place].reading]
	p.ask(t, file)
	for _, c := range p.constants[place] {
		p.judgeConstant(place, c, cmp.Or(p.first.get(t, c.doubtful.number).meaning, p.first.get(file, c.doubtful.number).meaning))
	}
}

// ask judges the constants whose name a procedure does not know. Its file
// decides what the name means there.
func (p *places) ask(inProcedure, inFile *nameTable) {
	both := [2]*nameTable{inProcedure, inFile}
	if inProcedure == nil || inFile == nil || p.isAsked[both] {
		return
	}
	p.isAsked[both] = true
	if inProcedure.value.meaning == 0 && inFile.value.meaning&callable != 0 {
		p.report(inProcedure.value.waiting)
	}
	for i, part := range inProcedure.parts {
		p.ask(part, inFile.parts[i])
	}
}

// judgeConstant enters the verdict on a constant, if the place where it stands
// is enough for one. It returns true if files that include it have to decide.
func (p *places) judgeConstant(place int, c doubtfulConstant, m meaning) bool {
	own, at := p.declared[place][c.doubtful], c.constants[c.number]
	switch {
	case cmp.Or(own, m) == callable:
		p.verdicts[at] = damaged
	case own != 0:
		// A variable has the name in the same scope, so the first of the two
		// declarations counts for everybody.
	case m&callable != 0:
		p.verdicts[at] = contextual
	default:
		return true
	}
	return false
}

// read returns what the names mean in a place. Its own declarations count
// first, then those of the files that it includes, in their order. Files that
// include this one again are left out.
func (p *places) read(place int) *nameTable {
	s := p.scopes[place]
	if s == nil {
		return nil
	}
	t := p.declareAll(nil, place)
	for _, file := range s.included {
		if s.parent != nil || p.groups[file] != p.groups[place] {
			t = p.first.merge(t, p.files[file])
		}
	}
	return t
}

// declareAll returns a table in which the names have the meaning that the place
// itself gives them.
func (p *places) declareAll(t *nameTable, place int) *nameTable {
	for d, m := range p.declared[place] {
		t = p.first.with(t, d.number, p.judged(entry{m, p.first.get(t, d.number).waiting}))
	}
	return t
}

// judged enters the verdict on the constants of an entry if its name is callable.
// They need not wait any longer.
func (p *places) judged(e entry) entry {
	if e.meaning&callable != 0 {
		p.report(e.waiting)
		e.waiting = nil
	}
	return e
}

// report enters the verdict on constants whose name is callable in a file that
// includes them.
func (p *places) report(constants *constantSet) {
	if constants == nil || p.isReported[constants] {
		return
	}
	p.isReported[constants] = true
	if constants.value != nil {
		p.verdicts[*constants.value] = contextual
	}
	for _, part := range constants.parts {
		p.report(part)
	}
}
