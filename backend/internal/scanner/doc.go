// Package scanner finds the files of a project and reads their text.
//
// It knows nothing about languages: it lists files of every type, and the
// parser registry decides which of them are source files. It only reads, never
// follows symbolic links below the project root and never leaves the root.
package scanner
