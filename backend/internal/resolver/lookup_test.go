package resolver

import (
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// lookupIn returns a function that looks up a name from a procedure of the
// first file, or from its file level, and describes what is found.
func lookupIn(t testing.TB, sources ...Source) func(procedure, name string) string {
	t.Helper()
	files, err := ResolveIncludes(sources)
	if err != nil {
		t.Fatal(err)
	}
	e, err := BuildEntities(files)
	if err != nil {
		t.Fatal(err)
	}
	first := 0
	for files.Files[first].Path != sources[0].File.Path {
		first++
	}
	l := newLookup(e.symbols, declaredNames(e.symbols))
	return func(procedure, name string) string {
		s := e.symbols.scopes[first][0]
		if procedure != "" {
			s = s.names[procedure].entity.inside
		}
		found, _ := l.find(s, name)
		if found == nil {
			return "-"
		}
		text := path.Base(found.Location.File) + " " + describeSymbol(found)
		return strings.TrimSpace(text)
	}
}

// declaredNames returns all names that something in the project declares.
func declaredNames(table *symbolTable) map[string]bool {
	names := map[string]bool{}
	for _, scopes := range table.scopes {
		for _, s := range scopes {
			if s != nil {
				for name := range s.names {
					names[name] = true
				}
			}
		}
	}
	return names
}

func TestVisibleNames(t *testing.T) {
	find := lookupIn(t, source("A.rpgle", `dcl-ds row;
  items char(1) dim(10);
  both ind;
end-ds;
dcl-ds other;
  items ind;
end-ds;
dcl-ds full qualified;
  hidden ind;
  dcl-ds nested;
    deep ind;
  end-ds;
end-ds;
dcl-ds *n;
  free ind;
end-ds;
dcl-pr both; end-pr;
dcl-pr p; end-pr;
dcl-s total ind;
dcl-pr q; end-pr;
dcl-proc p;
  dcl-ds local;
    items ind;
    inner ind;
  end-ds;
  dcl-pr total; end-pr;
  dcl-s q ind;
end-proc;
dcl-ds row;
  lost ind;
end-ds;`))
	for _, tt := range [][3]string{
		{"", "ITEMS", "VARIABLE @3 variable:A.ROW.ITEMS"},
		{"", "BOTH", "PROTOTYPE @18"},
		{"", "HIDDEN", "-"},
		{"", "NESTED", "-"},
		{"", "DEEP", "-"},
		{"", "FREE", "VARIABLE @16 variable:A.FREE"},
		{"", "P", "PROCEDURE @22 procedure:A.P"},
		{"", "TOTAL", "VARIABLE @20 variable:A.TOTAL"},
		{"", "ROW", "VARIABLE @2 variable:A.ROW"},
		{"", "INNER", "-"},
		{"", "LOST", "-"},
		{"", "items", "-"}, // names have to be normalized
		{"P", "ITEMS", "VARIABLE @24 variable:A.P.LOCAL.ITEMS"},
		{"P", "INNER", "VARIABLE @25 variable:A.P.LOCAL.INNER"},
		{"P", "TOTAL", "PROTOTYPE @27"},
		{"P", "Q", "VARIABLE @28 variable:A.P.Q"},
		{"P", "BOTH", "PROTOTYPE @18"},
		{"P", "P", "PROCEDURE @22 procedure:A.P"},
	} {
		want := tt[2]
		if want != "-" {
			want = "A.rpgle " + want
		}
		if got := find(tt[0], tt[1]); got != want {
			t.Errorf("%s in %q: got %q, want %q", tt[1], tt[0], got, want)
		}
	}
}

// The example of the task: ORDER, A, C, D, B, E.
func TestOrderOfIncludedFiles(t *testing.T) {
	sources := []Source{
		source("order.rpgle", "/copy a.rpgleinc\n/copy b.rpgleinc\ndcl-s own ind;"),
		source("a.rpgleinc", "/copy c.rpgleinc\n/copy d.rpgleinc\ndcl-s own ind; dcl-s a ind; dcl-s ab ind; dcl-ds ds; ae ind; end-ds;"),
		source("b.rpgleinc", "/copy e.rpgleinc\n/copy c.rpgleinc\n/copy order.rpgle\ndcl-s b ind; dcl-s ab ind; dcl-s db ind; dcl-s be ind; dcl-s cb ind;"),
		source("c.rpgleinc", "dcl-s c ind; dcl-s cd ind; dcl-s cb ind; dcl-s a ind;"),
		source("d.rpgleinc", "dcl-pr d end-pr; dcl-pr db end-pr; dcl-s cd ind;"),
		source("e.rpgleinc", "dcl-s e ind; dcl-s be ind; dcl-s ae ind; dcl-ds full qualified; none ind; end-ds;"),
		source("f.rpgleinc", "dcl-s f ind;\n/copy a.rpgleinc"), // nobody includes it
	}
	find := lookupIn(t, sources...)
	for range 2 { // the second time, the answers are known
		for name, want := range map[string]string{
			"OWN": "order", "A": "a", "AB": "a", "B": "b", "C": "c", "CD": "c", "CB": "c", "D": "d", "DB": "d", "E": "e", "BE": "b", "AE": "a", "F": "-", "NONE": "-", "UNKNOWN": "-",
		} {
			if got, _, _ := strings.Cut(find("", name), "."); got != want {
				t.Errorf("%s: got %s, want %s", name, got, want)
			}
		}
	}
	// Another file of the cycle has another order.
	sources[0], sources[2] = sources[2], sources[0]
	find = lookupIn(t, sources...)
	for name, want := range map[string]string{"BE": "b", "AE": "e", "A": "c", "OWN": "order", "D": "d", "F": "-"} {
		if got, _, _ := strings.Cut(find("", name), "."); got != want {
			t.Errorf("%s from b: got %s, want %s", name, got, want)
		}
	}
}

// A file that is still to be searched is searched earlier if another file
// includes it as well.
func TestFileThatIsIncludedTwice(t *testing.T) {
	find := lookupIn(t, source("order.rpgle", "/copy a.rpgleinc\n/copy b.rpgleinc\n/copy c.rpgleinc"), source("a.rpgleinc", "/copy c.rpgleinc"),
		source("b.rpgleinc", "dcl-s x ind;"), source("c.rpgleinc", "dcl-s x ind;"))
	if got, want := find("", "X"), "c.rpgleinc VARIABLE @2 variable:@c.rpgleinc:X"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestFileAfterOneThatIsIncludedTwice(t *testing.T) {
	find := lookupIn(t, source("order.rpgle", "/copy a.rpgleinc\n/copy b.rpgleinc\n/copy c.rpgleinc"), source("a.rpgleinc", "/copy b.rpgleinc"),
		source("b.rpgleinc", ""), source("c.rpgleinc", "dcl-s x ind;"))
	if got, want := find("", "X"), "c.rpgleinc VARIABLE @2 variable:@c.rpgleinc:X"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// The search starts with the file. If a copybook includes it again, the
// directives of the file are not followed a second time.
func TestFileThatItsCopybookIncludes(t *testing.T) {
	find := lookupIn(t, source("order.rpgle", "/copy a.rpgleinc\n/copy b.rpgleinc\ndcl-proc p;\n  /copy a.rpgleinc\nend-proc;"), source("a.rpgleinc", "/copy order.rpgle\n/copy c.rpgleinc"),
		source("b.rpgleinc", "dcl-s x ind;"), source("c.rpgleinc", "dcl-s x ind;"))
	if got, want := find("", "X"), "c.rpgleinc VARIABLE @2 variable:@c.rpgleinc:X"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// The directive of the procedure leads to the file only through the copybook.
	if got, want := find("P", "X"), "b.rpgleinc VARIABLE @2 variable:@b.rpgleinc:X"; got != want {
		t.Errorf("in the procedure: got %s, want %s", got, want)
	}
}

// Three files include each other. X is declared twice, so its meaning depends on
// the file where the search starts, but that of Y does not.
func TestNamesInCircle(t *testing.T) {
	texts := map[string]string{
		"a": "/copy b.rpgleinc\n/copy c.rpgleinc\n/copy d.rpgleinc\n/copy e.rpgleinc", // c is reached earlier, through b
		"b": "/copy c.rpgleinc",
		"c": "/copy a.rpgleinc",
		"d": "dcl-s x ind;",
		"e": "dcl-s x ind; dcl-s y ind; dcl-s z ind;\n/copy a.rpgleinc",
		"f": "dcl-s z ind;",

		"file":       "/copy f.rpgleinc\n/copy c.rpgleinc", // z does not come from the circle
		"procedure":  "dcl-proc p;\n/copy e.rpgleinc\nend-proc;\n/copy a.rpgleinc",
		"procedures": "dcl-proc p;\n/copy f.rpgleinc\n/copy b.rpgleinc\nend-proc;\ndcl-proc q;\nend-proc;\n/copy e.rpgleinc",
	}
	for _, tt := range []struct{ file, procedure, want string }{
		{"a", "", "d e e"}, {"b", "", "d e e"}, {"c", "", "d e e"}, {"d", "", "d - -"}, {"e", "", "e e e"},
		{"file", "", "d e f"}, {"procedure", "", "d e e"}, {"procedure", "P", "e e e"}, {"procedures", "", "e e e"}, {"procedures", "P", "d e f"}, {"procedures", "Q", "e e e"},
	} {
		sources := []Source{source(tt.file+".rpgleinc", texts[tt.file])}
		for _, name := range slices.Sorted(maps.Keys(texts)) {
			if name != tt.file {
				sources = append(sources, source(name+".rpgleinc", texts[name]))
			}
		}
		find := lookupIn(t, sources...)
		for range 2 {
			var got []string
			for _, name := range []string{"X", "Y", "Z"} {
				file, _, _ := strings.Cut(find(tt.procedure, name), ".")
				got = append(got, file)
			}
			if got := strings.Join(got, " "); got != tt.want {
				t.Errorf("%s in %s: got %s, want %s", tt.procedure, tt.file, got, tt.want)
			}
		}
	}
}

// The search knows its names in advance. Others would only make the tables
// larger.
func TestNamesOfLookup(t *testing.T) {
	_, e := builtEntities(t, []Source{source("a.rpgle", "/copy b.rpgleinc"), source("b.rpgleinc", "dcl-s x ind; dcl-s y ind; dcl-ds z; w ind; end-ds;")})
	l := newLookup(e.symbols, map[string]bool{"X": true, "W": true, "NONE": true})
	if got := slices.Sorted(maps.Keys(l.names)); !slices.Equal(got, []string{"W", "X"}) || len(l.nearest.lists) != 2 {
		t.Errorf("got %q with %d lists of files", got, len(l.nearest.lists))
	}
}

// A search in a circle can take long, so its answer is kept for the scope.
func TestWalkKeepsAnswers(t *testing.T) {
	_, e := builtEntities(t, []Source{source("a.rpgleinc", "/copy b.rpgleinc"), source("b.rpgleinc", "/copy a.rpgleinc")})
	table := e.symbols
	at := table.scopes[0][0]
	var w walk
	if got := w.nearest(table.scopes, at, 5, []int{1}); got != 1 {
		t.Fatalf("got file %d, want 1", got)
	}
	// Without the answer, the walk would not find a file in an empty list.
	if got := w.nearest(table.scopes, at, 5, nil); got != 1 {
		t.Errorf("got file %d at the second time, want 1", got)
	}
}

// Some files declare the name, but cannot be reached. It does not matter
// whether there are more of them than of the included files.
func TestNamesInManyFiles(t *testing.T) {
	sources := []Source{source("order.rpgle", "/copy a.rpgleinc"), source("a.rpgleinc", "/copy b.rpgleinc\n/copy c.rpgleinc"), source("b.rpgleinc", ""), source("c.rpgleinc", "dcl-s x ind;")}
	for i := range 6 {
		if got := lookupIn(t, sources...)("", "X"); got != "c.rpgleinc VARIABLE @2 variable:@c.rpgleinc:X" {
			t.Errorf("with %d other files: got %s", i, got)
		}
		sources = append(sources, source(string(rune('d'+i))+".rpgleinc", "dcl-s x ind; dcl-s y ind;"))
	}
	if got := lookupIn(t, sources...)("", "Y"); got != "-" {
		t.Errorf("got %s", got)
	}
}

func TestLookupInFilesWithoutResult(t *testing.T) {
	find := lookupIn(t, source("order.rpgle", "/copy a.rpgle\n/copy b.rpgleinc\n/copy c.rpgleinc"), failed("a.rpgle"), skipped("b.rpgleinc"), source("c.rpgleinc", "dcl-s x ind;"))
	if got, want := find("", "X"), "c.rpgleinc VARIABLE @2 variable:@c.rpgleinc:X"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Fields of structures must not change what a scope declares.
func TestFieldsAreOnlyAnotherIndex(t *testing.T) {
	e := build(t, source("A.rpgle", "dcl-ds a; x ind; end-ds; dcl-ds b; x ind; end-ds; dcl-s x ind;"))
	file := e.symbols.scopeOf(0, model.Reference{})
	if x := file.fields["X"]; len(e.Diagnostics) != 0 || len(file.names) != 3 || len(file.fields) != 1 || x.id != "variable:A.A.X" || x != file.names["A"].entity.inside.names["X"].entity {
		t.Errorf("got %v and %v", file.names, file.fields)
	}
}
