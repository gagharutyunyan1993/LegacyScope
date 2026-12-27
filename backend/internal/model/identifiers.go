package model

import (
	"cmp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The functions in this file are the only place where entity identifiers are
// built. They escape names and paths but do not normalize them: changing the
// case of a name is the task of the parser that knows the language.

// FileID returns the identifier of a source file.
func FileID(path string) string {
	return "file:" + escapePath(path)
}

// ProgramID returns the identifier of a program whose name is unique in the
// project, or of an external program.
func ProgramID(name string) string {
	return ProgramUnit(name).ID()
}

// ProgramIDAt returns the identifier of a program that shares its name with
// another program of the project.
func ProgramIDAt(name, path string) string {
	return ProgramUnitAt(name, path).ID()
}

// ExternalProcedureID returns the identifier of a procedure whose source is
// not in the project. Other procedures are identified by Unit.Procedure.
func ExternalProcedureID(externalName string) string {
	return "procedure:" + escapeName(externalName)
}

// TableID returns the identifier of a table. The schema is nil if the code
// does not qualify the name.
func TableID(schema *string, name string) string {
	return "table:" + tableKey(schema, name)
}

// ColumnID returns the identifier of a column. The schema is nil if the code
// does not qualify the name of the table.
func ColumnID(schema *string, table, name string) string {
	return "column:" + tableKey(schema, table) + "." + escapeName(name)
}

// TableOfColumn returns the identifier of the table of a column that is not
// in the project. Other columns know their table. ok is false if the text is
// not exactly what ColumnID returns for names that are not empty, or if it is
// not valid UTF-8 and would therefore be changed in the report.
func TableOfColumn(columnID string) (tableID string, ok bool) {
	key, ok := strings.CutPrefix(columnID, "column:")
	end := strings.LastIndexByte(key, '.')
	if !ok || end < 0 || !utf8.ValidString(key) {
		return "", false
	}
	names := strings.Split(key, ".")
	if len(names) > 3 || slices.ContainsFunc(names, func(name string) bool { return !isEscapedName(name) }) {
		return "", false
	}
	return "table:" + key[:end], true
}

// isEscapedName reports whether escapeName returns the text for some name.
func isEscapedName(text string) bool {
	name, err := url.PathUnescape(text)
	return err == nil && name != "" && escapeName(name) == text
}

// DependencyID returns the identifier of the dependency with the given number.
func DependencyID(number int) string {
	return "dep:" + strconv.Itoa(number)
}

// CompareDependencyIDs compares the numbers of two dependencies. They are
// compared as texts, because they can have any size.
func CompareDependencyIDs(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

// DiagnosticID returns the identifier of the diagnostic with the given number.
func DiagnosticID(number int) string {
	return "diag:" + strconv.Itoa(number)
}

// Owner identifies an entity that can own variables: a program, a copybook, a
// procedure or a data structure. Owners are immutable. For example, the
// identifier of a local variable is
//
//	ProgramUnit("ORDER").Procedure("CALC").Variable("TOTAL").ID()
type Owner struct {
	id           string
	memberPrefix string // key of a member without its name
}

// ID returns the identifier of the entity.
func (o Owner) ID() string {
	return o.id
}

// Variable returns the variable, or the subfield of a data structure, with
// the given name. The result can own subfields.
func (o Owner) Variable(name string) Owner {
	return o.member("variable:", name)
}

func (o Owner) member(idPrefix, name string) Owner {
	key := o.memberPrefix + escapeName(name)
	return Owner{id: idPrefix + key, memberPrefix: key + "."}
}

// Unit is an Owner that can also own procedures: a program or a copybook.
type Unit struct {
	Owner
}

// ProgramUnit returns a program whose name is unique in the project.
func ProgramUnit(name string) Unit {
	key := escapeName(name)
	return Unit{Owner{id: "program:" + key, memberPrefix: key + "."}}
}

// ProgramUnitAt returns a program that shares its name with another program of
// the project.
func ProgramUnitAt(name, path string) Unit {
	key := escapeName(name) + "@" + escapePath(path)
	return Unit{Owner{id: "program:" + key, memberPrefix: key + ":"}}
}

// CopybookUnit returns a copybook. Its identifier is that of its source file.
func CopybookUnit(path string) Unit {
	return Unit{Owner{id: FileID(path), memberPrefix: "@" + escapePath(path) + ":"}}
}

// Procedure returns the procedure with the given name.
func (u Unit) Procedure(name string) Owner {
	return u.member("procedure:", name)
}

func tableKey(schema *string, name string) string {
	if schema == nil {
		return escapeName(name)
	}
	return escapeName(*schema) + "." + escapeName(name)
}

func escapeName(name string) string {
	return escape(name, "%:@.")
}

// escapePath keeps dots, because a path always ends at ":" or at the end of
// the identifier.
func escapePath(path string) string {
	return escape(path, "%:@")
}

// escape replaces the special characters and ASCII control characters in s. It
// works on bytes, which is safe because UTF-8 encodes all other characters
// without ASCII bytes.
func escape(s, special string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := range len(s) {
		c := s[i]
		if c < 0x20 || c == 0x7F || strings.IndexByte(special, c) >= 0 {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0xF])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}
