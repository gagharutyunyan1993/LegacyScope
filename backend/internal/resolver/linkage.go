package resolver

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// resolvePrototype finds the program or procedure that is called through a
// prototype. A symbolic external name that is not declared at the prototype is
// looked up from the given scope.
func (r *callResolver) resolvePrototype(used use, names *scope) outcome {
	prototype := used.prototype
	kind := "procedure"
	if *prototype.Linkage == model.LinkageProgram {
		kind = "program"
	}
	name, unknown := r.externalName(prototype, names, fmt.Sprintf("\"%s\" calls the %s whose name", prototype.Name, kind))
	switch {
	case unknown != nil:
		return outcome{problems: []problem{*unknown}}
	case *prototype.Linkage == model.LinkageProgram:
		return r.callProgram(prototype.Name, strings.ToUpper(name))
	}
	return r.callProcedure(used.place, prototype.Name, name)
}

// callProgram returns the outcome of calling the program with the given name.
func (r *callResolver) callProgram(calledAs, name string) outcome {
	var ids []string
	for _, i := range r.entities.symbols.programs[name] {
		ids = append(ids, r.entities.Programs[i].ID)
	}
	o := candidates(calledAs, "programs", ids)
	if len(ids) == 0 {
		id := model.ProgramID(name)
		if !r.external[id] {
			r.external[id] = true
			r.result.Programs = append(r.result.Programs, model.Program{ID: id, Name: name, External: true})
		}
		o.targets, o.problems = []string{id}, []problem{{model.DiagnosticUnknownProgram, r.unknownProgram(name)}}
	}
	if r.commands[name] {
		o.problems = append(o.problems, problem{model.DiagnosticDynamicCall, fmt.Sprintf("Program %s runs a command that is known only at run time and can start other programs.", name)})
	}
	return o
}

// unknownProgram returns the message for a program that no file defines. It
// names a file that could contain the program, but was not analyzed.
func (r *callResolver) unknownProgram(name string) string {
	files := r.unanalyzed[name]
	message := fmt.Sprintf("Program %s is called, but ", name)
	switch len(files) {
	case 0:
		return message + "its source is not in the project."
	case 1:
		return message + fmt.Sprintf("no analyzed file defines it. \"%s\" has the same name, but was not analyzed.", files[0])
	case 2:
		return message + fmt.Sprintf("no analyzed file defines it. \"%s\" and \"%s\" have the same name, but were not analyzed.", files[0], files[1])
	}
	return message + fmt.Sprintf("no analyzed file defines it. \"%s\" and %d other files have the same name, but were not analyzed.", files[0], len(files)-1)
}

// callProcedure returns the outcome of calling the procedure with the given
// external name from a scope.
func (r *callResolver) callProcedure(from *scope, calledAs, name string) outcome {
	var ids []string
	isKnown := map[string]bool{} // a file can have several readings
	for _, s := range r.proceduresFor(from, name) {
		if !isKnown[s.id] {
			isKnown[s.id] = true
			ids = append(ids, s.id)
		}
	}
	if len(ids) > 0 {
		return candidates(calledAs, "procedures", ids)
	}
	o := failure(model.DiagnosticUnknownProcedure, "Procedure %s is called, but its source is not in the project.", name)
	id := model.ExternalProcedureID(name)
	if !r.external[id] {
		r.external[id] = true
		r.result.Procedures = append(r.result.Procedures, model.Procedure{ID: id, Name: name, External: true})
	}
	o.targets, o.resolution = []string{id}, model.ResolutionExact
	return o
}

// findHolders looks up the symbols that contain the external names of
// prototypes and exported procedures, each of them where the name is given.
func (r *callResolver) findHolders(readings []Reading) {
	for i, reading := range readings {
		if reading.Unit == nil {
			continue
		}
		for n := range reading.Unit.Declarations {
			d := &reading.Unit.Declarations[n]
			if d.LinkageName == nil || d.LinkageName.Kind != model.NameSymbol || r.scopes[i][d.Owner] == nil {
				continue
			}
			from := r.scopes[i][d.Owner]
			s := from.names[d.Name].prototype
			if d.Kind == model.DeclarationProcedure {
				s, from = from.names[d.Name].entity, r.scopes[i][n+1]
			}
			if s == nil || s.Declaration != d {
				continue // a duplicate
			}
			r.holders[s], _ = r.find(from, holderName(s))
		}
	}
}

// holderName returns the name of the symbol that contains an external name:
// the first part of names.report.
func holderName(s *symbol) string { return firstPart(s.LinkageName.Text) }

// firstPart returns the name of a structure if the text names a field in it.
func firstPart(name string) string {
	first, _, _ := strings.Cut(name, ".")
	return first
}

// externalName returns the external name of a prototype or an exported
// procedure.
//
// A symbol that is not declared where the name is given can be declared where
// the copybook with the prototype is included, because a copybook can need a
// constant of the program. This is the given scope.
//
// If the name cannot be found out, the result is a problem whose message
// starts with the given text.
func (r *callResolver) externalName(s *symbol, from *scope, start string) (string, *problem) {
	if s.LinkageName.Kind == model.NameLiteral {
		return s.LinkageName.Text, nil
	}
	first, holder := holderName(s), r.holders[s]
	if holder == nil {
		holder, _ = r.find(from, first)
	}
	if holder == nil {
		return "", &problem{model.DiagnosticUnknownSymbol, fmt.Sprintf("%s is in \"%s\", but \"%s\" is not declared.", start, s.LinkageName.Text, first)}
	}
	if s.LinkageName.Text != first || holder.Value == nil {
		return "", &problem{model.DiagnosticDynamicCall, fmt.Sprintf("%s is in \"%s\". This name is known only at run time.", start, s.LinkageName.Text)}
	}
	read := model.ProcedureName
	if *s.Linkage == model.LinkageProgram {
		read = model.ObjectName // the library is not used
	}
	name := read(holder.Value.Text)
	if name == nil {
		return "", &problem{model.DiagnosticUnsupportedSyntax, fmt.Sprintf("%s is in \"%s\", but the text of this constant is not a supported name.", start, first)}
	}
	return name.Text, nil
}

// resolveExports finds the external names of exported procedures that are
// given by a constant.
func (r *callResolver) resolveExports() {
	symbolic := r.entities.symbols.symbolicExports
	if len(symbolic) == 0 {
		return
	}
	r.exports = maps.Clone(r.exports)
	changed := map[string]bool{}
	for _, s := range symbolic {
		name, unknown := r.externalName(s, s.scope, fmt.Sprintf("The external name of procedure \"%s\"", s.Name))
		if unknown != nil {
			r.found.report(*unknown, s.Location)
			continue
		}
		r.result.Exports = append(r.result.Exports, ResolvedExport{ProcedureID: s.id, ExternalName: name})
		if !changed[name] {
			changed[name] = true
			r.exports[name] = slices.Clone(r.exports[name]) // the symbol table keeps its list
		}
		r.exports[name] = append(r.exports[name], s)
	}
	for name := range changed {
		slices.SortStableFunc(r.exports[name], byFile)
	}
}
