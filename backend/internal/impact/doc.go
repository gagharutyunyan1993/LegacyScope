// Package impact finds everything that a change of one entity may affect. The
// contract is docs/impact-analysis.md.
//
// It works only on the dependency graph: it reads no source code and changes
// nothing.
package impact
