package failure

import (
	"bytes"
	"fmt"
	"path"
	"runtime"
	"strings"
	"testing"
)

// placeOf returns the place of the panic of a function.
func placeOf(fail func() int) (place string) {
	defer func() {
		recover()
		place = Place("legacyscope/internal/failure.placeOf")
	}()
	fail()
	return "no panic"
}

func TestPlace(t *testing.T) {
	line := 0
	here := func() {
		_, _, line, _ = runtime.Caller(1)
	}
	var list []int
	leaf := func() int { here(); panic("secret") }
	var recursive func(depth int) int
	recursive = func(depth int) int {
		if depth == 0 {
			return leaf()
		}
		return recursive(depth-1) + 1
	}
	for name, fail := range map[string]func() int{
		"panic":            func() int { here(); panic("secret") },
		"nil":              func() int { here(); panic(nil) },
		"runtime":          func() int { here(); return list[len(list)] },
		"standard library": func() int { here(); return len(strings.Repeat("x", -1)) },
		"deep":             func() int { return recursive(10_000) },
		"in a deferred function": func() (n int) {
			defer func() { here(); panic("second") }()
			panic("first")
		},
	} {
		if got, want := placeOf(fail), fmt.Sprintf("failure/failure_test.go:%d", line); got != want || line == 0 {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
		if got := placeOf(fail); path.IsAbs(got) || strings.Contains(got, "secret") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// The code that catches the panic is not the place.
func TestUnknownPlace(t *testing.T) {
	var missing *bytes.Buffer
	for name, fail := range map[string]func() int{"no function": nil, "only the standard library": missing.Len} {
		if got := placeOf(fail); got != "" {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
