package resolver

import (
	"fmt"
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
	r.resolveExports()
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
	locals   map[string][]*symbol // other procedures by name
	commands map[string]bool      // names of programs that run a command

	// unanalyzed contains the paths of the files that were not analyzed and are
	// not copybooks, by the name of the program that they could contain.
	unanalyzed map[string][]string

	external map[string]bool     // identifiers of the external entities in the result
	holders  map[*symbol]*symbol // what the external name of a symbol stands for where it is given
	result   *Calls

	// About the file whose calls are being resolved:
	prototypes map[*symbol]outcome      // earlier results
	written    map[model.Dependency]int // indexes in the result, by dependency without its resolution
	reported   map[problemAt]bool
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
		locals:     map[string][]*symbol{},
		commands:   map[string]bool{},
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
				r.locals[d.Name] = append(r.locals[d.Name], r.scopes[i][0].names[d.Name].entity)
			}
		}
	}
	return r
}

// resolveCalls creates the dependencies and diagnostics for the calls in one
// file.
func (r *callResolver) resolveCalls(file int, references []model.Reference) {
	r.prototypes, r.written, r.reported = map[*symbol]outcome{}, map[model.Dependency]int{}, map[problemAt]bool{}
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
	s := r.find(from, name)
	switch {
	case s == nil:
		return failure(model.DiagnosticUnknownSymbol, "\"%s\" is used like a call, but it is not declared in this file or in the files it includes.", name)
	case s.Kind == model.DeclarationProcedure:
		return outcome{targets: []string{s.id}, resolution: model.ResolutionExact}
	case s.Kind == model.DeclarationVariable:
		return outcome{}
	}
	found, isKnown := r.prototypes[s]
	if !isKnown {
		found = r.resolvePrototype(from.file, s)
		r.prototypes[s] = found
	}
	return found
}

// procedures returns the procedures that a prototype with the given external
// name can mean in a file. A procedure in the file itself or in a file that it
// includes is part of the same module, so it need not be exported.
func (r *callResolver) procedures(file int, name string) []*symbol {
	exports, locals := r.exports[name], r.locals[name]
	if len(exports)+len(locals) == 0 {
		return nil
	}
	r.enter(file)
	var nearest []*symbol
	for _, list := range [][]*symbol{locals, exports} {
		for _, s := range list {
			at := r.position[s.scope.file]
			if at < 0 || len(nearest) > 0 && at > r.position[nearest[0].scope.file] {
				continue
			}
			if len(nearest) > 0 && at < r.position[nearest[0].scope.file] {
				nearest = nearest[:0]
			}
			nearest = append(nearest, s)
		}
	}
	if len(nearest) > 0 {
		return nearest
	}
	return exports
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
