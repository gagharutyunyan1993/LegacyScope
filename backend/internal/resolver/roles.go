package resolver

import (
	"strings"

	"legacyscope/internal/model"
)

// copybookExtension is the extension of files that are always copybooks.
const copybookExtension = ".rpgleinc"

func hasCopybookExtension(path string) bool {
	start := len(path) - len(copybookExtension)
	return start >= 0 && strings.EqualFold(path[start:], copybookExtension)
}

// statusOf returns the status of a parsed file.
func statusOf(unit *model.ParsedUnit) model.SourceStatus {
	for _, d := range unit.Diagnostics {
		switch d.Code {
		case model.DiagnosticSyntaxError, model.DiagnosticUnsupportedSyntax, model.DiagnosticUnsupportedSQL, model.DiagnosticUnsupportedNativeIO:
			return model.SourceStatusPartial
		}
	}
	return model.SourceStatusParsed
}
