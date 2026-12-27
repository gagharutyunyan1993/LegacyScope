package model

import (
	"reflect"
	"strings"
	"testing"
)

func TestDiagnosticMetadata(t *testing.T) {
	tests := []struct {
		code     string
		severity string
		mayHide  bool
	}{
		{"UNREADABLE_FILE", "ERROR", true},
		{"INVALID_ENCODING", "ERROR", true},
		{"PARSER_FAILURE", "ERROR", true},
		{"SYNTAX_ERROR", "ERROR", true},
		{"UNSUPPORTED_LANGUAGE", "INFO", true},
		{"UNSUPPORTED_FORMAT", "WARNING", true},
		{"UNSUPPORTED_SYNTAX", "WARNING", true},
		{"UNSUPPORTED_SQL", "WARNING", true},
		{"UNSUPPORTED_NATIVE_IO", "WARNING", true},
		{"CONDITIONAL_COMPILATION", "INFO", false},
		{"DUPLICATE_DECLARATION", "WARNING", true},
		{"CIRCULAR_INCLUDE", "WARNING", false},
		{"UNRESOLVED_INCLUDE", "WARNING", true},
		{"UNKNOWN_PROGRAM", "WARNING", true},
		{"UNKNOWN_PROCEDURE", "WARNING", true},
		{"UNKNOWN_SYMBOL", "WARNING", true},
		{"DYNAMIC_CALL", "WARNING", true},
		{"DYNAMIC_FILE", "WARNING", true},
		{"DYNAMIC_SQL", "WARNING", true},
		{"AMBIGUOUS_REFERENCE", "WARNING", false},
	}
	if len(tests) != 20 {
		t.Fatalf("the table has %d codes, want 20", len(tests))
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			severity, mayHide, ok := DiagnosticMetadata(DiagnosticCode(tt.code))
			if !ok {
				t.Fatal("code is not known")
			}
			if string(severity) != tt.severity || mayHide != tt.mayHide {
				t.Errorf("got %s, %t, want %s, %t", severity, mayHide, tt.severity, tt.mayHide)
			}
		})
	}
}

func TestDiagnosticMetadataMatchesDocument(t *testing.T) {
	rows := docTable(t, "#### Diagnostic codes\n")
	if len(rows) != 20 {
		t.Errorf("the document has %d codes, want 20", len(rows))
	}
	for _, row := range rows {
		code := strings.Trim(row[0], "`")
		severity, mayHide, ok := DiagnosticMetadata(DiagnosticCode(code))
		if !ok || string(severity) != row[1] || mayHide != (row[2] == "yes") {
			t.Errorf("%s: got %s, %t, %t, want %s, %s", code, severity, mayHide, ok, row[1], row[2])
		}
	}
}

func TestDiagnosticMetadataUnknownCode(t *testing.T) {
	for _, code := range []DiagnosticCode{"", "NO_SUCH_CODE", "syntax_error", " SYNTAX_ERROR"} {
		if severity, mayHide, ok := DiagnosticMetadata(code); ok || severity != "" || mayHide {
			t.Errorf("%q: got %q, %t, %t, want no metadata", code, severity, mayHide, ok)
		}
	}
}

func TestNewDiagnostic(t *testing.T) {
	location := &SourceLocation{File: "a.rpgle", StartLine: 3, EndLine: 3}
	got, err := NewDiagnostic(DiagnosticUnsupportedLanguage, "file:a.rpgle", location, "No parser.")
	if err != nil {
		t.Fatal(err)
	}
	want := Diagnostic{Severity: SeverityInfo, Code: DiagnosticUnsupportedLanguage, Message: "No parser.",
		MayHideDependencies: true, FileID: "file:a.rpgle", Location: location}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	if got, err := NewDiagnostic("NO_SUCH_CODE", "file:a.rpgle", nil, "m"); err == nil || got != (Diagnostic{}) {
		t.Errorf("unknown code: got %+v, %v, want an error", got, err)
	}
}
