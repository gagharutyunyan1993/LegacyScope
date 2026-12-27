// Package rpgle parses RPGLE sources.
//
// The tokens of a file are grouped into statements, and the statements are
// read as declarations with their scopes. Damaged code is reported and set
// apart. References such as calls are not extracted yet. The rules are
// described in docs/rpgle-parser.md.
package rpgle
