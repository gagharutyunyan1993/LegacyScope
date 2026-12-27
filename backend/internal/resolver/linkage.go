package resolver

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// resolvePrototype finds the program or procedure that a file calls through a
// prototype.
func (r *callResolver) resolvePrototype(file int, prototype *symbol) outcome {
	kind := "procedure"
	if *prototype.Linkage == model.LinkageProgram {
		kind = "program"
	}
	name, unknown := r.externalName(prototype, prototype.scope, file, fmt.Sprintf("\"%s\" calls the %s whose name", prototype.Name, kind))
	switch {
	case unknown != nil:
		return outcome{problems: []problem{*unknown}}
	case *prototype.Linkage == model.LinkageProgram:
		return r.callProgram(prototype.Name, strings.ToUpper(name))
	}
	return r.callProcedure(file, prototype.Name, name)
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
// external name from a file.
func (r *callResolver) callProcedure(file int, calledAs, name string) outcome {
	var ids []string
	for _, s := range r.procedures(file, name) {
		ids = append(ids, s.id)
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

// externalName returns the external name of a prototype or an exported
// procedure. If a constant contains it, the constant is looked up where the
// name is given, and then in the file that uses it: a prototype in a copybook
// can need a constant of the program. If the name cannot be found out, the
// result is a problem whose message starts with the given text.
func (r *callResolver) externalName(s *symbol, from *scope, file int, start string) (string, *problem) {
	if s.LinkageName.Kind == model.NameLiteral {
		return s.LinkageName.Text, nil
	}
	first, _, isSubfield := strings.Cut(s.LinkageName.Text, ".")
	holder, isKnown := r.holders[s]
	if !isKnown {
		holder = r.find(from, first)
		r.holders[s] = holder
	}
	if holder == nil {
		holder = r.find(r.scopes[file][0], first)
	}
	if holder == nil {
		return "", &problem{model.DiagnosticUnknownSymbol, fmt.Sprintf("%s is in \"%s\", but \"%s\" is not declared.", start, s.LinkageName.Text, first)}
	}
	name := ""
	if !isSubfield && holder.Value != nil {
		name = holder.Value.Text
		if *s.Linkage == model.LinkageProgram {
			name = strings.TrimSpace(name[strings.LastIndexByte(name, '/')+1:]) // without the library
		}
	}
	if name == "" {
		return "", &problem{model.DiagnosticDynamicCall, fmt.Sprintf("%s is in \"%s\". This name is known only at run time.", start, s.LinkageName.Text)}
	}
	return name, nil
}

// resolveExports finds the external names of exported procedures that are
// given by a constant.
func (r *callResolver) resolveExports() {
	symbolic := r.entities.symbols.symbolicExports
	if len(symbolic) == 0 {
		return
	}
	r.exports = maps.Clone(r.exports)
	for _, s := range symbolic {
		name, unknown := r.externalName(s, s.inside, s.scope.file, fmt.Sprintf("The external name of procedure \"%s\"", s.Name))
		if unknown != nil {
			r.report(*unknown, s.Location)
			continue
		}
		r.result.Exports = append(r.result.Exports, ResolvedExport{ProcedureID: s.id, ExternalName: name})
		// The list must not be shared with the symbol table.
		list := append(slices.Clip(r.exports[name]), s)
		slices.SortStableFunc(list, func(a, b *symbol) int { return cmp.Compare(a.scope.file, b.scope.file) })
		r.exports[name] = list
	}
}
