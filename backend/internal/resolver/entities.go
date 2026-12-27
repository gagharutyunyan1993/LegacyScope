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

	// Includes are the dependencies on included files, in the order of
	// Result.Includes, but without repetitions. They are not numbered yet.
	Includes []model.Dependency

	// Diagnostics contains only the problems found here, in the same order.
	// They are not numbered yet.
	Diagnostics []model.Diagnostic

	symbols *symbolTable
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
	e := &Entities{symbols: &symbolTable{
		scopes: make([][]*scope, len(files.Files)), programs: map[string][]int{}, exports: map[string][]*symbol{},
	}}
	units := e.addPrograms(files.Files)
	for i, file := range files.Files {
		if file.Unit != nil {
			e.addDeclarations(i, file.Unit, units[i])
		}
	}
	e.addIncludes(files)
	return e, nil
}

// addPrograms creates the programs. It returns the owner of the declarations
// at file level for each file: a program or a copybook.
func (e *Entities) addPrograms(files []File) []model.Unit {
	units := make([]model.Unit, len(files))
	byName := e.symbols.programs
	isProgram := func(file File) bool { return file.Role != nil && *file.Role == model.SourceRoleProgramSource }
	count := 0
	for _, file := range files {
		if isProgram(file) {
			name := programName(file.Path)
			byName[name] = append(byName[name], count)
			count++
		}
	}
	for i, file := range files {
		if !isProgram(file) {
			units[i] = model.CopybookUnit(file.Path)
			continue
		}
		name := programName(file.Path)
		units[i] = model.ProgramUnit(name)
		if len(byName[name]) > 1 {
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

// addDeclarations creates the procedures and variables of a file and enters all
// its declarations in the symbol table. A declaration whose name is already
// taken is reported and left out with everything it contains.
func (e *Entities) addDeclarations(file int, parsed *model.ParsedUnit, unit model.Unit) {
	scopes := make([]*scope, len(parsed.Declarations)+1)
	scopes[0] = &scope{file: file, owner: unit.Owner}
	e.symbols.scopes[file] = scopes
	for i := range parsed.Declarations {
		d := &parsed.Declarations[i]
		outer := scopes[d.Owner]
		if outer == nil {
			continue // inside a declaration that was left out
		}
		s := &symbol{Declaration: d, scope: outer}
		if first := outer.declare(s); first != nil {
			// The only possible error is an unknown code.
			diagnostic, _ := model.NewDiagnostic(model.DiagnosticDuplicateDeclaration, model.FileID(parsed.Path), new(d.Location),
				fmt.Sprintf("\"%s\" is already declared in line %d. Only the first declaration is used.", d.Name, first.Location.StartLine))
			e.Diagnostics = append(e.Diagnostics, diagnostic)
			continue
		}
		switch d.Kind {
		case model.DeclarationProcedure:
			scopes[i+1] = s.setEntity(unit.Procedure(d.Name))
			e.Procedures = append(e.Procedures, model.Procedure{
				ID: s.id, Name: d.Name, OwnerID: new(outer.owner.ID()), ExternalName: exportedName(d), Location: new(d.Location),
			})
			e.symbols.addExport(s)
		case model.DeclarationVariable:
			scopes[i+1] = s.setEntity(outer.owner.Variable(d.Name))
			v := model.Variable{ID: s.id, Name: d.Name, Kind: *d.VariableKind, OwnerID: outer.owner.ID(), Location: d.Location}
			if d.DataType != nil {
				v.DataType = new(*d.DataType)
			}
			e.Variables = append(e.Variables, v)
		}
	}
}

// addIncludes creates the dependencies on included files and makes the names in
// these files visible where the directive is.
func (e *Entities) addIncludes(files *Result) {
	found := &findings{} // one line can include the same file twice
	for _, include := range files.Includes {
		scopes := e.symbols.scopes[include.File]
		source := scopes[include.Owner]
		if source == nil || include.UnknownOwner {
			// The directive is in a procedure that was left out or has no readable
			// name. The file still depends on the included one, but nobody can use
			// the names in it.
			source = scopes[0]
		} else {
			source.included = append(source.included, include.Target)
		}
		found.add(model.Dependency{
			Source: source.owner.ID(), Target: files.Files[include.Target].ID, Type: model.DependencyIncludes, Resolution: include.Resolution, Evidence: include.Location,
		})
	}
	e.Includes = found.dependencies
}

// exportedName returns the external name of a procedure. It is nil if the
// procedure is not exported, or if a constant or variable contains the name.
func exportedName(d *model.Declaration) *string {
	if d.LinkageName == nil || d.LinkageName.Kind != model.NameLiteral {
		return nil
	}
	return new(d.LinkageName.Text)
}

// checkUnit looks for contradictions in the result of a parser. Everything
// else in this package relies on them being absent.
func checkUnit(unit *model.ParsedUnit) error {
	tables := checkedTables{}
	for i, d := range unit.Declarations {
		isValid := isPlaceIn(unit.Path, d.Location) && d.Owner >= 0 && d.Owner <= i && hasScope(unit, d.Owner, d.Scope)
		isStructure := d.VariableKind != nil && *d.VariableKind == model.VariableKindDataStructure
		if isNested := isValid && d.Owner > 0 && unit.Declarations[d.Owner-1].Kind == model.DeclarationVariable; d.Qualified && !isStructure || isNested && isStructure && !d.Qualified {
			isValid = false
		}
		switch d.Kind {
		case model.DeclarationProcedure:
			isValid = isValid && d.Owner == 0 && (d.Linkage == nil) == (d.LinkageName == nil)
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
		if !isPlaceIn(unit.Path, r.Location) || r.Owner < 0 || r.Owner > len(unit.Declarations) || !hasScope(unit, r.Owner, r.Scope) ||
			r.Owner > 0 && unit.Declarations[r.Owner-1].Kind != model.DeclarationProcedure ||
			r.UnknownOwner && (r.Owner > 0 || r.Type != model.DependencyIncludes) || !belongsToStructure(unit, r) || !tables.areValid(r) {
			return fmt.Errorf("file %q: reference %d (%s %q) is not valid", unit.Path, i+1, r.Type, r.Name.Text)
		}
	}
	return nil
}

// belongsToStructure reports whether the declaration of a reference is a data
// structure. Only references to tables have one.
func belongsToStructure(unit *model.ParsedUnit, r model.Reference) bool {
	if r.Declaration == 0 {
		return true
	}
	if r.Declaration < 0 || r.Declaration > len(unit.Declarations) || r.TargetKind != model.TargetTable {
		return false
	}
	kind := unit.Declarations[r.Declaration-1].VariableKind
	return kind != nil && *kind == model.VariableKindDataStructure
}

// checkedTables contains how many names of a list of candidate tables are known
// to be valid, by the first name. Thousands of columns can share one list, so
// it must not be read for each of them.
type checkedTables map[*model.NameExpression]int

// areValid reports whether a reference to a column contains the names of the
// tables that can own it.
func (c checkedTables) areValid(r model.Reference) bool {
	if r.TargetKind != model.TargetColumn {
		return true
	}
	isSymbol := func(name model.NameExpression) bool { return name.Kind != model.NameLiteral }
	tables := r.CandidateTables
	if isSymbol(r.Name) || len(tables) == 0 {
		return false
	}
	first := &tables[0]
	checked := c[first]
	if len(tables) <= checked {
		return true
	}
	// Another list can start with the same name and be longer.
	if slices.ContainsFunc(tables[checked:], isSymbol) {
		return false
	}
	c[first] = len(tables)
	return true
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
