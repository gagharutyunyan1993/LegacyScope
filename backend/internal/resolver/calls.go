package resolver

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// Config contains what the resolver cannot find out from the code.
type Config struct {
	// CommandPrograms are the names of the programs that run a command, which
	// they get as text. Such a command can start any other program.
	CommandPrograms []string
}

// DefaultConfig returns the configuration for IBM i.
func DefaultConfig() Config {
	return Config{CommandPrograms: []string{"QCMDEXC"}}
}

// Calls is the result of ResolveCalls. Nothing in it is numbered yet.
type Calls struct {
	// Programs and Procedures are called, but no analyzed file defines them.
	Programs   []model.Program
	Procedures []model.Procedure

	// Exports are the external names of procedures that are given by a constant.
	// BuildEntities could not know them.
	Exports []ResolvedExport

	Dependencies []model.Dependency
	Diagnostics  []model.Diagnostic
}

// ResolvedExport is the external name of an exported procedure.
type ResolvedExport struct {
	ProcedureID  string
	ExternalName string
}

// ResolveCalls finds out what the possible calls in the files refer to. The
// arguments are the results of ResolveIncludes and of BuildEntities for the
// same project. They are not changed.
func ResolveCalls(files *Result, entities *Entities, config Config) *Calls {
	r := newCallResolver(files, entities, config)
	for i, reading := range files.Readings {
		if reading.Unit != nil {
			r.resolveCalls(i, reading.Unit.References)
		}
	}
	r.result.Dependencies, r.result.Diagnostics = r.found.dependencies, r.found.diagnostics
	return r.result
}

type callResolver struct {
	*lookup
	entities *Entities
	exports  map[string][]*symbol // exported procedures by external name
	commands map[string]bool      // names of programs that run a command

	// procedures contains the procedures that a prototype with an external name
	// can mean in the same module: those that are exported with this name, and
	// others with this name of their own. They are in the order of the files.
	procedures map[string]*procedures
	modules    *nearest // finds the nearest included file with one of them

	// unanalyzed contains the paths of the files that were not analyzed and are
	// not copybooks, by the name of the program that they could contain.
	unanalyzed map[string][]string

	// holders contains what the symbolic external name of a prototype or a
	// procedure stands for where it is given; nil if it is not declared there.
	holders map[*symbol]*symbol

	external map[string]bool // identifiers of the external entities in the result
	found    *findings
	result   *Calls

	prototypes map[use]outcome // earlier results for the file whose calls are being resolved
}

type procedures struct {
	symbols []*symbol
	files   []int // of each symbol: index of the reading
	list    int   // of these files in callResolver.modules, or noList
}

// use is a prototype with the place where it is used: the calling procedure if
// it includes files itself, because the external name and the procedure behind
// it can depend on them, otherwise the file.
type use struct {
	prototype *symbol
	place     *scope
}

// outcome is what a call leads to.
type outcome struct {
	targets    []string // identifiers
	resolution model.Resolution
	problems   []problem
}

func newCallResolver(files *Result, entities *Entities, config Config) *callResolver {
	r := &callResolver{
		lookup:     newLookup(entities.symbols, namesInCalls(files)),
		entities:   entities,
		exports:    entities.symbols.exports,
		commands:   map[string]bool{},
		procedures: map[string]*procedures{},
		unanalyzed: map[string][]string{},
		external:   map[string]bool{},
		holders:    map[*symbol]*symbol{},
		found:      &findings{},
		result:     &Calls{},
	}
	for _, name := range config.CommandPrograms {
		r.commands[strings.ToUpper(name)] = true
	}
	for i, reading := range files.Readings {
		if reading.Unit == nil {
			if file := files.Files[reading.File]; file.Role == nil {
				name := programName(file.Path)
				r.unanalyzed[name] = append(r.unanalyzed[name], file.Path)
			}
			continue
		}
		for n, d := range reading.Unit.Declarations {
			// A duplicate has no scope.
			if d.Kind == model.DeclarationProcedure && d.LinkageName == nil && r.scopes[i][n+1] != nil {
				r.addProcedure(d.Name, r.scopes[i][0].names[d.Name].entity)
			}
		}
	}
	r.findHolders(files.Readings)
	r.resolveExports()
	for name, exports := range r.exports {
		for _, s := range exports {
			r.addProcedure(name, s)
		}
	}
	var included []*procedures // those in a file that something includes
	for _, p := range r.procedures {
		slices.SortStableFunc(p.symbols, byFile)
		for _, s := range p.symbols {
			p.files = append(p.files, s.scope.reading)
		}
		p.list = noList
		if slices.ContainsFunc(p.files, func(file int) bool { return r.isIncluded[file] }) {
			included = append(included, p)
		}
	}
	slices.SortFunc(included, func(a, b *procedures) int {
		return cmp.Or(byFile(a.symbols[0], b.symbols[0]), cmp.Compare(a.symbols[0].id, b.symbols[0].id))
	})
	var lists [][]int
	for i, p := range included {
		p.list = i
		lists = append(lists, p.files)
	}
	r.modules = newNearest(r.scopes, r.isIncluded, lists)
	return r
}

// namesInCalls returns the names that are used like a call, and those that
// contain an external name.
func namesInCalls(files *Result) map[string]bool {
	names := map[string]bool{}
	for _, reading := range files.Readings {
		if reading.Unit == nil {
			continue
		}
		for i := range reading.Unit.References {
			if r := &reading.Unit.References[i]; r.Type == model.DependencyCalls {
				names[r.Name.Text] = true
			}
		}
		for i := range reading.Unit.Declarations {
			if name := reading.Unit.Declarations[i].LinkageName; name != nil && name.Kind == model.NameSymbol {
				names[firstPart(name.Text)] = true
			}
		}
	}
	return names
}

func (r *callResolver) addProcedure(name string, s *symbol) {
	if r.procedures[name] == nil {
		r.procedures[name] = &procedures{}
	}
	r.procedures[name].symbols = append(r.procedures[name].symbols, s)
}

func byFile(a, b *symbol) int { return cmp.Compare(a.scope.reading, b.scope.reading) }

// resolveCalls creates the dependencies and diagnostics for the calls in one
// reading.
func (r *callResolver) resolveCalls(reading int, references []model.Reference) {
	r.prototypes = map[use]outcome{}
	for _, reference := range references {
		if reference.Type != model.DependencyCalls {
			continue
		}
		from := r.scopes[reading][reference.Owner]
		if from == nil {
			continue // in a procedure that is not used
		}
		found := r.resolveCall(from, reference.Name.Text)
		if reference.IsDeclaration {
			if s, _ := r.find(from, reference.Name.Text); s != nil && s.Kind != model.DeclarationVariable {
				found = failure(model.DiagnosticSyntaxError, "The statement has the form of a subfield or parameter, so \"%s\" is not taken as a call.", reference.Name.Text)
			}
		}
		for _, target := range found.targets {
			r.found.add(model.Dependency{Source: from.owner.ID(), Target: target, Type: model.DependencyCalls, Resolution: found.resolution, Evidence: reference.Location})
		}
		for _, p := range found.problems {
			r.found.report(p, reference.Location)
		}
	}
}

// resolveCall finds out what name(...) in the given scope is. An array has no
// outcome.
func (r *callResolver) resolveCall(from *scope, name string) outcome {
	s, at := r.find(from, name)
	switch {
	case s == nil:
		return failure(model.DiagnosticUnknownSymbol, "\"%s\" is used like a call, but no declaration of it is visible here.", name)
	case s.Kind == model.DeclarationProcedure:
		return outcome{targets: []string{s.id}, resolution: model.ResolutionExact}
	case s.MayBeCall:
		// A constant has no arguments, so this call shows that it is none.
		return failure(model.DiagnosticUnknownSymbol, "\"%s\" is used like a call, but it is only visible as a constant.", name)
	case s.Kind == model.DeclarationVariable:
		return outcome{}
	}
	file := r.scopes[from.reading][0]
	used := use{s, from}
	if len(from.included) == 0 {
		used.place = file
	}
	found, isKnown := r.prototypes[used]
	if !isKnown {
		if s.scope.reading == from.reading {
			at = file // the prototype does not belong to what a procedure includes
		}
		found = r.resolvePrototype(used, at)
		r.prototypes[used] = found
	}
	return found
}

func (p *procedures) inFile(file int) []*symbol {
	first, _ := slices.BinarySearch(p.files, file)
	end, _ := slices.BinarySearch(p.files, file+1)
	return p.symbols[first:end]
}

// proceduresFor returns the procedures that a prototype with the given
// external name can mean in a scope. A procedure in the file itself or in a
// file whose names are visible is part of the same module, so it need not be
// exported.
func (r *callResolver) proceduresFor(from *scope, name string) []*symbol {
	p := r.procedures[name]
	if p == nil {
		return nil
	}
	for at := from; at != nil; at = at.parent {
		if at.parent == nil {
			if own := p.inFile(at.reading); len(own) > 0 {
				return own
			}
		}
		if p.list != noList {
			if file := r.modules.file(at, p.list); file >= 0 {
				return p.inFile(file)
			}
		}
	}
	return r.exports[name]
}

// candidates returns the outcome for a name that fits the given entities.
func candidates(name, kind string, ids []string) outcome {
	if len(ids) < 2 {
		return outcome{targets: ids, resolution: model.ResolutionExact}
	}
	o := failure(model.DiagnosticAmbiguousReference, "The call of \"%s\" matches %d %s. All of them are taken as called.", name, len(ids), kind)
	o.targets, o.resolution = ids, model.ResolutionAmbiguous
	return o
}

// failure returns an outcome with one problem and no target.
func failure(code model.DiagnosticCode, format string, values ...any) outcome {
	return outcome{problems: []problem{{code, fmt.Sprintf(format, values...)}}}
}
