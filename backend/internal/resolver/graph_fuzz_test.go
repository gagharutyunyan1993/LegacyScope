package resolver

import (
	"fmt"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// FuzzIncludeGraph compares the result for small projects with that of a
// simple version, which looks at all pairs of files again and again.
func FuzzIncludeGraph(f *testing.F) {
	f.Add([]byte{6, 0, 0, 1, 1, 2, 3, 1, 3, 3, 5, 5, 1, 0})
	f.Add([]byte{12, 1, 1, 1, 1, 1, 1, 0, 1, 1, 1, 1, 1, 0, 1, 1, 2, 2, 3, 3, 0, 6, 7, 7, 8, 8, 6, 4, 4})
	f.Add([]byte{4, 0, 0, 0, 0, 0, 20, 1, 21, 2, 22, 3, 3})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) == 0 || len(program) > 80 {
			return
		}
		take := func(count int) int {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return int(b) % count
		}

		// Files 0 and 1 are a.rpgle and a.rpgleinc, files 2 and 3 are b.rpgle and
		// b.rpgleinc, and so on. They are sorted by path.
		count := 1 + take(12)
		paths, kinds, directives := make([]string, count), make([]int, count), make([][]string, count)
		targets := make([][][]int, count) // of each directive
		for i := range count {
			paths[i] = fmt.Sprintf("%c%s", 'a'+i/2, []string{".rpgle", ".rpgleinc"}[i%2])
			kinds[i] = take(4)
		}
		for len(program) > 0 {
			from, to := take(count), take(count*3/2+2)
			var found []int
			switch {
			case to < count: // a path
				directives[from] = append(directives[from], paths[to])
				found = []int{to}
			case to < count+(count+1)/2: // a name, for one file or two
				name := to - count
				directives[from] = append(directives[from], fmt.Sprintf("none.*|%c.*|a.*", 'a'+name))
				for i := range count {
					if i/2 == name {
						found = append(found, i)
					}
				}
			default:
				directives[from] = append(directives[from], "none.rpgle")
			}
			targets[from] = append(targets[from], found)
		}
		sources := make([]Source, count)
		for i, path := range paths {
			switch kinds[i] {
			case 0:
				sources[i] = parsed(path, directives[i]...)
			case 1:
				sources[i] = limited(path, directives[i]...)
			case 2:
				sources[i] = unparsed(path, model.SourceStatusSkipped, model.DiagnosticUnsupportedLanguage)
			case 3:
				sources[i] = failed(path)
			}
			if kinds[i] > 1 {
				targets[i] = nil
			}
		}

		// A file counts if it does so alone or if one that counts includes it.
		active, included := make([]bool, count), make([]bool, count)
		for range count + 1 {
			for i := range count {
				active[i] = active[i] || kinds[i] == 0 || i%2 == 1 || included[i]
				for _, found := range targets[i] {
					for _, target := range found {
						included[target] = included[target] || active[i]
					}
				}
			}
		}
		reaches := make([][]bool, count)
		for i := range count {
			reaches[i] = make([]bool, count)
			for _, found := range targets[i] {
				for _, target := range found {
					reaches[i][target] = active[i]
				}
			}
		}
		for middle := range count {
			for i := range count {
				for j := range count {
					reaches[i][j] = reaches[i][j] || reaches[i][middle] && reaches[middle][j]
				}
			}
		}

		var files, includes, diagnostics []string
		for i, path := range paths {
			role, status := "-", []string{"PARSED", "PARSED", "SKIPPED", "FAILED"}[kinds[i]]
			switch {
			case included[i] || i%2 == 1:
				role = "COPYBOOK"
			case active[i] && kinds[i] < 2:
				role = "PROGRAM_SOURCE"
			}
			switch {
			case kinds[i] == 1 && !active[i]:
				status = "SKIPPED"
				diagnostics = append(diagnostics, "file:"+path+" UNSUPPORTED_FORMAT")
			case kinds[i] == 2:
				diagnostics = append(diagnostics, "file:"+path+" UNSUPPORTED_LANGUAGE")
			case kinds[i] == 3:
				diagnostics = append(diagnostics, "file:"+path+" INVALID_ENCODING")
			}
			files = append(files, path+" "+role+" "+status)
			if !active[i] {
				continue
			}
			circular := 0
			for line, found := range targets[i] {
				resolution := "EXACT"
				switch len(found) {
				case 0:
					diagnostics = append(diagnostics, fmt.Sprintf("%s:%d UNRESOLVED_INCLUDE", path, line+1))
				case 2:
					resolution = "AMBIGUOUS"
					diagnostics = append(diagnostics, fmt.Sprintf("%s:%d AMBIGUOUS_REFERENCE", path, line+1))
				}
				for _, target := range found {
					includes = append(includes, fmt.Sprintf("%s:%d -> %s %s", path, line+1, paths[target], resolution))
					if circular == 0 && (target == i || reaches[target][i]) {
						circular = line + 1
					}
				}
			}
			for before := range i {
				if reaches[i][before] && reaches[before][i] {
					circular = 0 // an earlier file has the diagnostic
				}
			}
			if circular > 0 {
				diagnostics = append(diagnostics, fmt.Sprintf("%s:%d CIRCULAR_INCLUDE", path, circular))
			}
		}
		want := strings.TrimSpace(strings.Join(files, "\n") + "\n" + strings.Join(includes, "\n") + "\n" + strings.Join(diagnostics, "\n"))
		if got := describe(resolve(t, sources)); got != want {
			t.Fatalf("directives %q\ngot\n%s\nwant\n%s", directives, got, want)
		}
	})
}
