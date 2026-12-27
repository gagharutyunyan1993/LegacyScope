package resolver

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// project resolves a project with all its steps and checks what must be true
// for any project.
func project(t testing.TB, sources ...Source) *ResolvedProject {
	t.Helper()
	before := toJSON(t, sources)
	p, err := Resolve(sources, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	checkProject(t, p)
	checkMerge(t, p, sources)
	if again, err := Resolve(sources, DefaultConfig()); err != nil || !reflect.DeepEqual(p, again) {
		t.Fatalf("the second result is different: %v\n%s\n%s", err, toJSON(t, p), toJSON(t, again))
	}
	reversed := slices.Clone(sources)
	slices.Reverse(reversed)
	for _, order := range [][]Source{reversed, shuffled(sources)} {
		if other, err := Resolve(order, DefaultConfig()); err != nil || !reflect.DeepEqual(p, other) {
			t.Fatalf("the order of the files changes the result: %v\n%s\n%s", err, toJSON(t, p), toJSON(t, other))
		}
	}
	if toJSON(t, sources) != before {
		t.Fatal("the input was changed")
	}
	return p
}

// checkProject looks for contradictions in a result.
func checkProject(t testing.TB, p *ResolvedProject) {
	t.Helper()
	fail := func(what string, value any) {
		t.Helper()
		t.Fatalf("%s: %s", what, toJSON(t, value))
	}
	if p.Files == nil || p.Programs == nil || p.Procedures == nil || p.Variables == nil || p.Tables == nil || p.Columns == nil || p.Dependencies == nil || p.Diagnostics == nil {
		fail("a list is nil", p)
	}

	kinds := map[string]string{}
	last := ""
	inOrder := func(id string) {
		t.Helper()
		kind, _, _ := strings.Cut(id, ":")
		if lastKind, _, _ := strings.Cut(last, ":"); kind == lastKind && id <= last {
			fail("wrong order", []string{last, id})
		}
		last = id
	}
	add := func(id, kind string) {
		t.Helper()
		if id == "" || kinds[id] != "" {
			fail("wrong or repeated identifier", id)
		}
		kinds[id] = kind
		inOrder(id)
	}
	paths, copybooks, statuses := map[string]string{}, map[string]bool{}, map[string]model.SourceStatus{}
	for _, f := range p.Files {
		add(f.ID, "file")
		paths[f.Path], statuses[f.ID] = f.ID, f.Status
		copybooks[f.ID] = f.Role != nil && *f.Role == model.SourceRoleCopybook
	}
	isPlace := func(l model.SourceLocation) bool {
		return paths[l.File] != "" && 0 < l.StartLine && l.StartLine <= l.EndLine
	}
	for _, x := range p.Programs {
		add(x.ID, "program")
		if x.External != (x.FileID == nil) || x.FileID != nil && kinds[*x.FileID] != "file" {
			fail("wrong program", x)
		}
	}
	isUnit := func(id string) bool { return kinds[id] == "program" || copybooks[id] }
	for _, x := range p.Procedures {
		add(x.ID, "procedure")
		if x.External != (x.OwnerID == nil) || x.External != (x.Location == nil) || x.OwnerID != nil && (!isUnit(*x.OwnerID) || !isPlace(*x.Location)) || x.External && x.ExternalName != nil || x.ExternalName != nil && strings.TrimSpace(*x.ExternalName) == "" {
			fail("wrong procedure", x)
		}
	}
	for _, x := range p.Variables {
		add(x.ID, "variable")
	}
	for _, x := range p.Variables {
		if kind := kinds[x.OwnerID]; !isUnit(x.OwnerID) && kind != "procedure" && kind != "variable" || !isPlace(x.Location) {
			fail("wrong variable", x)
		}
	}
	for _, x := range p.Tables {
		add(x.ID, "table")
	}
	for _, x := range p.Columns {
		add(x.ID, "column")
		if kinds[x.TableID] != "table" {
			fail("wrong column", x)
		}
	}

	targets := map[model.DependencyType][]string{
		model.DependencyCalls: {"program", "procedure"}, model.DependencyIncludes: {"file"}, model.DependencyDeletes: {"table"},
		model.DependencyReads: {"table", "column"}, model.DependencyWrites: {"table", "column"}, model.DependencyUpdates: {"table", "column"}, model.DependencyReferences: {"table", "column"},
	}
	seen := map[model.Dependency]bool{}
	for i, d := range p.Dependencies {
		if d.ID != fmt.Sprintf("dep:%d", i+1) || i > 0 && !isSorted(keyOfDependency(p.Dependencies[i-1]), keyOfDependency(d)) {
			fail("wrong order", p.Dependencies[max(0, i-1):i+1])
		}
		if kind := kinds[d.Source]; !isUnit(d.Source) && kind != "procedure" || !slices.Contains(targets[d.Type], kinds[d.Target]) || !isPlace(d.Evidence) ||
			d.AllColumns && kinds[d.Target] != "table" || d.Resolution != model.ResolutionExact && d.Resolution != model.ResolutionAmbiguous {
			fail("wrong dependency", d)
		}
		d.ID, d.Resolution, d.AllColumns = "", "", false
		if seen[d] {
			fail("repeated dependency", d)
		}
		seen[d] = true
	}
	problems, isPartial := map[string]bool{}, map[string]bool{}
	for i, d := range p.Diagnostics {
		if d.ID != fmt.Sprintf("diag:%d", i+1) || i > 0 && !isSorted(keyOfDiagnostic(p.Diagnostics[i-1]), keyOfDiagnostic(d)) {
			fail("wrong order", p.Diagnostics[max(0, i-1):i+1])
		}
		switch d.Code {
		case "SYNTAX_ERROR", "UNSUPPORTED_SYNTAX", "UNSUPPORTED_SQL", "UNSUPPORTED_NATIVE_IO":
			isPartial[d.FileID] = true
		}
		severity, mayHide, _ := model.DiagnosticMetadata(d.Code)
		if statuses[d.FileID] == "" || d.Severity != severity || d.MayHideDependencies != mayHide || d.Message == "" || d.Location != nil && (!isPlace(*d.Location) || paths[d.Location.File] != d.FileID) {
			fail("wrong diagnostic", d)
		}
		d.ID = ""
		if key := toJSON(t, d); problems[key] {
			fail("repeated diagnostic", d)
		} else {
			problems[key] = true
		}
	}
	for _, f := range p.Files {
		if f.Status != model.SourceStatusSkipped && f.Status != model.SourceStatusFailed && (f.Status == model.SourceStatusPartial) != isPartial[f.ID] {
			fail("wrong status", f)
		}
	}
}

// isSorted compares keys part by part. All parts are texts.
func isSorted(a, b []string) bool { return slices.Compare(a, b) < 0 }

func keyOfLocation(l model.SourceLocation) []string {
	return []string{l.File, fmt.Sprintf("%09d", l.StartLine), fmt.Sprintf("%09d", l.EndLine)}
}

func keyOfDependency(d model.Dependency) []string {
	return append([]string{d.Source, string(d.Type), d.Target}, keyOfLocation(d.Evidence)...)
}

func keyOfDiagnostic(d model.Diagnostic) []string {
	lines := []string{"", ""}
	if d.Location != nil {
		lines = keyOfLocation(*d.Location)[1:]
	}
	return []string{d.FileID, lines[0], lines[1], string(d.Code), d.Message}
}

// checkMerge checks that a result has everything that the steps found, and
// nothing else.
func checkMerge(t testing.TB, p *ResolvedProject, sources []Source) {
	t.Helper()
	files, entities := builtEntities(t, sources)
	calls, database := ResolveCalls(files, entities, DefaultConfig()), ResolveDatabase(files, entities)
	got, want := map[string]bool{}, map[string]bool{}
	note := func(set map[string]bool, value any) { set[toJSON(t, value)] = true }

	names := map[string]string{}
	for _, e := range calls.Exports {
		names[e.ProcedureID] = e.ExternalName
	}
	for _, x := range slices.Concat(entities.Programs, calls.Programs) {
		note(want, x)
	}
	for _, x := range slices.Concat(entities.Procedures, calls.Procedures) {
		if name, ok := names[x.ID]; ok {
			x.ExternalName = &name
		}
		note(want, x)
	}
	for _, x := range entities.Variables {
		note(want, x)
	}
	for _, x := range database.Tables {
		note(want, x)
	}
	for _, x := range database.Columns {
		note(want, x)
	}
	for _, x := range slices.Concat(entities.Includes, calls.Dependencies, database.Dependencies) {
		note(want, x)
	}
	for _, x := range slices.Concat(files.Diagnostics, entities.Diagnostics, calls.Diagnostics, database.Diagnostics) {
		note(want, x)
	}

	for _, x := range p.Programs {
		note(got, x)
	}
	for _, x := range p.Procedures {
		note(got, x)
	}
	for _, x := range p.Variables {
		note(got, x)
	}
	for _, x := range p.Tables {
		note(got, x)
	}
	for _, x := range p.Columns {
		note(got, x)
	}
	for _, x := range p.Dependencies {
		x.ID = ""
		note(got, x)
	}
	for _, x := range p.Diagnostics {
		x.ID = ""
		note(got, x)
	}
	if !reflect.DeepEqual(got, want) || len(p.Files) != len(sources) {
		t.Fatalf("got\n%v\nwant\n%v", got, want)
	}
}

// describeProject returns one line for each file, dependency and diagnostic.
func describeProject(p *ResolvedProject) string {
	var lines []string
	for _, f := range p.Files {
		lines = append(lines, describeFile(f))
	}
	for _, d := range p.Dependencies {
		lines = append(lines, fmt.Sprintf("%s:%d %s %s %s %s", d.Evidence.File, d.Evidence.StartLine, d.Source, d.Type, d.Target, d.Resolution))
	}
	for _, d := range p.Diagnostics {
		lines = append(lines, fmt.Sprintf("%s %s", describePlace(d.FileID, d.Location), d.Code))
	}
	return strings.Join(lines, "\n")
}

func TestResolveEmptyProject(t *testing.T) {
	want := `{"Files":[],"Programs":[],"Procedures":[],"Variables":[],"Tables":[],"Columns":[],"Dependencies":[],"Diagnostics":[]}`
	if got := toJSON(t, project(t)); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestProjectWithoutParsedFiles(t *testing.T) {
	for name, tt := range map[string]struct {
		sources []Source
		code    model.DiagnosticCode
	}{
		"skipped": {[]Source{skipped("B.cbl"), skipped("a.sql")}, model.DiagnosticUnsupportedLanguage},
		"failed":  {[]Source{failed("B.rpgle"), failed("a.rpgleinc")}, model.DiagnosticInvalidEncoding},
		"limited": {[]Source{limited("B.rpgle"), limited("a.rpgle")}, model.DiagnosticUnsupportedFormat},
	} {
		p := project(t, tt.sources...)
		if len(p.Files) != 2 || len(p.Diagnostics) != 2 || p.Diagnostics[0].Code != tt.code || p.Diagnostics[1].Code != tt.code || len(p.Programs)+len(p.Procedures)+len(p.Variables)+len(p.Tables)+len(p.Columns)+len(p.Dependencies) > 0 {
			t.Errorf("%s: got %s", name, toJSON(t, p))
		}
	}
}

func TestErrorsOfResolve(t *testing.T) {
	invalid := source("B.rpgle", "dcl-s x ind;")
	invalid.Unit.Declarations[0].Owner = 5
	other := source("C.rpgle", "")
	other.Unit.Path = "D.rpgle"
	valid := source("A.rpgle", "dcl-s x ind;")
	for name, sources := range map[string][]Source{
		"unit": {valid, invalid}, "path": {valid, valid}, "unit of another file": {valid, other},
	} {
		if p, err := Resolve(sources, DefaultConfig()); err == nil || p != nil {
			t.Errorf("%s: got %v and the error %v", name, p, err)
		}
	}
}

// Two calls of one unknown program are two dependencies on one entity.
func TestExternalEntitiesOfProject(t *testing.T) {
	p := project(t, a("dcl-pr pay extpgm('PAYMENT') end-pr;\ndcl-pr tax extproc('calcTax') end-pr;\npay();\npay();\ntax();\ntax();")...)
	want := []model.Program{{ID: "program:A", Name: "A", FileID: new("file:A.rpgle")}, {ID: "program:PAYMENT", Name: "PAYMENT", External: true}}
	if !reflect.DeepEqual(p.Programs, want) || !reflect.DeepEqual(p.Procedures, []model.Procedure{{ID: "procedure:calcTax", Name: "calcTax", External: true}}) {
		t.Errorf("got %s and %s", toJSON(t, p.Programs), toJSON(t, p.Procedures))
	}
	var lines []int
	for _, d := range p.Dependencies {
		lines = append(lines, d.Evidence.StartLine)
	}
	slices.Sort(lines)
	if !slices.Equal(lines, []int{4, 5, 6, 7}) {
		t.Errorf("got %s", toJSON(t, p.Dependencies))
	}
}

func TestExternalNamesOfProject(t *testing.T) {
	const export = " export; dcl-pi *n extproc(%s) end-pi; end-proc;\n"
	p := project(t, a("dcl-c theName 'calcTax';\ndcl-c noName ' ';\ndcl-s other char(5);\n"+
		"dcl-proc p1"+fmt.Sprintf(export, "theName")+"dcl-proc p2"+fmt.Sprintf(export, "noName")+"dcl-proc p3"+fmt.Sprintf(export, "other")+"dcl-proc p4"+fmt.Sprintf(export, "'Own'")+"dcl-proc p5; end-proc;\ndcl-proc p6 export; end-proc;",
		source("b.rpgleinc", "dcl-c theName 'Other';\ndcl-proc p1"+fmt.Sprintf(export, "theName")))...)
	got := map[string]string{}
	for _, x := range p.Procedures {
		got[x.ID] = "-"
		if x.ExternalName != nil {
			got[x.ID] = *x.ExternalName
		}
	}
	want := map[string]string{"procedure:A.P1": "calcTax", "procedure:A.P2": "-", "procedure:A.P3": "-", "procedure:A.P4": "Own", "procedure:A.P5": "-", "procedure:A.P6": "P6", "procedure:@b.rpgleinc:P1": "Other"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// Changes of a result must not reach the sources.
func TestProjectIsCopied(t *testing.T) {
	order := source("A.rpgle", "dcl-ds r extname('L/T') end-ds;\ndcl-s = ;\n/copy none.rpgle\ndcl-proc p export; end-proc;").found(model.DiagnosticSyntaxError)
	order.File.SHA256 = new("00")
	sources := []Source{order, skipped("b.cbl").at(3)}
	before := toJSON(t, sources)
	p := project(t, sources...)
	for i := range p.Files {
		if f := &p.Files[i]; f.SHA256 != nil {
			*f.SHA256 = "changed"
		}
	}
	for _, d := range p.Diagnostics {
		if d.Location != nil {
			d.Location.StartLine = 99
		}
	}
	*p.Tables[0].Schema, *p.Procedures[0].ExternalName, p.Procedures[0].Location.EndLine = "changed", "changed", 99
	if toJSON(t, sources) != before {
		t.Error("the input was changed")
	}
}

// at sets the line of the first diagnostic that was found before parsing.
func (s Source) at(line int) Source {
	s.Diagnostics[0].Location = &model.SourceLocation{File: s.File.Path, StartLine: line, EndLine: line}
	return s
}
