package pipeline

import (
	"fmt"
	"path"
	"runtime"
	"strings"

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
			unit, place = nil, placeOfPanic()
		}
	}()
	return new(parse(file, text)), ""
}

// placeOfPanic returns the innermost line of LegacyScope that led to the panic.
// It must be called by the deferred function in parseSafely.
func placeOfPanic() string {
	const module, end = "legacyscope/", "legacyscope/internal/pipeline.parseSafely"
	callers := make([]uintptr, 100)
	callers = callers[:runtime.Callers(3, callers)] // without this function and the deferred one
	frames := runtime.CallersFrames(callers)
	for more := true; more; {
		var frame runtime.Frame
		frame, more = frames.Next()
		if frame.Function == end {
			break
		}
		if strings.HasPrefix(frame.Function, module) {
			// The directory of the build must stay private.
			return fmt.Sprintf("%s/%s:%d", path.Base(path.Dir(frame.File)), path.Base(frame.File), frame.Line)
		}
	}
	return ""
}
