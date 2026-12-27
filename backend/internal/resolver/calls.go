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
	for i, file := range files.Files {
		if file.Unit != nil {
			r.resolveCalls(i, file.Unit.References)
		}
	}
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

	// unanalyzed contains the paths of the files that were not analyzed and are
	// not copybooks, by the name of the program that they could contain.
	unanalyzed map[string][]string

	// holders contains what the symbolic external name of a prototype or a
	// procedure stands for where it is given; nil if it is not declared there.
	holders map[*symbol]*symbol

	external map[string]bool // identifiers of the external entities in the result
	result   *Calls

	// About the file whose calls are being resolved:
	prototypes map[use]outcome          // earlier results
	written    map[model.Dependency]int // indexes in the result, by dependency without its resolution
	reported   map[problemAt]bool
}

type procedures struct {
	symbols []*symbol
	files   []int // of each symbol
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

type problem struct {
	code    model.DiagnosticCode
	message string
}

type problemAt struct {
	problem
	place model.SourceLocation
}

func newCallResolver(files *Result, entities *Entities, config Config) *callResolver {
	r := &callResolver{
		lookup:     newLookup(files, entities.symbols),
		entities:   entities,
		exports:    entities.symbols.exports,
		commands:   map[string]bool{},
		procedures: map[string]*procedures{},
		unanalyzed: map[string][]string{},
		external:   map[string]bool{},
		holders:    map[*symbol]*symbol{},
		result:     &Calls{},
	}
	for _, name := range config.CommandPrograms {
		r.commands[strings.ToUpper(name)] = true
	}
	for i, file := range files.Files {
		if file.Unit == nil {
			if file.Role == nil {
				name := programName(file.Path)
				r.unanalyzed[name] = append(r.unanalyzed[name], file.Path)
			}
			continue
		}
		for n, d := range file.Unit.Declarations {
			// A duplicate has no scope.
			if d.Kind == model.DeclarationProcedure && d.LinkageName == nil && r.scopes[i][n+1] != nil {
				r.addProcedure(d.Name, r.scopes[i][0].names[d.Name].entity)
			}
		}
	}
	r.findHolders(files.Files)
	r.resolveExports()
	for name, exports := range r.exports {
		for _, s := range exports {
			r.addProcedure(name, s)
		}
	}
	for _, p := range r.procedures {
		slices.SortStableFunc(p.symbols, byFile)
		for _, s := range p.symbols {
			p.files = append(p.files, s.scope.file)
		}
	}
	return r
}

func (r *callResolver) addProcedure(name string, s *symbol) {
	if r.procedures[name] == nil {
		r.procedures[name] = &procedures{}
	}
	r.procedures[name].symbols = append(r.procedures[name].symbols, s)
}

func byFile(a, b *symbol) int { return cmp.Compare(a.scope.file, b.scope.file) }

// resolveCalls creates the dependencies and diagnostics for the calls in one
// file.
func (r *callResolver) resolveCalls(file int, references []model.Reference) {
	r.prototypes, r.written, r.reported = map[use]outcome{}, map[model.Dependency]int{}, map[problemAt]bool{}
	for _, reference := range references {
		if reference.Type != model.DependencyCalls {
			continue
		}
		from := r.scopes[file][reference.Owner]
		if from == nil {
			continue // in a procedure that is not used
		}
		found := r.resolveCall(from, reference.Name.Text)
		for _, target := range found.targets {
			r.addDependency(model.Dependency{Source: from.owner.ID(), Target: target, Type: model.DependencyCalls, Evidence: reference.Location}, found.resolution)
		}
		for _, p := range found.problems {
			if at := (problemAt{p, reference.Location}); !r.reported[at] {
				r.reported[at] = true
				r.report(p, reference.Location)
			}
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
	case s.Kind == model.DeclarationVariable:
		return outcome{}
	}
	file := r.scopes[from.file][0]
	used := use{s, from}
	if len(from.included) == 0 {
		used.place = file
	}
	found, isKnown := r.prototypes[used]
	if !isKnown {
		if s.scope.file == from.file {
			at = file // the prototype does not belong to what a procedure includes
		}
		found = r.resolvePrototype(used, at)
		r.prototypes[used] = found
	}
	return found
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
		first := r.nearest(at, p.files)
		if first < 0 {
			continue
		}
		end := first + 1
		for end < len(p.files) && p.files[end] == p.files[first] {
			end++
		}
		return p.symbols[first:end]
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

// addDependency adds a dependency unless there is the same one already. If
// only one of them is exact, that is what counts.
func (r *callResolver) addDependency(d model.Dependency, resolution model.Resolution) {
	i, isKnown := r.written[d]
	if !isKnown {
		i = len(r.result.Dependencies)
		r.written[d] = i
		r.result.Dependencies = append(r.result.Dependencies, d)
	}
	if !isKnown || resolution == model.ResolutionExact {
		r.result.Dependencies[i].Resolution = resolution
	}
}

func (r *callResolver) report(p problem, location model.SourceLocation) {
	// The only possible error is an unknown code, and all codes here are constants.
	diagnostic, _ := model.NewDiagnostic(p.code, model.FileID(location.File), &location, p.message)
	r.result.Diagnostics = append(r.result.Diagnostics, diagnostic)
}
