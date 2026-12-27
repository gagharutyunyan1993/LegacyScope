// Package failure finds out where LegacyScope failed. The result is meant for
// users: it tells nothing about the analyzed project or the computer.
package failure

import (
	"fmt"
	"path"
	"runtime"
	"strings"
)

// Place returns the innermost line of LegacyScope that led to a panic, such as
// "rpgle/parser.go:142". It is empty if there is none, for example because the
// code comes only from the standard library.
//
// Place must be called directly by the deferred function that recovers from the
// panic. The function that contains this deferred function is the end of the
// search; its name is given with the path of its package.
func Place(end string) string {
	const module = "legacyscope/"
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
