package scanner

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"legacyscope/internal/model"
)

// SourceData is the content of one file.
type SourceData struct {
	Path   string // as passed to Read
	Text   string // without a leading byte order mark; every line break is "\n"
	SHA256 string // hash of the raw bytes, in lower-case hexadecimal; empty if they could not be read
}

// ErrInvalidPath means that a path does not have the form that Discover
// returns, for example because it is absolute, contains ".." or is hidden. It
// is a mistake of the caller, not a problem of the analyzed project.
var ErrInvalidPath = errors.New("invalid project path")

// ReadError is a problem with one file, which does not stop the analysis. Code
// is DiagnosticUnreadableFile or DiagnosticInvalidEncoding.
//
// The error text can contain a message of the operating system. It must not
// become part of the report, which has to be the same on every platform.
type ReadError struct {
	Path string
	Code model.DiagnosticCode
	Err  error
}

func (e *ReadError) Error() string {
	return fmt.Sprintf("cannot read %s: %v", e.Path, e.Err)
}

func (e *ReadError) Unwrap() error {
	return e.Err
}

// Reasons of a ReadError that do not come from the system.
var (
	ErrNotRegular  = errors.New("not a regular file, or reached through a link")
	ErrInvalidUTF8 = errors.New("not valid UTF-8 text")
	ErrNUL         = errors.New("contains a NUL byte")
)

// Read reads one file. The path must have the form that Discover returns;
// otherwise the error is ErrInvalidPath.
//
// If the file cannot be used, the error is a *ReadError. In case of an invalid
// encoding, the returned data still contains the hash.
func (s *Scanner) Read(path string) (SourceData, error) {
	if !isProjectPath(path) {
		return SourceData{}, fmt.Errorf("%w: %q", ErrInvalidPath, path)
	}
	data := SourceData{Path: path}
	raw, err := s.readRaw(path)
	if err != nil {
		return data, &ReadError{Path: path, Code: model.DiagnosticUnreadableFile, Err: err}
	}
	hash := sha256.Sum256(raw)
	data.SHA256 = hex.EncodeToString(hash[:])
	data.Text, err = decode(raw)
	if err != nil {
		return data, &ReadError{Path: path, Code: model.DiagnosticInvalidEncoding, Err: err}
	}
	return data, nil
}

// isProjectPath reports whether Discover could return path.
func isProjectPath(path string) bool {
	if !fs.ValidPath(path) || slices.ContainsFunc(strings.Split(path, "/"), isHidden) {
		return false
	}
	// On Windows these characters separate directories, drives and streams and
	// cannot be part of a name.
	return filepath.Separator != '\\' || !strings.ContainsAny(path, `\:`)
}

// readRaw returns the bytes of a regular file that is not reached through a
// link. The root already prevents access to anything outside the project, even
// if a link is created while this function runs, but it follows links that stay
// inside.
func (s *Scanner) readRaw(path string) ([]byte, error) {
	name, err := filepath.Localize(path)
	if err != nil {
		return nil, err
	}
	for i, c := range name {
		if c != filepath.Separator {
			continue
		}
		info, err := s.root.Lstat(name[:i])
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, ErrNotRegular
		}
	}
	info, err := s.root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	return s.root.ReadFile(name)
}

// decode checks the encoding and normalizes the text. Line numbers stay the
// same, because every line break is replaced by exactly one "\n".
func decode(raw []byte) (string, error) {
	if !utf8.Valid(raw) {
		return "", ErrInvalidUTF8
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return "", ErrNUL
	}
	text := strings.TrimPrefix(string(raw), "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n"), nil
}
