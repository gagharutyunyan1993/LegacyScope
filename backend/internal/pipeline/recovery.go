package pipeline

import (
	"legacyscope/internal/model"
	"legacyscope/internal/parser"
)

// parseSafely calls the parser and returns nil if it panics, which is a mistake
// in the parser. Whatever it found until then is dropped, because it can be
// incomplete.
//
// Nothing else belongs in here: a mistake of the pipeline must not look like a
// problem with one file.
func parseSafely(parse parser.Func, file model.SourceFile, text string) (unit *model.ParsedUnit) {
	defer func() {
		if recover() != nil {
			unit = nil
		}
	}()
	return new(parse(file, text))
}
