package model

// The types in this file are the intermediate representation: parsers produce
// it and the symbol resolver reads it. It is never part of the JSON report.
// Pointers are nil where the data model document says "null" or restricts a
// field to other kinds of declarations.

// ParsedUnit is the result of parsing one file.
type ParsedUnit struct {
	Path         string
	Declarations []Declaration
	References   []Reference
	Diagnostics  []Diagnostic // not numbered yet
	CopybookOnly bool         // the source format is supported only for copybooks

	// What the text means if another file includes it inside a declaration, where
	// "total packed(11:2);" is a subfield and not a calculation. They are nil if
	// the text means the same there. All of them contain the same includes, in
	// the same order. At chooses between them.
	AsSubfields  *ParsedUnit // in a data structure
	AsParameters *ParsedUnit // in a procedure interface or a prototype
	AsConstants  *ParsedUnit // in an enumeration

	// Outside is the first statement that cannot stand inside another
	// declaration. It is nil if there is none, or if directives decide which
	// statements count.
	Outside *SourceLocation

	// Nested is the first data structure outside of all declarations. If another
	// file includes this one in a data structure, that one must be qualified or
	// nested itself. It is nil in the same cases as Outside.
	Nested *SourceLocation

	// Structures are the readable data structures outside of procedures, also the
	// first ones that are nested too deep. The declarations around the text count
	// for MaxNesting, too, and the parser does not know them.
	Structures []Structure

	// Branches are the parts of the file between conditional directives, such as
	// what follows an /if, an /elseif or an /else. They are numbered from 1 in
	// the order in which they start.
	Branches []Branch
}

// Branch is a part of a file that only counts under some condition. The
// branches of a block, from its /if to its /endif, exclude each other.
//
// If the directives of a file do not fit together, every part between two of
// them is a branch, and nothing is known about the others.
type Branch struct {
	Last   int // number of the last branch inside, or of the branch itself
	Around int // number of the branch around the block; 0 is the file outside of all branches
	Block  int // number of the first branch of the block

	// Alternatives is the number of branches in the block if one of them always
	// counts, because the last one follows an /else. Otherwise it is 0.
	Alternatives int
}

// IsInBranch reports whether whatever stands in the inner branch only counts if
// the outer one does, too. Number 0 is the file outside of all branches.
func (u *ParsedUnit) IsInBranch(inner, outer int) bool {
	return outer == 0 || outer <= inner && inner <= u.Branches[outer-1].Last
}

// Structure is the place of a data structure.
type Structure struct {
	Location SourceLocation // its first statement
	Depth    int            // 1 for the outermost of the file, 2 for one inside it, and so on
}

// MaxNesting is the number of data structures that can be nested in each other,
// wherever they are declared. Real code does not come close to it. If many
// end-ds are missing, it keeps the scopes short.
const MaxNesting = 30

// NestedTooDeep is the message for a data structure that exceeds MaxNesting.
const NestedTooDeep = "Data structures nested deeper than 30 levels are not supported."

// Place says inside which declaration a directive or the text of an included
// file stands. The place decides what the text means and where its names can be
// used.
type Place string

const (
	PlaceCode        Place = "CODE"        // in none of the following: in a file or a procedure
	PlaceStructure   Place = "STRUCTURE"   // in a data structure whose subfields can also be used without its name
	PlaceQualified   Place = "QUALIFIED"   // in a data structure whose subfields cannot be used without its name, or whose name cannot be read
	PlaceInterface   Place = "INTERFACE"   // in a procedure interface
	PlacePrototype   Place = "PROTOTYPE"   // in a prototype, whose parameters are not declared
	PlaceEnumeration Place = "ENUMERATION" // in an enumeration, whose constants are not analyzed
)

// At returns what the text of the file means at the given place.
func (u *ParsedUnit) At(place Place) *ParsedUnit {
	inside := u
	switch place {
	case PlaceStructure, PlaceQualified:
		inside = u.AsSubfields
	case PlaceInterface, PlacePrototype:
		inside = u.AsParameters
	case PlaceEnumeration:
		inside = u.AsConstants
	}
	if inside == nil {
		return u
	}
	return inside
}

// DeclarationKind is the kind of a declaration.
type DeclarationKind string

const (
	DeclarationProcedure DeclarationKind = "PROCEDURE"
	DeclarationPrototype DeclarationKind = "PROTOTYPE"
	DeclarationVariable  DeclarationKind = "VARIABLE"
	DeclarationFile      DeclarationKind = "FILE" // dcl-f; it is no entity, but it can be a duplicate
)

// Linkage says what an external name refers to.
type Linkage string

const (
	LinkageProgram   Linkage = "PROGRAM"
	LinkageProcedure Linkage = "PROCEDURE"
)

// Declaration is a declared procedure, prototype, variable or native file.
type Declaration struct {
	Kind         DeclarationKind
	Name         string   // normalized
	Scope        []string // names of the enclosing declarations; empty at file level
	Owner        int      // number of the innermost enclosing declaration, from 1; 0 at file level
	Depth        int      // data structures and subfields only: number of data structures around it in this file, including itself
	Location     SourceLocation
	Branch       int             // files only: number of the conditional branch around it, from 1; 0 if there is none
	VariableKind *VariableKind   // variables only
	DataType     *string         // variables only
	Qualified    bool            // data structures only: subfields can only be used together with its name
	Value        *NameExpression // constants only: the text of a character literal, which can be empty; nil for any other value
	MayBeCall    bool            // constants only: the name starts a line, and a value in parentheses follows it, so this can also be a call after a damaged "dcl-c"
	Linkage      *Linkage        // prototypes and exported procedures only
	LinkageName  *NameExpression // external name
}

// TargetKind says what kind of entity a reference looks for.
type TargetKind string

const (
	TargetCallable TargetKind = "CALLABLE"
	TargetTable    TargetKind = "TABLE"
	TargetColumn   TargetKind = "COLUMN"
	TargetFile     TargetKind = "FILE"
)

// Reference is a place in the code that may become a dependency.
type Reference struct {
	Type             DependencyType
	Scope            []string       // names of the enclosing declarations; empty at file level
	Owner            int            // number of the enclosing procedure in the declarations, from 1; 0 if there is none or if it is unknown
	UnknownOwner     bool           // includes only: the enclosing procedure has no readable name
	UnknownStructure bool           // includes only: the innermost data structure around the directive has no readable name, which has a diagnostic
	Place            Place          // includes only, otherwise empty: the innermost declaration around the directive, other than a procedure
	Depth            int            // extname and includes only: number of data structures around it in this file, including that of an extname; MaxNesting+1 in one that is skipped
	Declaration      int            // dcl-f, extname and includes only: number of the file or data structure that the reference belongs to, from 1; 0 if there is none or if it has no name
	IsDeclaration    bool           // calls only: the statement has the form of a subfield or parameter, so it does not prove a call
	Location         SourceLocation // the whole statement; becomes the evidence
	Name             NameExpression
	TargetKind       TargetKind
	CandidateTables  []NameExpression // columns only: tables that can own the column
	PathPatterns     []string         // includes only: file patterns in order of preference
	AllColumns       bool             // tables only
}

// NameExpressionKind says how a name is given.
type NameExpressionKind string

const (
	NameLiteral NameExpressionKind = "LITERAL"
	NameSymbol  NameExpressionKind = "SYMBOL" // name of a variable or constant that holds the name
)

// NameExpression is a literal name, or a variable or constant that holds it.
type NameExpression struct {
	Kind      NameExpressionKind
	Text      string
	Qualifier *string // schema or library of a literal name; nil if there is none
}
