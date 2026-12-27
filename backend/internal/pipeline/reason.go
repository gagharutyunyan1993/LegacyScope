package pipeline

import (
	"io/fs"
	"slices"
	"syscall"

	"legacyscope/internal/scanner"
)

// knownReasons are errors with a fixed text.
var knownReasons = []error{
	fs.ErrInvalid, fs.ErrPermission, fs.ErrExist, fs.ErrNotExist, fs.ErrClosed,
	scanner.ErrNotRegular, scanner.ErrInvalidUTF8, scanner.ErrNUL,
}

// knownReason returns the text of the first cause of an error that is known to
// contain no path and nothing else about the computer or the project: an error
// number of the system or one of the known reasons. The texts of all other
// errors are ignored, because they can contain anything. The result is empty if
// there is no such cause.
func knownReason(err error) string {
	if number, ok := err.(syscall.Errno); ok {
		return number.Error()
	}
	if slices.Contains(knownReasons, err) {
		return err.Error()
	}
	switch wrapper := err.(type) {
	case interface{ Unwrap() error }:
		return knownReason(wrapper.Unwrap())
	case interface{ Unwrap() []error }:
		for _, cause := range wrapper.Unwrap() {
			if reason := knownReason(cause); reason != "" {
				return reason
			}
		}
	}
	return ""
}
