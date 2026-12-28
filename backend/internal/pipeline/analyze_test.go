package pipeline

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/parser"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/report"
	"legacyscope/internal/resolver"
	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// write returns the report of a result.
func write(t testing.TB, result *model.AnalysisResult) string {
	t.Helper()
	var b bytes.Buffer
	noError(t, report.Write(&b, result))
	return b.String()
}

func analyzeFiles(t testing.TB, files map[string]string, options Options) *model.AnalysisResult {
	t.Helper()
	result, err := Analyze(writeProject(t, files), options)
	noError(t, err)
	return result
}

// states returns the status of each file, and the codes of all diagnostics.
func states(result *model.AnalysisResult) (files, codes []string) {
	for _, f := range result.Files {
		files = append(files, f.Path+" "+string(f.Status))
	}
	for _, d := range result.Diagnostics {
		codes = append(codes, string(d.Code))
	}
	return files, codes
}

func TestAnalyze(t *testing.T) {
	const caller = "**FREE\ndcl-pr pay extpgm('PAYMENT');\nend-pr;\npay();\nexec sql update ORDERS set STATUS = 'X';\n"
	for name, tt := range map[string]struct {
		files        map[string]string
		states       []string
		codes        []string
		dependencies int
	}{
		"empty project":              {nil, nil, nil, 0},
		"only unknown files":         {map[string]string{"README.md": "x", "a.txt": valid}, nil, nil, 0},
		"only unsupported languages": {map[string]string{"a.cbl": "x", "b.pf": "x"}, []string{"a.cbl SKIPPED", "b.pf SKIPPED"}, []string{"UNSUPPORTED_LANGUAGE", "UNSUPPORTED_LANGUAGE"}, 0},
		"valid RPGLE":                {map[string]string{"ORDER.rpgle": caller, "PAYMENT.rpgle": valid}, []string{"ORDER.rpgle PARSED", "PAYMENT.rpgle PARSED"}, nil, 3},
		"mixed project":              {map[string]string{"ORDER.sqlrpgle": caller, "PAYMENT.cbl": "x", "b.rpgle": "**FREE\ndcl-s x char(1;\n", "c.txt": ""}, []string{"ORDER.sqlrpgle PARSED", "PAYMENT.cbl SKIPPED", "b.rpgle PARTIAL"}, []string{"UNKNOWN_PROGRAM", "UNSUPPORTED_LANGUAGE", "SYNTAX_ERROR"}, 3},
		"encoding":                   {map[string]string{"a.rpgle": "\xff", "b.rpgle": valid}, []string{"a.rpgle FAILED", "b.rpgle PARSED"}, []string{"INVALID_ENCODING"}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			result := analyzeFiles(t, tt.files, Options{})
			files, codes := states(result)
			if !slices.Equal(files, tt.states) || !slices.Equal(codes, tt.codes) || len(result.Dependencies) != tt.dependencies || result.Impact != nil {
				t.Errorf("got %q with %q and %d dependencies", files, codes, len(result.Dependencies))
			}
			for i, d := range result.Diagnostics {
				if d.ID != model.DiagnosticID(i+1) {
					t.Errorf("got the diagnostic %+v", d)
				}
			}
			if text := write(t, result); strings.Contains(text, "null,\n  \"programs\"") || strings.Contains(text, `s": null`) {
				t.Errorf("a list is null: %s", text)
			}
		})
	}
}

func TestVersionsAndName(t *testing.T) {
	files := map[string]string{"a.rpgle": valid}
	result := analyzeFiles(t, files, Options{})
	if result.SchemaVersion != version.Schema || result.AnalyzerVersion != version.Application || result.Project.Name != nil {
		t.Errorf("got %q, %q and the name %v", result.SchemaVersion, result.AnalyzerVersion, result.Project.Name)
	}
	result = analyzeFiles(t, files, Options{AnalyzerVersion: " 1.2 ", ProjectName: new(" Заказ ")})
	if result.SchemaVersion != version.Schema || result.AnalyzerVersion != " 1.2 " || result.Project.Name == nil || *result.Project.Name != " Заказ " {
		t.Errorf("got %q, %q and the name %v", result.SchemaVersion, result.AnalyzerVersion, result.Project.Name)
	}
}

// Problems with single files, which cannot be produced in the same way on all
// systems without help: the parser removes a file.
func TestUnreadableFileAndPanic(t *testing.T) {
	root := writeProject(t, map[string]string{"a.rpgle": valid, "b.rpgle": valid, "c.rpgle": valid, "d.rpgle": valid})
	languages := languages()
	languages[0].Parse = func(file model.SourceFile, text string) model.ParsedUnit {
		switch file.Path {
		case "a.rpgle":
			noError(t, os.Remove(filepath.Join(root, "b.rpgle")))
		case "c.rpgle":
			panic(errSecret)
		}
		return rpgle.Parse(file, text)
	}
	var notices []string
	result, err := analyze(root, Options{OnNotice: func(n Notice) { notices = append(notices, n.Path+" "+string(n.Code)) }}, languages)
	noError(t, err)
	files, codes := states(result)
	if want := []string{"a.rpgle PARSED", "b.rpgle FAILED", "c.rpgle FAILED", "d.rpgle PARSED"}; !slices.Equal(files, want) {
		t.Errorf("got %q, want %q", files, want)
	}
	if want := []string{"UNREADABLE_FILE", "PARSER_FAILURE"}; !slices.Equal(codes, want) {
		t.Errorf("got %q, want %q", codes, want)
	}
	if want := []string{"b.rpgle UNREADABLE_FILE", "c.rpgle PARSER_FAILURE"}; !slices.Equal(notices, want) {
		t.Errorf("got %q, want %q", notices, want)
	}
}

func TestFatalErrors(t *testing.T) {
	root := writeProject(t, map[string]string{"a.rpgle": valid})
	check := func(name string, result *model.AnalysisResult, err error, want string) {
		t.Helper()
		if result != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: got %v, %v, want %s", name, result, err, want)
		}
	}
	never := func(Notice) { t.Error("there was a notice") }
	for name, tt := range invalidInputs {
		tt.options.OnNotice = never
		result, err := Analyze(tt.root, tt.options)
		check(name, result, err, "invalid input: "+tt.want)
	}

	result, err := Analyze(filepath.Join(root, "missing"), Options{OnNotice: never})
	check("missing", result, err, "cannot read the project: cannot open the project directory: ")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the reason is lost: %v", err)
	}
	result, err = Analyze(filepath.Join(root, "a.rpgle"), Options{})
	check("file", result, err, "cannot read the project: ")

	result, err = analyze(root, Options{}, append(languages(), parser.Registration{Language: "rpgle", Extensions: []string{".x"}}))
	check("registry", result, err, "cannot register the languages: language rpgle is registered twice")

	wrong := languages()
	wrong[0].Parse = func(file model.SourceFile, text string) model.ParsedUnit {
		return model.ParsedUnit{Path: "other.rpgle"}
	}
	result, err = analyze(root, Options{}, wrong)
	check("resolver", result, err, `cannot resolve the references: file "a.rpgle" has the result of "other.rpgle"`)

	// The resolver never returns this.
	result, err = finish(&resolver.ResolvedProject{Programs: []model.Program{{ID: "program:A"}, {ID: "program:A"}}}, Options{})
	check("graph", result, err, `cannot build the dependency graph: the identifier "program:A" is used by two entities`)
}

// The invalid input is found before the project is opened.
func TestInputIsCheckedFirst(t *testing.T) {
	for name, tt := range invalidInputs {
		if tt.root != "." {
			continue
		}
		if _, err := analyze(filepath.Join(tempdir.New(t), "missing"), tt.options, nil); err == nil || errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

var mixed = map[string]string{
	"src/ORDER.sqlrpgle":  "**FREE\n/copy src/common.rpgleinc\ndcl-pr pay extpgm('PAYMENT');\nend-pr;\npay();\nexec sql select NAME into :x from S.CUSTOMERS where ID = 1;\n",
	"src/common.rpgleinc": "**FREE\ndcl-s x char(1);\n", "PAYMENT.rpgle": valid, "bad.rpgle": "\xff", "old.cbl": "x", "broken.rpgle": "**FREE\ndcl-s x char(1;\n",
}

func TestCallbackHasNoInfluence(t *testing.T) {
	root := writeProject(t, mixed)
	calls := 0
	with, err := Analyze(root, Options{OnNotice: func(Notice) { calls++ }})
	noError(t, err)
	without, err := Analyze(root, Options{})
	noError(t, err)
	if calls != 1 || !reflect.DeepEqual(with, without) || strings.Contains(write(t, with), "UTF-8 text\"") {
		t.Errorf("%d calls, got %+v with and %+v without a callback", calls, with, without)
	}
}

func TestPanicOfTheCallbackLeavesAnalyze(t *testing.T) {
	root := writeProject(t, mixed)
	func() {
		defer func() {
			if got := recover(); got != "mistake" {
				t.Errorf("got the panic %v", got)
			}
		}()
		_, _ = Analyze(root, Options{OnNotice: func(Notice) { panic("mistake") }})
	}()
}

func TestResultIsIndependent(t *testing.T) {
	root := writeProject(t, mixed)
	name, target := "demo", "program:PAYMENT"
	options := Options{ProjectName: &name, Target: &target}
	first, err := Analyze(root, options)
	noError(t, err)
	want := write(t, first)
	name, target = "changed", "program:ORDER"
	if got := write(t, first); got != want {
		t.Error("a change of the options changed the result")
	}
	name, target = "demo", "program:PAYMENT"

	// Change everything in one result, also behind pointers.
	second, err := Analyze(root, options)
	noError(t, err)
	spoil(reflect.ValueOf(second).Elem())
	if got := write(t, first); got != want {
		t.Error("a change of one result changed another one")
	}
	if name != "demo" || target != "program:PAYMENT" {
		t.Errorf("a change of the result changed the options: %q, %q", name, target)
	}
	for range 20 {
		again, err := Analyze(root, options)
		noError(t, err)
		if got := write(t, again); got != want {
			t.Fatalf("got another result:\n%s", got)
		}
	}
	noError(t, os.RemoveAll(root))
	if got := write(t, first); got != want {
		t.Error("the result needs the project")
	}
}

// spoil changes all values that belong to a result.
func spoil(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			spoil(v.Elem())
		}
	case reflect.Slice:
		for i := range v.Len() {
			spoil(v.Index(i))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			spoil(v.Field(i))
		}
	case reflect.String:
		v.SetString("spoiled")
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Int:
		v.SetInt(-1)
	}
}

func TestImpact(t *testing.T) {
	root := writeProject(t, map[string]string{
		"ORDER.sqlrpgle":   "**FREE\n/copy common.rpgleinc\ndcl-pr total extproc('TOTAL');\nend-pr;\ndcl-pr pay extpgm('PAYMENT');\nend-pr;\npay();\ntotal();\nexec sql select NAME into :x from CUSTOMERS where ID = 1;\n",
		"REPORT.sqlrpgle":  "**FREE\ndcl-pr order extpgm('ORDER');\nend-pr;\norder();\nexec sql delete from LOG;\nexec sql select * into :y from CUSTOMERS;\n",
		"TOTALS.rpgle":     "**FREE\nctl-opt nomain;\ndcl-proc total export;\nend-proc;\n",
		"common.rpgleinc":  "**FREE\ndcl-s x char(1);\ndcl-s y char(1);\n",
		"PAYMENT.rpgle":    valid,
		"unrelated.txt":    "x",
		"dir/UNUSED.rpgle": valid,
		"unused.rpgleinc":  "**FREE\n",
	})
	for target, want := range map[string]string{
		"program:PAYMENT":            "program:ORDER 1, program:REPORT 2",
		"procedure:TOTALS.TOTAL":     "program:TOTALS 0, program:ORDER 1, program:REPORT 2",
		"table:LOG":                  "program:REPORT 1",
		"column:CUSTOMERS.NAME":      "program:ORDER 1, program:REPORT 1",
		"file:common.rpgleinc":       "program:ORDER 1, program:REPORT 2",
		"column:CUSTOMERS.NOT_THERE": "program:REPORT 1",
		"program:UNUSED":             "",
		"file:unused.rpgleinc":       "",
	} {
		result, err := Analyze(root, Options{Target: &target})
		if err != nil {
			t.Errorf("%s: %v", target, err)
			continue
		}
		var got []string
		for _, item := range result.Impact.Items {
			got = append(got, fmt.Sprintf("%s %d", item.EntityID, item.Distance))
		}
		if strings.Join(got, ", ") != want || result.Impact.Target != target || result.Impact.Items == nil || !result.Impact.Complete {
			t.Errorf("%s: got %q, %+v, want %s", target, got, result.Impact, want)
		}
		// Everything else is the same as without a target.
		result.Impact = nil
		without, err := Analyze(root, Options{})
		noError(t, err)
		if !reflect.DeepEqual(result, without) {
			t.Errorf("%s: the target changed the rest of the result", target)
		}
	}
	for target, reason := range map[string]string{
		"program:MISSING":      "does not exist",
		"column:LOG.NOT_THERE": "does not exist",
		"variable:PAYMENT.X":   "is a variable",
		"file:PAYMENT.rpgle":   "is the source of a program",
		"file:unrelated.txt":   "does not exist",
		"program:payment":      "does not exist",
		" program:PAYMENT":     "does not exist",
	} {
		result, err := Analyze(root, Options{Target: &target})
		if result != nil || err == nil || !strings.HasPrefix(err.Error(), "cannot analyze the impact: the target ") || !strings.Contains(err.Error(), reason) {
			t.Errorf("%s: got %v, %v, want %s", target, result, err, reason)
		}
	}
}

// ISSUE-062: the table has the name of the structure, and all columns count.
func TestExternalStructures(t *testing.T) {
	files := map[string]string{"APP.rpgle": "**FREE\ndcl-ds CUSTINFO ext;\nend-ds;\n\ndcl-ds rates ext extname('TAXRATES') end-ds;\n\ndcl-ds defaults ext inz(*extdft)\n  extname('DEFAULTS') qualified end-ds;\n\n*inlr = *on;\n"}
	result := analyzeFiles(t, files, Options{Target: new("column:CUSTINFO.UNKNOWN")})
	var got []string
	for _, d := range result.Dependencies {
		got = append(got, fmt.Sprintf("%s %s %s %s %v %d-%d", d.Source, d.Type, d.Target, d.Resolution, d.AllColumns, d.Evidence.StartLine, d.Evidence.EndLine))
	}
	if want := []string{
		"program:APP REFERENCES table:CUSTINFO EXACT true 2-2", "program:APP REFERENCES table:DEFAULTS EXACT true 7-8", "program:APP REFERENCES table:TAXRATES EXACT true 5-5",
	}; !slices.Equal(got, want) || len(result.Diagnostics) != 0 {
		t.Errorf("got %q and %+v", got, result.Diagnostics)
	}
	if i := result.Impact; !i.Complete || len(i.Items) != 1 || i.Items[0].EntityID != "program:APP" || i.Items[0].Distance != 1 {
		t.Errorf("got the impact %+v", i)
	}
}

// ISSUE-063: subfields with a predefined word are known, but have no type.
func TestPredefinedSubfields(t *testing.T) {
	for name, tt := range map[string]struct {
		text      string
		subfields []string
	}{
		"program status": {"**FREE\ndcl-ds programInfo psds;\n  programName *proc;\n  statusCode  *status;\n  routineName *routine;\n  parmCount   *parms;\nend-ds;\n\n*inlr = *on;\n",
			[]string{"PROGRAMNAME", "STATUSCODE", "ROUTINENAME", "PARMCOUNT"}},
		"file information": {"**FREE\ndcl-f ORDERDSP workstn infds(fileInfo);\n\ndcl-ds fileInfo qualified;\n  fileName   *file;\n  statusCode *status;\n  lastOp     *opcode;\n  routine    *routine;\n  recordName *record;\n  screenSize *size;\n  inputFlag  *inp;\n  outputFlag *out;\n  nlsMode    *mode;\nend-ds;\n\n*inlr = *on;\n",
			[]string{"FILENAME", "STATUSCODE", "LASTOP", "ROUTINE", "RECORDNAME", "SCREENSIZE", "INPUTFLAG", "OUTPUTFLAG", "NLSMODE"}},
	} {
		result := analyzeFiles(t, map[string]string{"APP.rpgle": tt.text}, Options{})
		if files, codes := states(result); !slices.Equal(files, []string{"APP.rpgle PARSED"}) || len(codes) != 0 || len(result.Dependencies) != 0 || len(result.Variables) != 1+len(tt.subfields) {
			t.Errorf("%s: got %q, %q and %+v", name, files, codes, result.Variables)
			continue
		}
		slices.SortFunc(result.Variables, func(a, b model.Variable) int { return a.Location.StartLine - b.Location.StartLine })
		structure := result.Variables[0]
		for i, v := range result.Variables {
			if v.DataType != nil || v.Location.StartLine != structure.Location.StartLine+i || v.Location.EndLine != v.Location.StartLine ||
				i == 0 && v.Kind != model.VariableKindDataStructure || i > 0 && (v.Kind != model.VariableKindSubfield || v.Name != tt.subfields[i-1] || v.OwnerID != structure.ID) {
				t.Errorf("%s: got %+v", name, v)
			}
		}
	}
}

// ISSUE-064, ISSUE-065 and ISSUE-070: a program or procedure that is passed on
// can be called by something else. This makes the impact incomplete, but no
// call is assumed.
func TestIndirectCalls(t *testing.T) {
	const generator = "**FREE\ndcl-ds row qualified;\n  id int(10);\nend-ds;\n\ndata-gen row\n  %%data('orders.json' : 'doc=file')\n  %s;\n\n*inlr = *on;\n"
	const empty = "**FREE\n*inlr = *on;\n"
	type files = map[string]string
	for name, tt := range map[string]struct {
		files        files
		target       string
		place        string   // of the only diagnostic
		dependencies []string // without the calls that only seem to be there
		items        int
	}{
		"generator":              {files{"APP.rpgle": fmt.Sprintf(generator, "%gen('JSONGEN')"), "JSONGEN.rpgle": empty}, "program:JSONGEN", "APP.rpgle:6-8", nil, 0},
		"generator in a library": {files{"APP.rpgle": fmt.Sprintf(generator, "%gen('LIB/JSONGEN')"), "JSONGEN.rpgle": empty}, "program:JSONGEN", "APP.rpgle:6-8", nil, 0},
		"generator with options": {files{"APP.rpgle": fmt.Sprintf(generator, "%GEN('JSONGEN' : 'sep=,')"), "JSONGEN.rpgle": empty}, "program:JSONGEN", "APP.rpgle:6-8", nil, 0},
		"argument": {files{"APP.rpgle": "**FREE\ndcl-pr sortRows extpgm('SORTROWS');\n  compare pointer(*proc) const;\nend-pr;\nsortRows(%paddr(compareRows));\ndcl-proc compareRows;\nend-proc;\n", "SORTROWS.rpgle": empty},
			"program:SORTROWS", "APP.rpgle:5-5", []string{"program:APP CALLS program:SORTROWS"}, 1},
		"address in a copybook": {files{"APP.rpgle": "**FREE\n/copy handlers.rpgleinc\ndcl-proc foo;\nend-proc;\n", "handlers.rpgleinc": "**FREE\ndcl-s ptr pointer(*proc) inz(%paddr(foo));\n"},
			"procedure:APP.FOO", "handlers.rpgleinc:2-2", []string{"program:APP INCLUDES file:handlers.rpgleinc"}, 1},
		"display file": {files{"APP.rpgle": "**FREE\ndcl-f DSP workstn handler('WEB');\n", "WEB.rpgle": empty}, "program:WEB", "APP.rpgle:2-2", nil, 0},
	} {
		result := analyzeFiles(t, tt.files, Options{Target: &tt.target})
		var got []string
		for _, d := range result.Dependencies {
			got = append(got, fmt.Sprintf("%s %s %s", d.Source, d.Type, d.Target))
		}
		if !slices.Equal(got, tt.dependencies) {
			t.Errorf("%s: got %q", name, got)
		}
		if len(result.Diagnostics) != 1 {
			t.Errorf("%s: got %+v", name, result.Diagnostics)
			continue
		}
		d := result.Diagnostics[0]
		if place := fmt.Sprintf("%s:%d-%d", d.Location.File, d.Location.StartLine, d.Location.EndLine); d.Code != model.DiagnosticUnsupportedSyntax || d.Severity != model.SeverityWarning || !d.MayHideDependencies || place != tt.place {
			t.Errorf("%s: got %+v", name, d)
		}
		for _, file := range result.Files {
			if isPartial := file.Path == d.Location.File; isPartial != (file.Status == model.SourceStatusPartial) {
				t.Errorf("%s: got the status %s of %s", name, file.Status, file.Path)
			}
		}
		if i := result.Impact; i.Complete || len(i.Items) != tt.items {
			t.Errorf("%s: got the impact %+v", name, i)
		}
	}
}

// Missing knowledge about the project makes the impact incomplete.
func TestIncompleteImpact(t *testing.T) {
	result := analyzeFiles(t, mixed, Options{Target: new("program:PAYMENT")})
	if result.Impact == nil || result.Impact.Complete || len(result.Impact.Items) != 1 {
		t.Errorf("got %+v", result.Impact)
	}
}
