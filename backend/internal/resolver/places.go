package resolver

import (
	"cmp"
	"maps"
	"slices"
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
// for all names together. Each file takes over the table of what it includes
// and enters only what is different, so a long chain of files does not cost
// more than what is declared in it.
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
	groups   []int
	isCircle []bool       // groups of several files
	tables   []*nameTable // of the groups
	verdicts map[declarationAt]verdict

	// open contains the names that a procedure does not know. Its file decides.
	open [][]openName
}

type openName struct {
	*doubtful
	waiting   *waiting           // in what the procedure includes
	constants []doubtfulConstant // in the procedure itself
}

type doubtfulConstant struct {
	*doubtful
	at declarationAt
}

// nameTable says what the names mean in a file, in all that it includes, or in
// files that include each other.
type nameTable struct {
	entries map[*doubtful]entry
	under   *nameTable // contains all other names
	uses    int        // how often the table is still needed; the last user may change it
}

type entry struct {
	meaning meaning
	waiting *waiting
}

// waiting contains constants in a file and in what it includes. The name is
// not callable there, but it could be in a file that includes them. Tables
// share these lists.
type waiting struct {
	constant declarationAt // if there are no parts
	parts    [2]*waiting
	isJudged bool // so that no search goes through the parts again
}

func newPlaces(scopes [][]*scope) *places {
	p := &places{procedures: map[*scope]int{}, verdicts: map[declarationAt]verdict{}}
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
	count := len(p.scopes)
	p.declared, p.constants, p.open = make([]map[*doubtful]meaning, count), make([][]doubtfulConstant, count), make([][]openName, count)
	for _, d := range names {
		for _, other := range d.others {
			if p.declared[other.place] == nil {
				p.declared[other.place] = map[*doubtful]meaning{}
			}
			p.declared[other.place][d] = other.meaning
		}
		for i, place := range d.places {
			p.constants[place] = append(p.constants[place], doubtfulConstant{d, d.constants[i]})
		}
	}
}

// step is a part of the work: a file, several files that include each other, or
// a procedure.
type step struct {
	places []int

	// Steps are sorted by these two. What nothing includes comes as early as
	// possible, so that a table is free again for the next file.
	group, kind int
}

const (
	includedFiles = iota
	otherFile     // nothing includes it, so it needs no table with all names
	procedure
	restOfProcedure // what it does not know; needs the table of its file
)

// steps returns all steps in their order and counts the uses of the tables.
func (p *places) steps() []step {
	count := 0
	for _, group := range p.groups {
		count = max(count, group+1)
	}
	byGroup, isIncluded := make([]step, count), make([]bool, count)
	p.tables, p.isCircle = make([]*nameTable, count), make([]bool, count)
	for i := range p.tables {
		p.tables[i] = &nameTable{entries: map[*doubtful]entry{}, uses: 1} // by its own step
	}
	last := func(place int) int { // the last group that the place needs
		group := -1
		for _, file := range p.includedFiles(place) {
			group = max(group, p.groups[file])
		}
		return group
	}
	for place := range p.scopes {
		for _, file := range p.includedFiles(place) {
			isIncluded[p.groups[file]] = true
			p.tables[p.groups[file]].uses++
		}
	}
	for file, group := range p.groups {
		byGroup[group].places = append(byGroup[group].places, file)
		byGroup[group].group = group
	}
	for group := range byGroup {
		s := &byGroup[group]
		p.isCircle[group] = len(s.places) > 1
		if !isIncluded[group] && !p.isCircle[group] {
			s.kind, s.group = otherFile, last(s.places[0])
		}
	}
	steps := slices.Clone(byGroup)
	for place := len(p.groups); place < len(p.scopes); place++ {
		around, group := p.groups[p.scopes[place].reading], last(place)
		p.tables[around].uses++
		steps = append(steps, step{[]int{place}, group, procedure}, step{[]int{place}, max(byGroup[around].group, group), restOfProcedure})
	}
	slices.SortStableFunc(steps, func(a, b step) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.kind, b.kind))
	})
	return steps
}

// includedFiles returns the files that a place includes, each of them once and
// in the order of the directives. Files of the same group are left out.
func (p *places) includedFiles(place int) []int {
	s := p.scopes[place]
	if s == nil {
		return nil
	}
	var files []int
	isKnown := map[int]bool{}
	for _, file := range s.included {
		if !isKnown[file] && (s.parent != nil || p.groups[file] != p.groups[place]) {
			isKnown[file] = true
			files = append(files, file)
		}
	}
	return files
}

// judge returns the verdicts on all constants.
func (p *places) judge() map[declarationAt]verdict {
	for _, s := range p.steps() {
		switch s.kind {
		case procedure:
			p.judgeProcedure(s.places[0])
		case restOfProcedure:
			p.judgeRest(s.places[0])
		default:
			p.judgeFiles(s)
		}
	}
	return p.verdicts
}

func (p *places) judgeFiles(s step) {
	all := p.tables[p.groups[s.places[0]]]
	var changed []*doubtful
	for _, file := range s.places {
		t, changedHere := p.read(file, s.kind == includedFiles)
		changed = append(changed, changedHere...)
		if len(t.entries) > len(all.entries) {
			t.entries, all.entries = all.entries, t.entries
		}
		if t.under != nil {
			all.under = t.under
		}
		for d, e := range t.entries { // of files that include each other
			old := all.entries[d]
			all.entries[d] = entry{old.meaning | e.meaning, join(old.waiting, e.waiting)}
			changed = append(changed, d)
		}
	}
	for _, d := range changed {
		if e := all.get(d); e.meaning&callable != 0 {
			p.report(e.waiting)
		}
	}
	for _, file := range s.places {
		for _, c := range p.constants[file] {
			if p.judgeConstant(file, c, all.get(c.doubtful).meaning) {
				e := all.get(c.doubtful)
				e.waiting = join(e.waiting, &waiting{constant: c.at})
				all.entries[c.doubtful] = e
			}
		}
	}
	all.release()
}

func (p *places) judgeProcedure(place int) {
	names := p.unknownToFile(place)
	t, changed := p.read(place, false)
	for _, d := range changed {
		if e := t.get(d); e.meaning&callable != 0 {
			p.report(e.waiting)
		}
	}
	for _, d := range names {
		if e := t.get(d); e.meaning == 0 && e.waiting != nil {
			p.open[place] = append(p.open[place], openName{doubtful: d, waiting: e.waiting})
		}
	}
	for _, c := range p.constants[place] {
		if m := t.get(c.doubtful).meaning; m == 0 {
			p.open[place] = append(p.open[place], openName{doubtful: c.doubtful, constants: []doubtfulConstant{c}})
		} else {
			p.judgeConstant(place, c, m)
		}
	}
	t.release()
	if len(p.open[place]) == 0 {
		p.tables[p.groups[p.scopes[place].reading]].release() // free for the next file
	}
}

// unknownToFile returns the names of constants that a procedure includes, but
// its file does not. If the file includes them, too, and the name is callable
// there, this is already found when the file is judged.
func (p *places) unknownToFile(place int) []*doubtful {
	file := p.scopes[place].reading
	inFile := p.includedFiles(file)
	if len(inFile) == 0 && len(p.declared[file]) == 0 && !p.isCircle[p.groups[file]] {
		return nil // the file knows no names
	}
	var names []*doubtful
	for _, included := range p.includedFiles(place) {
		if !slices.Contains(inFile, included) {
			names = slices.AppendSeq(names, maps.Keys(p.tables[p.groups[included]].entries))
		}
	}
	return names
}

func (p *places) judgeRest(place int) {
	if len(p.open[place]) == 0 {
		return
	}
	file := p.scopes[place].reading
	around := p.tables[p.groups[file]]
	for _, name := range p.open[place] {
		m := cmp.Or(p.declared[file][name.doubtful], around.get(name.doubtful).meaning)
		if m&callable != 0 {
			p.report(name.waiting)
		}
		for _, c := range name.constants {
			p.judgeConstant(place, c, m)
		}
	}
	around.release()
}

// judgeConstant enters the verdict on a constant, if the place where it stands
// is enough for one. It returns true if files that include it have to decide.
func (p *places) judgeConstant(place int, c doubtfulConstant, m meaning) bool {
	own := p.declared[place][c.doubtful]
	switch {
	case cmp.Or(own, m) == callable:
		p.verdicts[c.at] = damaged
	case own != 0:
		// A variable has the name in the same scope, so the first of the two
		// declarations counts for everybody.
	case m&callable != 0:
		p.verdicts[c.at] = contextual
	default:
		return true
	}
	return false
}

// read returns what the names mean in a place. Its own declarations count
// first, then those of the files that it includes, in their order. The second
// result contains all names that can mean something else than in the largest of
// these files. The table is complete only if it is kept for other files.
func (p *places) read(place int, isKept bool) (*nameTable, []*doubtful) {
	t := &nameTable{entries: map[*doubtful]entry{}, uses: 1}
	var changed []*doubtful
	set := func(d *doubtful, e entry) {
		t.entries[d] = e
		changed = append(changed, d)
	}
	files := p.includedFiles(place)
	if len(files) > 0 {
		largest := 0
		for i, file := range files {
			if len(p.tables[p.groups[file]].entries) > len(p.tables[p.groups[files[largest]]].entries) {
				largest = i
			}
		}
		t.takeOver(p.tables[p.groups[files[largest]]], isKept)
		for d, m := range p.different(files[largest]) {
			set(d, entry{m, t.get(d).waiting})
		}
		add := func(file int, isBefore bool) {
			from, different := p.tables[p.groups[file]], p.different(file)
			for d, e := range from.entries {
				if m := different[d]; m != 0 {
					e.meaning = m
				}
				old := t.get(d)
				first, second := old.meaning, e.meaning
				if isBefore {
					first, second = second, first
				}
				set(d, entry{cmp.Or(first, second), join(old.waiting, e.waiting)})
			}
			from.release()
		}
		for i := largest - 1; i >= 0; i-- {
			add(files[i], true)
		}
		for _, file := range files[largest+1:] {
			add(file, false)
		}
	}
	for d, m := range p.declared[place] {
		set(d, entry{m, t.get(d).waiting})
	}
	return t, changed
}

// different returns the names that mean something else in a file than in the
// table of its group.
func (p *places) different(file int) map[*doubtful]meaning {
	if p.isCircle[p.groups[file]] {
		return p.declared[file]
	}
	return nil
}

// report enters the verdict on constants whose name is callable in a file that
// includes them.
func (p *places) report(w *waiting) {
	open := []*waiting{w}
	for len(open) > 0 {
		w, open = open[len(open)-1], open[:len(open)-1]
		if w == nil || w.isJudged {
			continue
		}
		w.isJudged = true
		if w.parts[0] == nil {
			p.verdicts[w.constant] = contextual
		} else {
			open = append(open, w.parts[:]...)
		}
	}
}

func join(a, b *waiting) *waiting {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return &waiting{parts: [2]*waiting{a, b}}
}

func (t *nameTable) get(d *doubtful) entry {
	e, isKnown := t.entries[d]
	if !isKnown && t.under != nil {
		return t.under.entries[d]
	}
	return e
}

// takeOver fills an empty table with the entries of another one. A table that
// is kept needs its own entries. All others look the rest up in the other one.
func (t *nameTable) takeOver(from *nameTable, isKept bool) {
	switch {
	case !isKept:
		t.under = from // released together with t
		return
	case from.uses == 1:
		t.entries = from.entries
	default:
		t.entries = maps.Clone(from.entries)
	}
	from.release()
}

func (t *nameTable) release() {
	t.uses--
	if t.uses > 0 {
		return
	}
	t.entries = nil
	if t.under != nil {
		t.under.release()
	}
}
