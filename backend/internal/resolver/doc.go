// Package resolver decides what the names in the parsed files of a project
// refer to. The contract is docs/symbol-resolver.md.
//
// It works only on the intermediate representation: it opens no files, calls no
// parser and does not change its input.
package resolver
