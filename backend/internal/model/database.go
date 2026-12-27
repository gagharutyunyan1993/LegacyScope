package model

// DatabaseTable is a table or view used by the code.
type DatabaseTable struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Schema *string `json:"schema"` // nil if the code does not qualify the name
}

// DatabaseColumn is a column that the code names explicitly.
type DatabaseColumn struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	TableID string `json:"tableId"`
}
