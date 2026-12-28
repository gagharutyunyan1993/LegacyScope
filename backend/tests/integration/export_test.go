package integration

import (
	"os"
	"testing"
)

// TestExportReport writes the report of the largest "Mass Dependency" project to
// the file that LEGACYSCOPE_EXPORT names. The performance checks of the frontend
// use it. Without the variable, there is nothing to do.
func TestExportReport(t *testing.T) {
	file := os.Getenv("LEGACYSCOPE_EXPORT")
	if file == "" {
		t.Skip("LEGACYSCOPE_EXPORT is not set")
	}
	report := succeed(t, "", "analyze", create(t, massDependency(1000)), "--name", "Mass Dependency")
	noError(t, os.WriteFile(file, []byte(report), 0o666))
}
