package resolver

import (
	"fmt"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// Entities are the entities that the files of the project define. External
// programs and procedures and database objects are not among them.
type Entities struct {
	Programs   []model.Program   // in the order of the files
	Procedures []model.Procedure // in the order of the files and of the source
	Variables  []model.Variable  // in the same order
}

// BuildEntities creates the entities for the result of ResolveIncludes, which
// it does not change. An error means that the result of a parser contradicts
// itself, which is a mistake in the program and not in the analyzed code.
func BuildEntities(files *Result) (*Entities, error) {
	for _, file := range files.Files {
		if file.Unit != nil {
			if err := checkUnit(file.Unit); err != nil {
				return nil, err
			}
		}
	}
	e := &Entities{}
	units := e.addPrograms(files.Files)
	for i, file := range files.Files {
		if file.Unit != nil {
			e.addDeclarations(file.Unit, units[i])
		}
	}
	return e, nil
}

// addPrograms creates the programs. It returns the owner of the declarations
// at file level for each file: a program or a copybook.
func (e *Entities) addPrograms(files []File) []model.Unit {
	units := make([]model.Unit, len(files))
	count := map[string]int{}
	isProgram := func(file File) bool { return file.Role != nil && *file.Role == model.SourceRoleProgramSource }
	for _, file := range files {
		if isProgram(file) {
			count[programName(file.Path)]++
		}
	}
	for i, file := range files {
		if !isProgram(file) {
			units[i] = model.CopybookUnit(file.Path)
			continue
		}
		name := programName(file.Path)
		units[i] = model.ProgramUnit(name)
		if count[name] > 1 {
			units[i] = model.ProgramUnitAt(name, file.Path)
		}
		e.Programs = append(e.Programs, model.Program{ID: units[i].ID(), Name: name, FileID: new(model.FileID(file.Path))})
	}
	return units
}

// programName returns the name of the program that a file defines: the file
// name up to the first dot, in upper case like all names in RPGLE.
func programName(path string) string {
	_, name := splitPath(path)
	name, _, _ = strings.Cut(name, ".")
	return strings.ToUpper(name)
}

// addDeclarations creates the procedures and variables of a file.
func (e *Entities) addDeclarations(parsed *model.ParsedUnit, unit model.Unit) {
	owners := make([]model.Owner, len(parsed.Declarations)+1) // by number of the declaration
	owners[0] = unit.Owner
	for i, d := range parsed.Declarations {
		outer := owners[d.Owner]
		switch d.Kind {
		case model.DeclarationProcedure:
			owners[i+1] = unit.Procedure(d.Name)
			e.Procedures = append(e.Procedures, model.Procedure{
				ID: owners[i+1].ID(), Name: d.Name, OwnerID: new(outer.ID()), ExternalName: exportedName(d), Location: new(d.Location),
			})
		case model.DeclarationVariable:
			owners[i+1] = outer.Variable(d.Name)
			v := model.Variable{ID: owners[i+1].ID(), Name: d.Name, Kind: *d.VariableKind, OwnerID: outer.ID(), Location: d.Location}
			if d.DataType != nil {
				v.DataType = new(*d.DataType)
			}
			e.Variables = append(e.Variables, v)
		}
	}
}

// exportedName returns the external name of a procedure. It is nil if the
// procedure is not exported, or if a constant or variable contains the name.
func exportedName(d model.Declaration) *string {
	if d.LinkageName == nil || d.LinkageName.Kind != model.NameLiteral {
		return nil
	}
	return new(d.LinkageName.Text)
}

// checkUnit looks for contradictions in the result of a parser. Everything
// else in this package relies on them being absent.
func checkUnit(unit *model.ParsedUnit) error {
	for i, d := range unit.Declarations {
		isValid := d.Owner >= 0 && d.Owner <= i && hasScope(unit, d.Owner, d.Scope)
		switch d.Kind {
		case model.DeclarationProcedure:
			isValid = isValid && d.Owner == 0
		case model.DeclarationPrototype:
			isValid = isValid && d.Linkage != nil && d.LinkageName != nil
		case model.DeclarationVariable:
			isValid = isValid && d.VariableKind != nil
		default:
			isValid = false
		}
		if !isValid {
			return fmt.Errorf("file %q: declaration %d (%s %q) is not valid", unit.Path, i+1, d.Kind, d.Name)
		}
	}
	for i, r := range unit.References {
		if r.Owner < 0 || r.Owner > len(unit.Declarations) || !hasScope(unit, r.Owner, r.Scope) ||
			r.Owner > 0 && unit.Declarations[r.Owner-1].Kind != model.DeclarationProcedure {
			return fmt.Errorf("file %q: reference %d (%s %q) is not valid", unit.Path, i+1, r.Type, r.Name.Text)
		}
	}
	return nil
}

// hasScope reports whether the scope is that of the declarations inside the
// one with the given number. Only a procedure or a data structure has one.
func hasScope(unit *model.ParsedUnit, owner int, scope []string) bool {
	if owner == 0 {
		return len(scope) == 0
	}
	o := unit.Declarations[owner-1]
	if o.Kind != model.DeclarationProcedure && (o.VariableKind == nil || *o.VariableKind != model.VariableKindDataStructure) {
		return false
	}
	last := len(scope) - 1
	return last >= 0 && scope[last] == o.Name && slices.Equal(scope[:last], o.Scope)
}
