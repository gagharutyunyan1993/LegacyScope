package model

// AnalysisResult is the root of the JSON report. Create it with
// NewAnalysisResult.
type AnalysisResult struct {
	SchemaVersion   string           `json:"schemaVersion"`
	AnalyzerVersion string           `json:"analyzerVersion"`
	Project         Project          `json:"project"`
	Files           []SourceFile     `json:"files"`
	Programs        []Program        `json:"programs"`
	Procedures      []Procedure      `json:"procedures"`
	Variables       []Variable       `json:"variables"`
	Tables          []DatabaseTable  `json:"tables"`
	Columns         []DatabaseColumn `json:"columns"`
	Dependencies    []Dependency     `json:"dependencies"`
	Diagnostics     []Diagnostic     `json:"diagnostics"`
	Impact          *ImpactResult    `json:"impact"` // nil if no impact target was given
}

// NewAnalysisResult returns a result without entities. Its lists are empty but
// not nil, because the report must contain [] rather than null.
func NewAnalysisResult(schemaVersion, analyzerVersion string) AnalysisResult {
	return AnalysisResult{
		SchemaVersion:   schemaVersion,
		AnalyzerVersion: analyzerVersion,
		Files:           []SourceFile{},
		Programs:        []Program{},
		Procedures:      []Procedure{},
		Variables:       []Variable{},
		Tables:          []DatabaseTable{},
		Columns:         []DatabaseColumn{},
		Dependencies:    []Dependency{},
		Diagnostics:     []Diagnostic{},
	}
}
