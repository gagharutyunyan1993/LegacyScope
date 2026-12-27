// Package sql finds the tables and columns that an embedded SQL statement
// uses.
//
// It knows nothing about the language that contains the statement. It is not
// an SQL compiler: a statement is read as far as needed to say reliably which
// names are tables and columns, and everything else gets a diagnostic. The
// rules are described in docs/sql-parser.md.
package sql
