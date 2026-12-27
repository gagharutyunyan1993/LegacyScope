package model

import "fmt"

// Severity is the severity of a diagnostic.
type Severity string

const (
	SeverityError   Severity = "ERROR"
	SeverityWarning Severity = "WARNING"
	SeverityInfo    Severity = "INFO"
)

// DiagnosticCode identifies a kind of problem in the analyzed code.
type DiagnosticCode string

const (
	DiagnosticUnreadableFile         DiagnosticCode = "UNREADABLE_FILE"
	DiagnosticInvalidEncoding        DiagnosticCode = "INVALID_ENCODING"
	DiagnosticParserFailure          DiagnosticCode = "PARSER_FAILURE"
	DiagnosticSyntaxError            DiagnosticCode = "SYNTAX_ERROR"
	DiagnosticUnsupportedLanguage    DiagnosticCode = "UNSUPPORTED_LANGUAGE"
	DiagnosticUnsupportedFormat      DiagnosticCode = "UNSUPPORTED_FORMAT"
	DiagnosticUnsupportedSyntax      DiagnosticCode = "UNSUPPORTED_SYNTAX"
	DiagnosticUnsupportedSQL         DiagnosticCode = "UNSUPPORTED_SQL"
	DiagnosticUnsupportedNativeIO    DiagnosticCode = "UNSUPPORTED_NATIVE_IO"
	DiagnosticConditionalCompilation DiagnosticCode = "CONDITIONAL_COMPILATION"
	DiagnosticDuplicateDeclaration   DiagnosticCode = "DUPLICATE_DECLARATION"
	DiagnosticCircularInclude        DiagnosticCode = "CIRCULAR_INCLUDE"
	DiagnosticUnresolvedInclude      DiagnosticCode = "UNRESOLVED_INCLUDE"
	DiagnosticUnknownProgram         DiagnosticCode = "UNKNOWN_PROGRAM"
	DiagnosticUnknownProcedure       DiagnosticCode = "UNKNOWN_PROCEDURE"
	DiagnosticUnknownSymbol          DiagnosticCode = "UNKNOWN_SYMBOL"
	DiagnosticDynamicCall            DiagnosticCode = "DYNAMIC_CALL"
	DiagnosticDynamicFile            DiagnosticCode = "DYNAMIC_FILE"
	DiagnosticDynamicSQL             DiagnosticCode = "DYNAMIC_SQL"
	DiagnosticAmbiguousReference     DiagnosticCode = "AMBIGUOUS_REFERENCE"
)

// Diagnostic is an error, warning or note about the analyzed code. Create it
// with NewDiagnostic, so that its severity always matches its code.
type Diagnostic struct {
	ID                  string          `json:"id"`
	Severity            Severity        `json:"severity"`
	Code                DiagnosticCode  `json:"code"`
	Message             string          `json:"message"`
	MayHideDependencies bool            `json:"mayHideDependencies"`
	FileID              string          `json:"fileId"`
	Location            *SourceLocation `json:"location"` // nil if the problem concerns the whole file
}

// DiagnosticMetadata returns the properties that a code determines: its
// severity and whether dependencies may be missing because of the problem.
// ok is false if the code is unknown.
func DiagnosticMetadata(code DiagnosticCode) (severity Severity, mayHideDependencies, ok bool) {
	switch code {
	case DiagnosticUnreadableFile,
		DiagnosticInvalidEncoding,
		DiagnosticParserFailure,
		DiagnosticSyntaxError:
		return SeverityError, true, true
	case DiagnosticUnsupportedFormat,
		DiagnosticUnsupportedSyntax,
		DiagnosticUnsupportedSQL,
		DiagnosticUnsupportedNativeIO,
		DiagnosticDuplicateDeclaration,
		DiagnosticUnresolvedInclude,
		DiagnosticUnknownProgram,
		DiagnosticUnknownProcedure,
		DiagnosticUnknownSymbol,
		DiagnosticDynamicCall,
		DiagnosticDynamicFile,
		DiagnosticDynamicSQL:
		return SeverityWarning, true, true
	case DiagnosticCircularInclude,
		DiagnosticAmbiguousReference:
		return SeverityWarning, false, true
	case DiagnosticUnsupportedLanguage:
		return SeverityInfo, true, true
	case DiagnosticConditionalCompilation:
		return SeverityInfo, false, true
	}
	return "", false, false
}

// NewDiagnostic returns a diagnostic without an identifier; diagnostics are
// numbered when the report is complete. It fails only if the code is unknown.
func NewDiagnostic(code DiagnosticCode, fileID string, location *SourceLocation, message string) (Diagnostic, error) {
	severity, mayHide, ok := DiagnosticMetadata(code)
	if !ok {
		return Diagnostic{}, fmt.Errorf("unknown diagnostic code %q", code)
	}
	return Diagnostic{
		Severity:            severity,
		Code:                code,
		Message:             message,
		MayHideDependencies: mayHide,
		FileID:              fileID,
		Location:            location,
	}, nil
}
