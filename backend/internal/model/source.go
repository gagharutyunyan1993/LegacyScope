package model

// Language is the language of a recognized source file.
type Language string

const (
	LanguageRPGLE Language = "RPGLE"
	LanguageRPG   Language = "RPG"
	LanguageCOBOL Language = "COBOL"
	LanguageCL    Language = "CL"
	LanguageDDS   Language = "DDS"
	LanguageSQL   Language = "SQL"
)

// SourceRole says how a source file is used.
type SourceRole string

const (
	SourceRoleProgramSource SourceRole = "PROGRAM_SOURCE"
	SourceRoleCopybook      SourceRole = "COPYBOOK"
)

// SourceStatus says how much of a source file was analyzed.
type SourceStatus string

const (
	SourceStatusParsed  SourceStatus = "PARSED"
	SourceStatusPartial SourceStatus = "PARTIAL"
	SourceStatusFailed  SourceStatus = "FAILED"
	SourceStatusSkipped SourceStatus = "SKIPPED"
)

// SourceFile is a file in a recognized language, whether or not it was parsed.
type SourceFile struct {
	ID       string       `json:"id"`
	Path     string       `json:"path"` // relative to the project root, with "/"
	Language Language     `json:"language"`
	Role     *SourceRole  `json:"role"` // nil if unknown
	Status   SourceStatus `json:"status"`
	SHA256   *string      `json:"sha256"` // lower-case hexadecimal; nil if the file was not read
}

// SourceLocation is a range of lines in a file. Lines start at 1 and both
// ends are included.
type SourceLocation struct {
	File      string `json:"file"` // path of a SourceFile
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
}
