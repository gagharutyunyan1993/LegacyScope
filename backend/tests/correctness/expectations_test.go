package correctness

import (
	"bytes"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

const expectationFile = "expected.txt"

// categories are the directories in testdata with their smallest numbers of
// scenarios.
var categories = map[string]int{
	"01-calls":        15,
	"02-procedures":   15,
	"03-copybooks":    15,
	"04-native-files": 15,
	"05-sql":          25,
	"06-dynamic":      10,
	"07-recovery":     15,
	"08-business":     10,
}

// scenario is a small project with everything that a correct analysis finds
// in it. The format of the file is described in docs/correctness-audit.md.
type scenario struct {
	name         string // category/name
	purpose      string
	sources      string // how sure it is that the sources are correct
	basis        []string
	dependencies []dependency
	diagnostics  []diagnostic // for supported code
	unsupported  []diagnostic // for code that LegacyScope does not support
	impacts      []impact
	known        []known
}

// dependency has no number, because it follows from the order in the report.
type dependency struct {
	source, kind, target string
	evidence             string // file:line or file:first-last
	ambiguous            bool
	allColumns           bool
}

func (d dependency) String() string {
	text := strings.Join([]string{d.source, d.kind, d.target, d.evidence}, " | ")
	if d.ambiguous {
		text += " | AMBIGUOUS"
	}
	if d.allColumns {
		text += " | ALL_COLUMNS"
	}
	return text
}

type diagnostic struct {
	code  string
	place string // file:line, file:first-last, or only the file
}

func (d diagnostic) String() string { return d.code + " | " + d.place }

type impact struct {
	target   string
	complete bool
	items    []item
}

type item struct {
	distance int
	entity   string
}

func (i item) String() string { return fmt.Sprintf("%d | %s", i.distance, i.entity) }

// known is a defect or a limitation of LegacyScope that the scenario shows.
// The differences must be exactly those that the test finds.
type known struct {
	issue, reason string
	differences   []string
}

func (s *scenario) category() string { return path.Dir(s.name) }
func (s *scenario) directory() string {
	return filepath.Join("testdata", filepath.FromSlash(s.name))
}

func completeness(isComplete bool) string {
	if isComplete {
		return "complete"
	}
	return "incomplete"
}

// readScenarios returns all scenarios in the order of their names.
func readScenarios(t testing.TB) []*scenario {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "*", "*", expectationFile))
	if err != nil {
		t.Fatal(err)
	}
	var all []*scenario
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		name, err := filepath.Rel("testdata", filepath.Dir(file))
		if err != nil {
			t.Fatal(err)
		}
		s, err := parseScenario(filepath.ToSlash(name), string(text))
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, s)
	}
	return all
}

// parseScenario reads a file with expectations. Everything unusual is an
// error, so that no expectation can get lost.
func parseScenario(name, text string) (*scenario, error) {
	s := &scenario{name: name}
	section := ""
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		fail := func(reason string) (*scenario, error) {
			return nil, fmt.Errorf("%s, line %d: %s: %q", name, i+1, reason, line)
		}
		if line == "" {
			section = ""
			continue
		}
		if key, value, ok := strings.Cut(line, ":"); ok && section == "" {
			value = strings.TrimSpace(value)
			section = key
			first, second, _ := strings.Cut(value, " | ")
			switch key {
			case "purpose":
				s.purpose, section = value, ""
			case "sources":
				s.sources, section = value, ""
			case "basis":
				s.basis, section = append(s.basis, value), ""
			case "dependencies", "diagnostics", "unsupported":
				if value != "" {
					return fail("text after the heading")
				}
			case "impact":
				if second != "complete" && second != "incomplete" {
					return fail("neither complete nor incomplete")
				}
				s.impacts = append(s.impacts, impact{target: first, complete: second == "complete"})
			case "known":
				if second == "" {
					return fail("no reason")
				}
				s.known = append(s.known, known{issue: first, reason: second})
			default:
				return fail("unknown heading")
			}
			continue
		}
		fields := strings.Split(line, " | ")
		switch section {
		case "dependencies":
			if len(fields) < 4 {
				return fail("not a dependency")
			}
			d := dependency{source: fields[0], kind: fields[1], target: fields[2], evidence: fields[3]}
			for _, field := range fields[4:] {
				switch {
				case field == "AMBIGUOUS" && !d.ambiguous:
					d.ambiguous = true
				case field == "ALL_COLUMNS" && !d.allColumns:
					d.allColumns = true
				default:
					return fail("not a dependency")
				}
			}
			s.dependencies = append(s.dependencies, d)
		case "diagnostics", "unsupported":
			if len(fields) != 2 {
				return fail("not a diagnostic")
			}
			d := diagnostic{fields[0], fields[1]}
			if section == "diagnostics" {
				s.diagnostics = append(s.diagnostics, d)
			} else {
				s.unsupported = append(s.unsupported, d)
			}
		case "impact":
			distance, err := strconv.Atoi(fields[0])
			if err != nil || len(fields) != 2 {
				return fail("not an item")
			}
			last := &s.impacts[len(s.impacts)-1]
			last.items = append(last.items, item{distance, fields[1]})
		case "known":
			last := &s.known[len(s.known)-1]
			last.differences = append(last.differences, line)
		default:
			return fail("no heading")
		}
	}
	return s, nil
}

var (
	placePattern = regexp.MustCompile(`^(.+?)(?::(\d+)(?:-(\d+))?)?$`)
	basisPattern = regexp.MustCompile(`^(https://www\.ibm\.com/|docs/)\S+( .+)?$`)
	issuePattern = regexp.MustCompile(`^ISSUE-\d{3}$`)
)

// TestCorpus checks the scenarios themselves: that there are enough of them,
// that each one says where its expectations come from, and that all places are
// in its files. It does not run the analysis.
func TestCorpus(t *testing.T) {
	scenarios := readScenarios(t)
	perCategory, kinds, levels := map[string]int{}, map[string]int{}, map[string]int{}
	business, businessTargets := map[string]bool{}, 0
	contents := map[string]string{}
	for _, s := range scenarios {
		perCategory[s.category()]++
		if s.purpose == "" || len(s.basis) == 0 || len(s.impacts) == 0 {
			t.Errorf("%s: the purpose, the basis or a target is missing", s.name)
		}
		levels[s.sources]++
		isDocumented := false
		for _, basis := range s.basis {
			if !basisPattern.MatchString(basis) {
				t.Errorf("%s: got the basis %q", s.name, basis)
			}
			if file, ok := strings.CutPrefix(basis, "docs/"); ok {
				file, _, _ = strings.Cut(file, " ")
				file, _, _ = strings.Cut(file, "#")
				if _, err := os.Stat(filepath.Join("..", "..", "..", "docs", file)); err != nil {
					t.Errorf("%s: %v", s.name, err)
				}
			} else {
				isDocumented = true
			}
		}
		if s.sources == "DOCUMENTATION_VERIFIED" && !isDocumented {
			t.Errorf("%s: there is no link to the documentation of IBM", s.name)
		}
		checkPlaces(t, s)

		seen, all := map[string]bool{}, ""
		for _, d := range s.dependencies {
			kinds[d.kind]++
			key := strings.Join([]string{d.source, d.kind, d.target, d.evidence}, " | ")
			if seen[key] {
				t.Errorf("%s: %s is expected twice", s.name, key)
			}
			seen[key] = true
			all += key + "\n"
		}
		for _, k := range s.known {
			if !issuePattern.MatchString(k.issue) || len(k.differences) == 0 {
				t.Errorf("%s: got the known defect %+v", s.name, k)
			}
		}
		if s.category() == "08-business" {
			if len(s.impacts) < 3 {
				t.Errorf("%s: got %d targets", s.name, len(s.impacts))
			}
			project, _, _ := strings.Cut(path.Base(s.name), "-")
			business[project] = true
			businessTargets += len(s.impacts)
		}
		if other, ok := contents[projectText(t, s)]; ok {
			t.Errorf("%s has the same sources as %s", s.name, other)
		}
		contents[projectText(t, s)] = s.name
	}

	if !slices.Equal(slices.Sorted(maps.Keys(perCategory)), slices.Sorted(maps.Keys(categories))) {
		t.Errorf("got the categories %v", perCategory)
	}
	for category, least := range categories {
		if perCategory[category] < least {
			t.Errorf("%s: got %d scenarios, want %d", category, perCategory[category], least)
		}
	}
	for _, kind := range []model.DependencyType{model.DependencyCalls, model.DependencyReads, model.DependencyWrites, model.DependencyUpdates, model.DependencyDeletes, model.DependencyReferences, model.DependencyIncludes} {
		if kinds[string(kind)] == 0 {
			t.Errorf("there is no dependency %s", kind)
		}
	}
	for level := range levels {
		if !slices.Contains([]string{"COMPILER_VERIFIED", "DOCUMENTATION_VERIFIED", "SYNTHETIC", "INTENTIONALLY_INVALID"}, level) {
			t.Errorf("got the level %q", level)
		}
	}
	if len(scenarios) < 120 || len(business) < 10 || businessTargets < 30 {
		t.Errorf("got %d scenarios, %d business projects and %d targets in them", len(scenarios), len(business), businessTargets)
	}
	t.Logf("%d scenarios: %v; sources: %v; %d business projects with %d targets", len(scenarios), perCategory, levels, len(business), businessTargets)
}

// checkPlaces makes sure that every expected place is in a file of the scenario.
func checkPlaces(t *testing.T, s *scenario) {
	t.Helper()
	places := []string{}
	for _, d := range s.dependencies {
		places = append(places, d.evidence)
	}
	for _, d := range slices.Concat(s.diagnostics, s.unsupported) {
		if _, _, ok := model.DiagnosticMetadata(model.DiagnosticCode(d.code)); !ok {
			t.Errorf("%s: got the code %q", s.name, d.code)
		}
		places = append(places, d.place)
	}
	for _, place := range places {
		m := placePattern.FindStringSubmatch(place)
		text, err := os.ReadFile(filepath.Join(s.directory(), filepath.FromSlash(m[1])))
		if err != nil {
			t.Errorf("%s: %v", s.name, err)
			continue
		}
		first, _ := strconv.Atoi(m[2])
		last, _ := strconv.Atoi(m[3])
		lines := strings.Split(string(text), "\n")
		if max(first, last) >= len(lines) || last != 0 && last <= first || m[2] != "" && strings.TrimSpace(lines[first-1]) == "" {
			t.Errorf("%s: %s is no place in the file", s.name, place)
		}
	}
}

// projectText returns the paths and contents of all sources of a scenario.
func projectText(t *testing.T, s *scenario) string {
	t.Helper()
	var all bytes.Buffer
	root := os.DirFS(s.directory())
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || name == expectationFile {
			return err
		}
		text, err := fs.ReadFile(root, name)
		fmt.Fprintf(&all, "%s\n%s\n", name, text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

func TestParseScenario(t *testing.T) {
	const valid = "purpose: A: b\nsources: SYNTHETIC\nbasis: docs/a.md\n\ndependencies:\na | CALLS | b | f:1 | AMBIGUOUS | ALL_COLUMNS\n\nimpact: b | complete\n1 | a\n\nknown: ISSUE-001 | Reason\nmissing item: x\n"
	s, err := parseScenario("x/y", valid)
	if err != nil || s.purpose != "A: b" || len(s.dependencies) != 1 || s.dependencies[0].String() != "a | CALLS | b | f:1 | AMBIGUOUS | ALL_COLUMNS" || !s.impacts[0].complete || s.impacts[0].items[0] != (item{1, "a"}) || s.known[0].differences[0] != "missing item: x" {
		t.Errorf("got %+v, %v", s, err)
	}
	for _, text := range []string{
		"purpos: x", "a | b", "dependencies: x", "dependencies:\na | CALLS | b", "dependencies:\na | CALLS | b | f:1 | EXACT",
		"diagnostics:\nX", "impact: x", "impact: x | complete\nx | y", "known: ISSUE-001",
	} {
		if s, err := parseScenario("x/y", text); err == nil {
			t.Errorf("%q: got %+v", text, s)
		}
	}
}
