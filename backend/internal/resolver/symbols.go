package resolver

import (
	"legacyscope/internal/model"
)

// symbolTable finds the declarations of a project by their names.
//
// Every reading of a file has its own scopes. The names in a copybook are not
// copied to the files that include it.
type symbolTable struct {
	// scopes contains the scope inside each declaration, by the index of the
	// reading and the number of the declaration. Number 0 is the file itself. The
	// scope is nil if the declaration can contain nothing or is not used. That of
	// a native file has no names; it only shows that the file is used.
	scopes [][]*scope

	programs        map[string][]int     // indexes in Entities.Programs, by name
	exports         map[string][]*symbol // procedures by external name, whose case matters
	symbolicExports []*symbol            // procedures whose external name is in a constant or variable
}

// scope contains the names that are declared directly in a file, a procedure
// or a data structure.
type scope struct {
	reading int         // its index
	parent  *scope      // nil for a file
	owner   model.Owner // the entity that the scope belongs to
	isOpen  bool        // data structures that are not qualified: the names can also be used outside
	names   map[string]declared
	files   map[string]*symbol // the last native file with each name that is used; they only conflict with each other

	// fields contains the subfields of the open data structures in this scope.
	// They belong to their structure, but their names can be used here.
	fields map[string]*symbol

	// included contains the readings whose names can be used here because a
	// directive in this file or procedure includes them, in the order of the
	// directives. What they include themselves is not in the list.
	included []int
}

// declared is what a name stands for in one scope. A procedure and its
// prototype have the same name; in all other cases one of the two is nil.
type declared struct {
	entity    *symbol // procedure or variable
	prototype *symbol
}

// symbol is a declaration that is used.
type symbol struct {
	*model.Declaration
	id       string // of the entity; empty for prototypes and native files
	scope    *scope // where it is declared
	inside   *scope // procedures and data structures: what they contain
	isHidden bool   // the name can only be used together with that of a data structure in another file

	// isContextual is true for a constant that is none wherever a procedure or
	// prototype with its name is visible.
	isContextual bool
}

// isVisible reports whether the name can be used by itself.
func (d declared) isVisible() bool {
	return d.entity != nil && !d.entity.isHidden || d.prototype != nil
}

// scopeOf returns the scope that contains a reference of the given reading. It is
// nil if the reference is in a procedure or belongs to a data structure that
// is not used.
func (t *symbolTable) scopeOf(reading int, r model.Reference) *scope {
	if t.scopes[reading][r.Declaration] == nil {
		return nil
	}
	return t.scopes[reading][r.Owner]
}

// addExport makes a procedure visible to other modules if it is exported.
func (t *symbolTable) addExport(s *symbol) {
	switch name := s.LinkageName; {
	case name == nil:
	case name.Kind == model.NameLiteral:
		t.exports[name.Text] = append(t.exports[name.Text], s)
	default:
		t.symbolicExports = append(t.symbolicExports, s)
	}
}

// declare enters a symbol in the scope. If its name is already taken, nothing
// changes, and the symbol that has the name is returned.
func (s *scope) declare(added *symbol) (first *symbol) {
	names := s.names[added.Name]
	if added.Kind == model.DeclarationPrototype {
		if names.prototype != nil {
			return names.prototype
		}
		if names.entity != nil && !describes(added, names.entity) {
			return names.entity
		}
		names.prototype = added
	} else {
		if names.entity != nil {
			return names.entity
		}
		if names.prototype != nil && !describes(names.prototype, added) {
			return names.prototype
		}
		names.entity = added
	}
	if s.names == nil {
		s.names = map[string]declared{}
	}
	s.names[added.Name] = names
	if s.isOpen && s.parent.fields[added.Name] == nil {
		if s.parent.fields == nil {
			s.parent.fields = map[string]*symbol{}
		}
		s.parent.fields[added.Name] = added
	}
	return nil
}

// declareFile is declare for a native file of the given unit. Conditions are
// not evaluated, so a file is only a duplicate if an earlier one is there
// whenever it is there itself.
//
// Only the last used file with the name can be such a one. If an even earlier
// one were around the new file, it would also be around the last one, which
// would then be a duplicate itself.
func (s *scope) declareFile(unit *model.ParsedUnit, added *symbol) (first *symbol) {
	if last := s.files[added.Name]; last != nil && unit.IsInBranch(added.Branch, last.Branch) {
		return last
	}
	if s.files == nil {
		s.files = map[string]*symbol{}
	}
	s.files[added.Name] = added
	return nil
}

// find returns what a name stands for in this scope, without the scopes
// around it, or nil. A procedure comes before its prototype, and a name that
// is declared here before a subfield that can be used here.
func (s *scope) find(name string) *symbol {
	names := s.names[name]
	switch {
	case names.entity != nil && !names.entity.isHidden:
		return names.entity
	case names.prototype != nil:
		return names.prototype
	}
	return s.fields[name]
}

// findOther is find without a contextual constant.
func (s *scope) findOther(name string) *symbol {
	if entity := s.names[name].entity; entity != nil && entity.isContextual {
		return s.fields[name] // nothing else in the scope has the name
	}
	return s.find(name)
}

// describes reports whether a prototype can be that of the entity with the
// same name in the same scope: a procedure, but not if the prototype stands
// for a program.
func describes(prototype, entity *symbol) bool {
	return entity.Kind == model.DeclarationProcedure && *prototype.Linkage == model.LinkageProcedure
}

// setEntity sets the entity of a symbol. It returns the scope for what is
// declared inside, or nil if that is not possible.
func (s *symbol) setEntity(entity model.Owner) *scope {
	s.id = entity.ID()
	if s.Kind == model.DeclarationProcedure || *s.VariableKind == model.VariableKindDataStructure {
		s.inside = &scope{reading: s.scope.reading, parent: s.scope, owner: entity, isOpen: s.Kind == model.DeclarationVariable && !s.Qualified}
	}
	return s.inside
}
