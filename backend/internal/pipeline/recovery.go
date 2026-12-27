package pipeline

import (
	"legacyscope/internal/failure"
	"legacyscope/internal/model"
	"legacyscope/internal/parser"
)

// parseSafely calls the parser and returns nil if it panics, which is a mistake
// in the parser. Whatever it found until then is dropped, because it can be
// incomplete. The place says where the parser failed, such as
// "rpgle/parser.go:142"; it is empty if this is not known. The value of the
// panic can contain source text, so it is dropped, too.
//
// Nothing else belongs in here: a mistake of the pipeline must not look like a
// problem with one file.
func parseSafely(parse parser.Func, file model.SourceFile, text string) (unit *model.ParsedUnit, place string) {
	defer func() {
		if recover() != nil {
			unit, place = nil, failure.Place("legacyscope/internal/pipeline.parseSafely")
		}
	}()
	return new(parse(file, text)), ""
}
