// Package report writes the result of an analysis as canonical JSON. The
// contract is docs/json-report.md.
package report

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"legacyscope/internal/model"
)

// bufferSize keeps the number of write calls small for large reports.
const bufferSize = 64 << 10

// Write writes the report in the canonical format of docs/data-model.md. It
// changes neither the result nor its order and does not close the writer.
//
// Text that is not valid UTF-8 is an error, because JSON cannot represent it.
// After any error, the writer may have received the beginning of a report.
func Write(w io.Writer, result *model.AnalysisResult) error {
	if w == nil {
		return errors.New("write report: no writer")
	}
	if result == nil {
		return errors.New("write report: no result")
	}
	buffer := bufio.NewWriterSize(strictWriter{w}, bufferSize)
	err := json.MarshalWrite(buffer, result, jsontext.WithIndent("  "))
	if err == nil {
		buffer.WriteByte('\n') // Flush returns its error
		err = buffer.Flush()
	}
	if err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

// strictWriter makes sure that a writer that takes less than it was given and
// returns no error cannot damage the report or be called forever.
type strictWriter struct{ w io.Writer }

func (s strictWriter) Write(p []byte) (int, error) {
	n, err := s.w.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return 0, err // the count of a broken writer cannot be trusted
	}
	return n, nil
}
