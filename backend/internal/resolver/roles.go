package resolver

import (
	"slices"
	"strings"

	"legacyscope/internal/model"
)

// copybookExtension is the extension of files that are always copybooks.
const copybookExtension = ".rpgleinc"

func hasCopybookExtension(path string) bool {
	start := len(path) - len(copybookExtension)
	return start >= 0 && strings.EqualFold(path[start:], copybookExtension)
}

// statusOf returns the status of a parsed file with the given diagnostics.
func statusOf(diagnostics []model.Diagnostic) model.SourceStatus {
	if slices.ContainsFunc(diagnostics, isIncomplete) {
		return model.SourceStatusPartial
	}
	return model.SourceStatusParsed
}

// isIncomplete reports whether a diagnostic says that a part of its file was
// not analyzed. A name that cannot be resolved is no such part.
func isIncomplete(d model.Diagnostic) bool {
	switch d.Code {
	case model.DiagnosticSyntaxError, model.DiagnosticUnsupportedSyntax, model.DiagnosticUnsupportedSQL, model.DiagnosticUnsupportedNativeIO:
		return true
	}
	return false
}
