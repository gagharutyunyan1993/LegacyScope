package model

// VariableKind is the kind of a declared variable.
type VariableKind string

const (
	VariableKindVariable      VariableKind = "VARIABLE"
	VariableKindConstant      VariableKind = "CONSTANT"
	VariableKindDataStructure VariableKind = "DATA_STRUCTURE"
	VariableKindSubfield      VariableKind = "SUBFIELD"
	VariableKindParameter     VariableKind = "PARAMETER"
)

// Variable is a declared variable, constant or parameter.
type Variable struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Kind     VariableKind   `json:"kind"`
	DataType *string        `json:"dataType"` // as written in the source; nil if there is none
	OwnerID  string         `json:"ownerId"`  // program, procedure, copybook or, for a subfield, variable
	Location SourceLocation `json:"location"`
}
