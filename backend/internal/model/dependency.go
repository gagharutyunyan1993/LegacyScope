package model

// DependencyType says how the source of a dependency uses its target.
type DependencyType string

const (
	DependencyCalls      DependencyType = "CALLS"
	DependencyReads      DependencyType = "READS"
	DependencyWrites     DependencyType = "WRITES"
	DependencyUpdates    DependencyType = "UPDATES"
	DependencyDeletes    DependencyType = "DELETES"
	DependencyReferences DependencyType = "REFERENCES"
	DependencyIncludes   DependencyType = "INCLUDES"
)

// Resolution says whether the target of a dependency is certain.
type Resolution string

const (
	ResolutionExact     Resolution = "EXACT"
	ResolutionAmbiguous Resolution = "AMBIGUOUS" // one of several candidates
)

// Dependency is one place in the code where the source entity depends on the
// target entity.
type Dependency struct {
	ID         string         `json:"id"`
	Source     string         `json:"source"`
	Target     string         `json:"target"`
	Type       DependencyType `json:"type"`
	Resolution Resolution     `json:"resolution"`
	AllColumns bool           `json:"allColumns"` // may involve columns that the code does not name
	Evidence   SourceLocation `json:"evidence"`
}
