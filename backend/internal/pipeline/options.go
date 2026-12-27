package pipeline

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"legacyscope/internal/model"
)

// Options are the settings of one analysis. The zero value is a complete
// analysis without a project name and without an impact target.
type Options struct {
	ProjectName     *string      // appears in the report; nil if there is none
	Target          *string      // identifier of the entity whose impact is analyzed; nil if there is none
	AnalyzerVersion string       // appears in the report; the version of LegacyScope if empty
	OnNotice        func(Notice) // receives details that do not belong in the report; can be nil
}

// Notice says why a file could not be analyzed. The same problem is a
// diagnostic in the report, but without the detail, which can be different on
// every computer.
type Notice struct {
	Code   model.DiagnosticCode // DiagnosticUnreadableFile, DiagnosticInvalidEncoding or DiagnosticParserFailure
	Path   string               // relative to the project directory, with "/"
	Detail string               // can be empty
}

// copy returns options that share no variables with the caller, whose callback
// could change them during the analysis.
func (o Options) copy() Options {
	if o.ProjectName != nil {
		o.ProjectName = new(*o.ProjectName)
	}
	if o.Target != nil {
		o.Target = new(*o.Target)
	}
	return o
}

// checkInput returns an error if a value cannot be used. Values are never
// changed; whether the target exists is decided by the impact analysis.
func checkInput(root string, options Options) error {
	// Windows would replace invalid bytes in the root with U+FFFD and use
	// another directory. The other values could not be written to the report.
	for _, value := range []struct {
		name string
		text *string
	}{{"project directory", &root}, {"project name", options.ProjectName}, {"impact target", options.Target}} {
		switch {
		case value.text == nil: // not given
		case *value.text == "":
			return fmt.Errorf("the %s is empty", value.name)
		case !utf8.ValidString(*value.text):
			return fmt.Errorf("the %s is not valid UTF-8", value.name)
		}
	}
	if !utf8.ValidString(options.AnalyzerVersion) {
		return errors.New("the analyzer version is not valid UTF-8")
	}
	return nil
}
