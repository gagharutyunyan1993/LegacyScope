package model

// Program is a program that is defined in the project or called from it.
type Program struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	External bool    `json:"external"` // no analyzed file defines the program
	FileID   *string `json:"fileId"`   // nil if external
}

// Procedure is a procedure that is defined in the project or called from it.
type Procedure struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	External     bool            `json:"external"`     // no analyzed file defines the procedure
	OwnerID      *string         `json:"ownerId"`      // program or copybook; nil if external
	ExternalName *string         `json:"externalName"` // nil if not exported
	Location     *SourceLocation `json:"location"`     // nil if external
}
