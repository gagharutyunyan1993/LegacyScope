package model

// ImpactResult lists the entities that a change of the target may affect.
// Create it with NewImpactResult.
type ImpactResult struct {
	Target   string       `json:"target"`
	Complete bool         `json:"complete"` // false if dependencies may be missing
	Items    []ImpactItem `json:"items"`    // never nil
}

// NewImpactResult returns an impact result. Nil items become an empty list.
func NewImpactResult(target string, complete bool, items []ImpactItem) ImpactResult {
	if items == nil {
		items = []ImpactItem{}
	}
	return ImpactResult{Target: target, Complete: complete, Items: items}
}

// ImpactItem is one affected entity. Create it with NewImpactItem.
type ImpactItem struct {
	EntityID string   `json:"entityId"`
	Distance int      `json:"distance"` // number of dependencies in Path
	Path     []string `json:"path"`     // dependency identifiers, starting at the target; never nil
}

// NewImpactItem returns an affected entity. Its distance is the length of the
// path. A nil path becomes an empty list.
func NewImpactItem(entityID string, path []string) ImpactItem {
	if path == nil {
		path = []string{}
	}
	return ImpactItem{EntityID: entityID, Distance: len(path), Path: path}
}
