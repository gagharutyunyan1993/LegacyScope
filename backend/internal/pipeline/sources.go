package pipeline

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/resolver"
	"legacyscope/internal/scanner"
)

// project gives access to the files of a project. It is a scanner.Scanner;
// tests use it to produce errors.
type project interface {
	Discover() ([]string, error)
	Read(path string) (scanner.SourceData, error)
	Close() error
}

// collectSources returns all recognized files of the project in the directory
// root, sorted by path, with what their parsers found. This is the input of the
// resolver.
//
// Problems with single files become diagnostics. An error means that there is
// no meaningful result.
func collectSources(root string, registry *parser.Registry) ([]resolver.Source, error) {
	// Windows would replace the invalid bytes with U+FFFD and use another
	// directory.
	if !utf8.ValidString(root) {
		return nil, fmt.Errorf("the project directory %q is not valid UTF-8", root)
	}
	files, err := scanner.New(root)
	if err != nil {
		return nil, err
	}
	return collect(files, registry)
}

// collect does the work of collectSources and closes the project.
func collect(files project, registry *parser.Registry) (sources []resolver.Source, err error) {
	defer func() {
		if err = errors.Join(err, files.Close()); err != nil {
			sources = nil
		}
	}()
	paths, err := files.Discover()
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		language, parse := registry.Lookup(path)
		if language == "" {
			continue // not a source file
		}
		file := model.SourceFile{ID: model.FileID(path), Path: path, Language: language}
		source, err := process(files, file, parse)
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	return sources, nil
}

// process reads and parses one file. There is no parser if parse is nil.
func process(files project, file model.SourceFile, parse parser.Func) (resolver.Source, error) {
	if parse == nil {
		return withoutUnit(file, model.SourceStatusSkipped, model.DiagnosticUnsupportedLanguage)
	}
	data, err := files.Read(file.Path)
	if data.SHA256 != "" {
		file.SHA256 = new(data.SHA256) // a pointer into data would keep the text in memory
	}
	var unusable *scanner.ReadError
	if errors.As(err, &unusable) {
		return withoutUnit(file, model.SourceStatusFailed, unusable.Code)
	}
	if err != nil {
		return resolver.Source{}, err
	}
	file.Status = model.SourceStatusParsed
	forParser := file
	forParser.SHA256 = new(data.SHA256) // the parser could change it, even later
	unit := parseSafely(parse, forParser, data.Text)
	if unit == nil {
		return withoutUnit(file, model.SourceStatusFailed, model.DiagnosticParserFailure)
	}
	return resolver.Source{File: file, Unit: unit}, nil
}

// withoutUnit returns a file that was not parsed, with the reason.
func withoutUnit(file model.SourceFile, status model.SourceStatus, reason model.DiagnosticCode) (resolver.Source, error) {
	// The report must be the same on every computer, so the messages contain no
	// text of the operating system.
	message := ""
	switch reason {
	case model.DiagnosticUnsupportedLanguage:
		message = fmt.Sprintf("There is no parser for %s.", file.Language)
	case model.DiagnosticUnreadableFile:
		message = "The file cannot be read."
	case model.DiagnosticInvalidEncoding:
		message = "The file is not valid UTF-8 text or contains a NUL byte."
	case model.DiagnosticParserFailure:
		message = "The parser failed unexpectedly."
	}
	diagnostic, err := model.NewDiagnostic(reason, file.ID, nil, message)
	if err != nil {
		return resolver.Source{}, fmt.Errorf("file %q: %w", file.Path, err)
	}
	file.Status = status
	return resolver.Source{File: file, Diagnostics: []model.Diagnostic{diagnostic}}, nil
}
