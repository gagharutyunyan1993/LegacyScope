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

	symbols  *symbolTable
	verdicts map[declarationAt]verdict // on constants that can be calls
	known    map[string]bool           // identifiers of the entities in the current file; nil if it has only one reading
}

// BuildEntities creates the entities for the result of ResolveIncludes, which
// it does not change. An error means that the result of a parser contradicts
// itself, which is a mistake in the program and not in the analyzed code.
func BuildEntities(files *Result) (*Entities, error) {
	for i, reading := range files.Readings {
		isChecked := i > 0 && files.Readings[i-1].Unit == reading.Unit
		if reading.Unit != nil && !isChecked {
			if err := checkUnit(reading.Unit); err != nil {
				return nil, err
			}
		}
	}
	return buildEntities(files, judgeConstants(files)), nil
}

// buildEntities is BuildEntities for valid units. Damaged constants are
// reported and left out.
func buildEntities(files *Result, verdicts map[declarationAt]verdict) *Entities {
	e := &Entities{symbols: &symbolTable{
		scopes: make([][]*scope, len(files.Readings)), programs: map[string][]int{}, exports: map[string][]*symbol{},
	}, verdicts: verdicts}
	units := e.addPrograms(files.Files)
	for i, reading := range files.Readings {
		if i == 0 || files.Readings[i-1].File != reading.File {
			e.known = nil
			if i+1 < len(files.Readings) && files.Readings[i+1].File == reading.File {
				e.known = map[string]bool{}
			}
		}
		if reading.Unit != nil {
			e.addDeclarations(i, reading, reading.Unit != files.Files[reading.File].Unit, units[reading.File])
		}
	}
	e.addIncludes(files)
	return e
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

// addDeclarations creates the procedures and variables of a reading and enters
// all its declarations in the symbol table. A declaration whose name is already
// taken is reported and left out with everything it contains.
//
// If the reading hasMembers, its text stands inside a declaration of another
// file, and the variables outside of all declarations here belong to that one.
func (e *Entities) addDeclarations(number int, reading Reading, hasMembers bool, unit model.Unit) {
	parsed := reading.Unit
	scopes := make([]*scope, len(parsed.Declarations)+1)
	scopes[0] = &scope{reading: number, owner: unit.Owner}
	e.symbols.scopes[number] = scopes
	skipped := reading.skipped()
	for i := range parsed.Declarations {
		d := &parsed.Declarations[i]
		outer := scopes[d.Owner]
		if outer == nil {
			continue // inside a declaration that was left out
		}
		if skipped != nil && skipped[i] {
			continue // nested too deep, which is reported already
		}
		judged := e.verdicts[declarationAt{number, i}]
		s := &symbol{Declaration: d, scope: outer, isContextual: judged == contextual}
		if hasMembers && d.Owner == 0 && isMember(d) {
			if reading.Place == model.PlacePrototype {
				continue // the parameters of a prototype are not declared
			}
			s.isHidden = reading.Place == model.PlaceQualified
		}
		if judged == damaged {
			e.report(parsed, d, model.DiagnosticSyntaxError, fmt.Sprintf("\"%s\" is a procedure or prototype, so this statement is not taken as a constant.", d.Name))
			continue
		}
		problem := ""
		if d.Kind == model.DeclarationFile {
			problem = outer.declareFile(parsed, s)
		} else if first := outer.declare(s); first != nil {
			problem = alreadyDeclared(first)
		}
		if problem != "" {
			e.report(parsed, d, model.DiagnosticDuplicateDeclaration, problem)
			continue
		}
		if s.isContextual {
			e.report(parsed, d, model.DiagnosticSyntaxError, fmt.Sprintf("\"%s\" is a procedure or prototype in code that includes this file, so this statement is not taken as a constant there.", d.Name))
		}
		switch d.Kind {
		case model.DeclarationFile:
			scopes[i+1] = &scope{reading: number, parent: outer, owner: outer.owner} // its references count
		case model.DeclarationProcedure:
			scopes[i+1] = s.setEntity(unit.Procedure(d.Name))
			e.symbols.addExport(s)
			if !e.isNew(s.id) {
				continue
			}
			e.Procedures = append(e.Procedures, model.Procedure{
				ID: s.id, Name: d.Name, OwnerID: new(outer.owner.ID()), ExternalName: exportedName(d), Location: new(d.Location),
			})
		case model.DeclarationVariable:
			scopes[i+1] = s.setEntity(outer.owner.Variable(d.Name))
			if !e.isNew(s.id) {
				continue
			}
			v := model.Variable{ID: s.id, Name: d.Name, Kind: *d.VariableKind, OwnerID: outer.owner.ID(), Location: d.Location}
			if d.DataType != nil {
				v.DataType = new(*d.DataType)
			}
			e.Variables = append(e.Variables, v)
		}
	}
}

// report adds a diagnostic for a declaration.
func (e *Entities) report(unit *model.ParsedUnit, d *model.Declaration, code model.DiagnosticCode, message string) {
	// The only possible error is an unknown code, and all codes here are constants.
	diagnostic, _ := model.NewDiagnostic(code, model.FileID(unit.Path), new(d.Location), message)
	e.Diagnostics = append(e.Diagnostics, diagnostic)
}

// isNew reports whether no other reading of the current file has the entity.
func (e *Entities) isNew(id string) bool {
	if e.known == nil {
		return true
	}
	isKnown := e.known[id]
	e.known[id] = true
	return !isKnown
}

// isMember reports whether a declaration can belong to a data structure or an
// interface.
func isMember(d *model.Declaration) bool {
	return d.VariableKind != nil && slices.Contains([]model.VariableKind{model.VariableKindSubfield, model.VariableKindParameter, model.VariableKindDataStructure}, *d.VariableKind)
}

// isField reports whether a declaration belongs to data structures: a subfield
// or another data structure.
func isField(d *model.Declaration) bool {
	return d.VariableKind != nil && (*d.VariableKind == model.VariableKindSubfield || *d.VariableKind == model.VariableKindDataStructure)
}

// addIncludes creates the dependencies on included files and makes the names in
// these files visible where the directive is.
func (e *Entities) addIncludes(files *Result) {
	found := &findings{} // one line can include the same file twice
	for _, include := range files.Includes {
		scopes := e.symbols.scopes[include.Reading]
		source := scopes[include.Owner]
		if source == nil || include.UnknownOwner {
			// The directive is in a procedure that was left out or has no readable
			// name. The file still depends on the included one, but nobody can use
			// the names in it.
			source = scopes[0]
		} else if scopes[include.Structure] != nil { // not in a duplicate
			source.included = append(source.included, include.Included)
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
	isInProcedure := func(owner int) bool {
		return owner > 0 && unit.Declarations[owner-1].Kind == model.DeclarationProcedure
	}
	if err := checkBranches(unit); err != nil {
		return err
	}
	for i, d := range unit.Declarations {
		isValid := isPlaceIn(unit.Path, d.Location) && d.Owner >= 0 && d.Owner <= i && hasScope(unit, d.Owner, d.Scope)
		isStructure := d.VariableKind != nil && *d.VariableKind == model.VariableKindDataStructure
		if isNested := isValid && d.Owner > 0 && unit.Declarations[d.Owner-1].Kind == model.DeclarationVariable; d.Qualified && !isStructure || isNested && isStructure && !d.Qualified {
			isValid = false
		}
		if d.Branch != 0 && d.Kind != model.DeclarationFile || d.MayBeCall && (d.VariableKind == nil || *d.VariableKind != model.VariableKindConstant || d.Owner > 0 && !isInProcedure(d.Owner)) {
			isValid = false
		}
		if isValid && !hasValidDepth(unit, &d) {
			isValid = false
		}
		switch d.Kind {
		case model.DeclarationProcedure:
			isValid = isValid && d.Owner == 0 && (d.Linkage == nil) == (d.LinkageName == nil)
		case model.DeclarationPrototype:
			isValid = isValid && d.Linkage != nil && d.LinkageName != nil
		case model.DeclarationVariable:
			isValid = isValid && d.VariableKind != nil
		case model.DeclarationFile:
			isValid = isValid && (d.Owner == 0 || isInProcedure(d.Owner)) && d.VariableKind == nil && d.LinkageName == nil && d.Branch >= 0 && d.Branch <= len(unit.Branches)
		default:
			isValid = false
		}
		if !isValid {
			return fmt.Errorf("file %q: declaration %d (%s %q) is not valid", unit.Path, i+1, d.Kind, d.Name)
		}
	}
	for i, r := range unit.References {
		if !isPlaceIn(unit.Path, r.Location) || r.Owner < 0 || r.Owner > len(unit.Declarations) || !hasScope(unit, r.Owner, r.Scope) ||
			r.Owner > 0 && !isInProcedure(r.Owner) ||
			slices.Contains(allPlaces, r.Place) != (r.Type == model.DependencyIncludes) || r.IsDeclaration && r.Type != model.DependencyCalls ||
			r.UnknownOwner && (r.Owner > 0 || r.Type != model.DependencyIncludes) || r.Depth < 0 || r.Depth > skippedDepth || r.UnknownStructure && (r.Place != model.PlaceQualified || r.Declaration > 0) ||
			!hasValidDeclaration(unit, r) || !tables.areValid(r) {
			return fmt.Errorf("file %q: reference %d (%s %q) is not valid", unit.Path, i+1, r.Type, r.Name.Text)
		}
	}
	return nil
}

// checkBranches looks for branches that cannot stand in one file, or whose
// block has other alternatives than it says.
func checkBranches(unit *model.ParsedUnit) error {
	inBlock := make([]int, len(unit.Branches))
	for i, b := range unit.Branches {
		isValid := i < b.Last && b.Last <= len(unit.Branches) && 0 <= b.Around && b.Around <= i && 0 < b.Block && b.Block <= i+1
		if isValid {
			first := unit.Branches[b.Block-1]
			isValid = b.Block == first.Block && b.Around == first.Around && b.Alternatives == first.Alternatives &&
				(b.Around == 0 || b.Last <= unit.Branches[b.Around-1].Last)
			inBlock[b.Block-1]++
		}
		if !isValid {
			return fmt.Errorf("file %q: branch %d (%+v) is not valid", unit.Path, i+1, b)
		}
	}
	for i, count := range inBlock {
		if expected := unit.Branches[i].Alternatives; count > 0 && expected != 0 && expected != count {
			return fmt.Errorf("file %q: the block of branch %d has %d branches and not %d", unit.Path, i+1, count, expected)
		}
	}
	return nil
}

// hasValidDepth reports whether the depth of a declaration fits its owner. It
// can be larger, because a data structure without a name owns nothing.
func hasValidDepth(unit *model.ParsedUnit, d *model.Declaration) bool {
	if !isField(d) {
		return d.Depth == 0
	}
	smallest := 0
	if d.Owner > 0 {
		smallest = unit.Declarations[d.Owner-1].Depth
	}
	if *d.VariableKind == model.VariableKindDataStructure {
		smallest++
	}
	return smallest <= d.Depth && d.Depth <= model.MaxNesting
}

// hasValidDeclaration reports whether the declaration of a reference is a data
// structure, or a native file next to it. Only references to tables and
// includes have one.
func hasValidDeclaration(unit *model.ParsedUnit, r model.Reference) bool {
	if r.Declaration == 0 {
		return true
	}
	if r.Declaration < 0 || r.Declaration > len(unit.Declarations) || r.TargetKind != model.TargetTable && (r.TargetKind != model.TargetFile || r.Place != model.PlaceStructure && r.Place != model.PlaceQualified) {
		return false
	}
	d := &unit.Declarations[r.Declaration-1]
	if d.Kind == model.DeclarationFile {
		return r.TargetKind == model.TargetTable && d.Owner == r.Owner
	}
	return d.VariableKind != nil && *d.VariableKind == model.VariableKindDataStructure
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
