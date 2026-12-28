package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// checkPattern accepts the patterns that written understands: ".", "./a/b", and
// both followed by "/...".
func checkPattern(pattern string) error {
	directory := strings.TrimSuffix(pattern, "/...")
	name, isRelative := strings.CutPrefix(directory, "./")
	isHidden := strings.HasPrefix(name, ".") || strings.Contains(name, "/.")
	if directory != "." && (!isRelative || isHidden || path.Clean(name) != name || strings.Contains(name, "...")) {
		return fmt.Errorf("%q is not a package like ./internal/lexer or ./internal/...", pattern)
	}
	return nil
}

// declaration is a fuzz target in a source file of its package.
type declaration struct {
	target
	file string
}

func targetsOf(declared []declaration) []target {
	var targets []target
	for _, d := range declared {
		targets = append(targets, d.target)
	}
	return unique(targets)
}

// written returns the fuzz targets in the source files of the packages. Unlike
// Go, it also reads files that Go leaves out because of a build tag or the name
// of a system, so the comparison shows targets that would never be tested. It
// also leaves out what Go never uses: files and directories that begin with "_"
// or ".", directories "testdata", and other modules.
func written(patterns []string) ([]declaration, error) {
	var declared []declaration
	var problems []error
	read := func(file string) {
		// Also after an error, the result contains everything before it.
		syntax, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			problems = append(problems, err)
		}
		if syntax == nil {
			return
		}
		pkg := "."
		if directory := filepath.ToSlash(filepath.Dir(file)); directory != "." {
			pkg = "./" + directory
		}
		for _, d := range syntax.Decls {
			if function, ok := d.(*ast.FuncDecl); ok && isTarget(function) {
				declared = append(declared, declaration{target{pkg: pkg, name: function.Name.Name}, filepath.Base(file)})
			}
		}
	}
	for _, pattern := range patterns {
		directory, isTree := strings.CutSuffix(pattern, "/...")
		root := filepath.Clean(directory)
		err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || file == root {
				return err
			}
			isIgnored := strings.HasPrefix(entry.Name(), "_") || strings.HasPrefix(entry.Name(), ".")
			if entry.IsDir() {
				_, err := os.Stat(filepath.Join(file, "go.mod"))
				if !isTree || isIgnored || entry.Name() == "testdata" || err == nil {
					return fs.SkipDir
				}
			} else if !isIgnored && strings.HasSuffix(file, "_test.go") {
				read(file)
			}
			return nil
		})
		problems = append(problems, err)
	}
	return declared, errors.Join(problems...)
}

// isTarget follows the rule of Go, which looks at the name of the type only,
// because "testing" can be imported under any name.
func isTarget(function *ast.FuncDecl) bool {
	rest, isFuzz := strings.CutPrefix(function.Name.Name, "Fuzz")
	first, _ := utf8.DecodeRuneInString(rest)
	parameters := function.Type.Params.List
	if !isFuzz || unicode.IsLower(first) || function.Recv != nil || len(parameters) != 1 {
		return false
	}
	pointer, ok := parameters[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch name := pointer.X.(type) {
	case *ast.Ident: // import . "testing"
		return name.Name == "F"
	case *ast.SelectorExpr:
		return name.Sel.Name == "F"
	}
	return false
}

// unique sorts the targets by their packages and leaves out repetitions.
func unique(targets []target) []target {
	var result []target
	for _, t := range targets {
		if !slices.Contains(result, t) {
			result = append(result, t)
		}
	}
	slices.SortStableFunc(result, func(a, b target) int { return strings.Compare(a.pkg, b.pkg) })
	return result
}

// without returns the targets that are not among the others, one in each line.
func without(targets, others []target) string {
	var lines strings.Builder
	for _, t := range targets {
		if !slices.Contains(others, t) {
			fmt.Fprintf(&lines, "\n  %v", t)
		}
	}
	return lines.String()
}
