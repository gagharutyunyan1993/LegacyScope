package correctness

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// metrics count how well the dependencies of a report fit the expected ones.
type metrics struct {
	TP, FP, FN     int
	WrongExact     int // EXACT, although several targets fit or the dependency does not exist
	WrongAmbiguous int // AMBIGUOUS, although only one target fits
	WrongColumns   int // the right dependency with the wrong allColumns
	SilentMiss     int // FN without a warning at its place
	HiddenMiss     int // FN in a report that promises to be complete
	WrongOwner     int // FN and FP that differ only in the source
	Repeated       int // additional copies of a dependency with the same place
	WrongEvidence  int // FN and FP that differ only in the place
}

func (m *metrics) add(other metrics) {
	m.TP += other.TP
	m.FP += other.FP
	m.FN += other.FN
	m.WrongExact += other.WrongExact
	m.WrongAmbiguous += other.WrongAmbiguous
	m.WrongColumns += other.WrongColumns
	m.SilentMiss += other.SilentMiss
	m.HiddenMiss += other.HiddenMiss
	m.Repeated += other.Repeated
	m.WrongOwner += other.WrongOwner
	m.WrongEvidence += other.WrongEvidence
}

// ratio returns a percentage, or N/A if there is nothing to divide by. Only a
// perfect result is shown as 100 %.
func ratio(part, whole int) string {
	if whole == 0 {
		return "N/A"
	}
	return fmt.Sprintf("%d.%02d %%", part*100/whole, part*10000/whole%100)
}

func (m metrics) precision() string { return ratio(m.TP, m.TP+m.FP) }
func (m metrics) recall() string    { return ratio(m.TP, m.TP+m.FN) }

// f1 is 2PR/(P+R), which is the same as 2TP/(2TP+FP+FN). Without precision or
// recall there is no F1 either.
func (m metrics) f1() string {
	if m.TP+m.FP == 0 || m.TP+m.FN == 0 || m.TP == 0 {
		return "N/A"
	}
	return ratio(2*m.TP, 2*m.TP+m.FP+m.FN)
}

// comparison is the difference between two lists of dependencies.
type comparison struct {
	byKind      map[string]*metrics
	differences []string
}

// key is what makes a dependency unique in a report.
func (d dependency) key() dependency {
	d.ambiguous, d.allColumns = false, false
	return d
}

// compareDependencies compares by source, type, target and evidence. The order
// of the lists does not matter. The
// resolution and allColumns are properties of a dependency that was found.
// The function isWarned says whether there is a warning at a place.
func compareDependencies(want, got []dependency, isWarned func(place string) bool, promisesComplete bool) comparison {
	c := comparison{byKind: map[string]*metrics{}}
	of := func(kind string) *metrics {
		if c.byKind[kind] == nil {
			c.byKind[kind] = &metrics{}
		}
		return c.byKind[kind]
	}
	// A place depends on a target only once, so further copies are errors. All
	// of them are compared: none may hide another one.
	copies := map[dependency][]dependency{}
	for _, g := range got {
		copies[g.key()] = append(copies[g.key()], g)
	}
	for key, same := range copies {
		for range same[1:] {
			of(key.kind).Repeated++
			c.differences = append(c.differences, "repeated dependency: "+key.String())
		}
	}
	isExact := func(d dependency) bool { return !d.ambiguous }
	isAmbiguous := func(d dependency) bool { return d.ambiguous }
	expected := map[dependency]bool{}
	var missing, extra []dependency
	for _, w := range want {
		expected[w.key()] = true
		found := copies[w.key()]
		if len(found) == 0 {
			missing = append(missing, w)
			continue
		}
		m := of(w.kind)
		m.TP++
		if w.ambiguous && slices.ContainsFunc(found, isExact) {
			m.WrongExact++
		}
		if !w.ambiguous && slices.ContainsFunc(found, isAmbiguous) {
			m.WrongAmbiguous++
		}
		if slices.ContainsFunc(found, func(g dependency) bool { return g.allColumns != w.allColumns }) {
			m.WrongColumns++
		}
		for _, g := range found {
			if g != w {
				c.differences = append(c.differences, "changed dependency: "+g.String())
			}
		}
	}
	for key, found := range copies {
		if expected[key] {
			continue
		}
		extra = append(extra, key)
		m := of(key.kind)
		m.FP++
		if slices.ContainsFunc(found, isExact) {
			m.WrongExact++
		}
		// The first one by its text, whatever the order of the report is.
		g := slices.MinFunc(found, func(a, b dependency) int { return strings.Compare(a.String(), b.String()) })
		c.differences = append(c.differences, "extra dependency: "+g.String())
	}
	for _, w := range missing {
		m := of(w.kind)
		m.FN++
		if !isWarned(w.evidence) {
			m.SilentMiss++
		}
		if promisesComplete {
			m.HiddenMiss++
		}
		same := func(change func(*dependency)) bool {
			return slices.ContainsFunc(extra, func(g dependency) bool {
				a, b := w.key(), g.key()
				change(&a)
				change(&b)
				return a == b
			})
		}
		if same(func(d *dependency) { d.source = "" }) {
			m.WrongOwner++
		}
		if same(func(d *dependency) { d.evidence = "" }) {
			m.WrongEvidence++
		}
		c.differences = append(c.differences, "missing dependency: "+w.String())
	}
	slices.Sort(c.differences)
	return c
}

// compareLists counts equal entries. An entry can occur several times.
func compareLists[T comparable](want, got []T) (equal int, missing, extra []T) {
	left := map[T]int{}
	for _, g := range got {
		left[g]++
	}
	for _, w := range want {
		if left[w] > 0 {
			left[w]--
			equal++
		} else {
			missing = append(missing, w)
		}
	}
	for _, g := range got {
		if left[g] > 0 {
			left[g]--
			extra = append(extra, g)
		}
	}
	return equal, missing, extra
}

func TestRatio(t *testing.T) {
	for _, tt := range []struct {
		m                     metrics
		precision, recall, f1 string
	}{
		{metrics{}, "N/A", "N/A", "N/A"},
		{metrics{TP: 5}, "100.00 %", "100.00 %", "100.00 %"},
		{metrics{TP: 3, FP: 1, FN: 2}, "75.00 %", "60.00 %", "66.66 %"},
		{metrics{FP: 1}, "0.00 %", "N/A", "N/A"},
		{metrics{FN: 1}, "N/A", "0.00 %", "N/A"},
		{metrics{FP: 1, FN: 1}, "0.00 %", "0.00 %", "N/A"},
		{metrics{TP: 99999, FP: 1}, "99.99 %", "100.00 %", "99.99 %"},
	} {
		if p, r, f := tt.m.precision(), tt.m.recall(), tt.m.f1(); p != tt.precision || r != tt.recall || f != tt.f1 {
			t.Errorf("%+v: got %s, %s, %s", tt.m, p, r, f)
		}
	}
}

func TestCompareDependencies(t *testing.T) {
	d := dependency{source: "program:A", kind: "READS", target: "table:T", evidence: "A.rpgle:3"}
	with := func(change func(*dependency)) dependency {
		other := d
		change(&other)
		return other
	}
	ambiguous := with(func(d *dependency) { d.ambiguous = true })
	for _, tt := range []struct {
		name             string
		want, got        []dependency
		warned, complete bool
		metrics          metrics
		difference       string // start of the first one
	}{
		{"equal", []dependency{d}, []dependency{d}, false, true, metrics{TP: 1}, ""},
		{"missing without a warning", []dependency{d}, nil, false, true, metrics{FN: 1, SilentMiss: 1, HiddenMiss: 1}, "missing dependency: program:A"},
		{"missing with a warning elsewhere", []dependency{d}, nil, false, false, metrics{FN: 1, SilentMiss: 1}, "missing"},
		{"missing with a warning", []dependency{d}, nil, true, false, metrics{FN: 1}, "missing"},
		{"extra", nil, []dependency{d}, false, true, metrics{FP: 1, WrongExact: 1}, "extra"},
		{"extra and ambiguous", nil, []dependency{ambiguous}, false, true, metrics{FP: 1}, "extra"},
		{"exact instead of ambiguous", []dependency{ambiguous}, []dependency{d}, false, true, metrics{TP: 1, WrongExact: 1}, "changed"},
		{"ambiguous instead of exact", []dependency{d}, []dependency{ambiguous}, false, true, metrics{TP: 1, WrongAmbiguous: 1}, "changed"},
		{"all columns", []dependency{d}, []dependency{with(func(d *dependency) { d.allColumns = true })}, false, true, metrics{TP: 1, WrongColumns: 1}, "changed"},
		{"owner", []dependency{d}, []dependency{with(func(d *dependency) { d.source = "program:B" })}, true, false, metrics{FP: 1, FN: 1, WrongExact: 1, WrongOwner: 1}, "extra"},
		{"evidence", []dependency{d}, []dependency{with(func(d *dependency) { d.evidence = "A.rpgle:4" })}, true, false, metrics{FP: 1, FN: 1, WrongExact: 1, WrongEvidence: 1}, "extra"},
		{"target", []dependency{d}, []dependency{with(func(d *dependency) { d.target = "table:U" })}, true, false, metrics{FP: 1, FN: 1, WrongExact: 1}, "extra"},
	} {
		c := compareDependencies(tt.want, tt.got, func(string) bool { return tt.warned }, tt.complete)
		if len(c.byKind) != 1 || *c.byKind["READS"] != tt.metrics {
			t.Errorf("%s: got %+v", tt.name, c.byKind["READS"])
		}
		if (tt.difference == "") != (len(c.differences) == 0) || tt.difference != "" && !strings.HasPrefix(c.differences[0], tt.difference) {
			t.Errorf("%s: got the differences %q", tt.name, c.differences)
		}
	}
}

func TestCompareLists(t *testing.T) {
	equal, missing, extra := compareLists([]string{"a", "a", "b"}, []string{"a", "c", "b", "c"})
	if equal != 2 || !slices.Equal(missing, []string{"a"}) || !slices.Equal(extra, []string{"c", "c"}) {
		t.Errorf("got %d, %q, %q", equal, missing, extra)
	}
}

// TestRepeatedDependencies compares in every order, because no copy may hide
// another one.
func TestRepeatedDependencies(t *testing.T) {
	d := dependency{source: "program:A", kind: "READS", target: "table:T", evidence: "A.rpgle:3"}
	ambiguous, allColumns, below, other := d, d, d, d
	ambiguous.ambiguous = true
	allColumns.allColumns = true
	below.evidence = "A.rpgle:4"
	other.source = "procedure:A.P"
	for _, tt := range []struct {
		name        string
		want, got   []dependency
		metrics     metrics
		differences int
	}{
		{"equal", []dependency{d}, []dependency{d, d}, metrics{TP: 1, Repeated: 1}, 1},
		{"three times", []dependency{d}, []dependency{d, d, d}, metrics{TP: 1, Repeated: 2}, 2},
		{"another resolution", []dependency{d}, []dependency{d, ambiguous}, metrics{TP: 1, Repeated: 1, WrongAmbiguous: 1}, 2},
		{"exact instead of ambiguous", []dependency{ambiguous}, []dependency{ambiguous, d}, metrics{TP: 1, Repeated: 1, WrongExact: 1}, 2},
		{"other columns", []dependency{d}, []dependency{d, allColumns}, metrics{TP: 1, Repeated: 1, WrongColumns: 1}, 2},
		{"repeated and not expected", nil, []dependency{ambiguous, d}, metrics{FP: 1, Repeated: 1, WrongExact: 1}, 2},
		{"other lines", []dependency{d, below}, []dependency{d, below}, metrics{TP: 2}, 0},
		{"other owners", []dependency{d, other}, []dependency{d, other}, metrics{TP: 2}, 0},
	} {
		var first []string
		for _, got := range [][]dependency{tt.got, slices.Concat(tt.got[1:], tt.got[:1])} {
			c := compareDependencies(tt.want, got, func(string) bool { return false }, true)
			slices.Sort(c.differences)
			if len(c.byKind) != 1 || *c.byKind["READS"] != tt.metrics || len(c.differences) != tt.differences {
				t.Errorf("%s: got %+v and %q", tt.name, c.byKind["READS"], c.differences)
			}
			if first != nil && !slices.Equal(first, c.differences) {
				t.Errorf("%s: the order changes %q to %q", tt.name, first, c.differences)
			}
			first = c.differences
		}
	}
}
