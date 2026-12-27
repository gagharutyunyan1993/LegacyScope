package model

// Project is the analyzed project.
type Project struct {
	Name *string `json:"name"` // nil if the user gave no name
}
