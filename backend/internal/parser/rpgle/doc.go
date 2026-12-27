// Package rpgle parses RPGLE sources.
//
// So far it contains the first step: the tokens of a file are grouped into
// statements, and damaged statements are reported and set apart. It does not
// know yet what a statement means. The rules are described in
// docs/rpgle-parser.md.
package rpgle
