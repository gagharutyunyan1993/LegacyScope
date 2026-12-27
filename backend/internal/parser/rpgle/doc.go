// Package rpgle parses RPGLE sources.
//
// The tokens of a file are grouped into statements, and the statements are
// read as declarations with their scopes and searched for references. Damaged
// code is reported and set apart. SQL is not analyzed yet. The rules are
// described in docs/rpgle-parser.md.
package rpgle
