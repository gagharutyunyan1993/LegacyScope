package model

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	dataModelDoc = "../../../docs/data-model.md"
	orderDemoDir = "../../tests/fixtures/expected/11-order-demo"
)

func toJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every field must be present even if it has no value, and false and 0 must
// be written like any other value.
func TestReportModelsWithoutValues(t *testing.T) {
	tests := []struct {
		value any
		want  string
	}{
		{Project{}, `{"name":null}`},
		{SourceFile{}, `{"id":"","path":"","language":"","role":null,"status":"","sha256":null}`},
		{SourceLocation{}, `{"file":"","startLine":0,"endLine":0}`},
		{Program{}, `{"id":"","name":"","external":false,"fileId":null}`},
		{Procedure{}, `{"id":"","name":"","external":false,"ownerId":null,"externalName":null,"location":null}`},
		{Variable{}, `{"id":"","name":"","kind":"","dataType":null,"ownerId":"","location":{"file":"","startLine":0,"endLine":0}}`},
		{DatabaseTable{}, `{"id":"","name":"","schema":null}`},
		{DatabaseColumn{}, `{"id":"","name":"","tableId":""}`},
		{Dependency{}, `{"id":"","source":"","target":"","type":"","resolution":"","allColumns":false,"evidence":{"file":"","startLine":0,"endLine":0}}`},
		{Diagnostic{}, `{"id":"","severity":"","code":"","message":"","mayHideDependencies":false,"fileId":"","location":null}`},
		{NewImpactItem("", nil), `{"entityId":"","distance":0,"path":[]}`},
		{NewImpactResult("", false, nil), `{"target":"","complete":false,"items":[]}`},
		{NewAnalysisResult("1.0", "0.1.0-dev"), `{"schemaVersion":"1.0","analyzerVersion":"0.1.0-dev","project":{"name":null},` +
			`"files":[],"programs":[],"procedures":[],"variables":[],"tables":[],"columns":[],"dependencies":[],"diagnostics":[],"impact":null}`},
	}
	for _, tt := range tests {
		t.Run(reflect.TypeOf(tt.value).Name(), func(t *testing.T) {
			if got := toJSON(t, tt.value); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestReportModelsWithValues(t *testing.T) {
	location := SourceLocation{File: "a.rpgle", StartLine: 2, EndLine: 5}
	const locationJSON = `{"file":"a.rpgle","startLine":2,"endLine":5}`
	tests := []struct {
		value any
		want  string
	}{
		{Project{Name: new("demo")}, `{"name":"demo"}`},
		// An empty string is a value and differs from null.
		{Project{Name: new("")}, `{"name":""}`},
		{SourceFile{ID: "file:a.rpgle", Path: "a.rpgle", Language: LanguageRPGLE, Role: new(SourceRoleCopybook), Status: SourceStatusPartial, SHA256: new("ab")},
			`{"id":"file:a.rpgle","path":"a.rpgle","language":"RPGLE","role":"COPYBOOK","status":"PARTIAL","sha256":"ab"}`},
		{Program{ID: "program:A", Name: "A", External: true, FileID: new("file:a.rpgle")},
			`{"id":"program:A","name":"A","external":true,"fileId":"file:a.rpgle"}`},
		{Procedure{ID: "procedure:A.B", Name: "B", OwnerID: new("program:A"), ExternalName: new("b"), Location: &location},
			`{"id":"procedure:A.B","name":"B","external":false,"ownerId":"program:A","externalName":"b","location":` + locationJSON + `}`},
		{Variable{ID: "variable:A.X", Name: "X", Kind: VariableKindParameter, DataType: new("int(10)"), OwnerID: "program:A", Location: location},
			`{"id":"variable:A.X","name":"X","kind":"PARAMETER","dataType":"int(10)","ownerId":"program:A","location":` + locationJSON + `}`},
		{DatabaseTable{ID: "table:S.T", Name: "T", Schema: new("S")}, `{"id":"table:S.T","name":"T","schema":"S"}`},
		{DatabaseColumn{ID: "column:S.T.C", Name: "C", TableID: "table:S.T"}, `{"id":"column:S.T.C","name":"C","tableId":"table:S.T"}`},
		{Dependency{ID: "dep:1", Source: "program:A", Target: "table:T", Type: DependencyReads, Resolution: ResolutionAmbiguous, AllColumns: true, Evidence: location},
			`{"id":"dep:1","source":"program:A","target":"table:T","type":"READS","resolution":"AMBIGUOUS","allColumns":true,"evidence":` + locationJSON + `}`},
		{Diagnostic{ID: "diag:1", Severity: SeverityInfo, Code: DiagnosticSyntaxError, Message: "m", MayHideDependencies: true, FileID: "file:a.rpgle", Location: &location},
			`{"id":"diag:1","severity":"INFO","code":"SYNTAX_ERROR","message":"m","mayHideDependencies":true,"fileId":"file:a.rpgle","location":` + locationJSON + `}`},
		{NewImpactResult("table:T", true, []ImpactItem{NewImpactItem("program:A", []string{"dep:1", "dep:2"})}),
			`{"target":"table:T","complete":true,"items":[{"entityId":"program:A","distance":2,"path":["dep:1","dep:2"]}]}`},
	}
	for _, tt := range tests {
		t.Run(reflect.TypeOf(tt.value).Name(), func(t *testing.T) {
			if got := toJSON(t, tt.value); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestGoldenReports(t *testing.T) {
	for _, name := range []string{"analyze.json", "impact.json"} {
		t.Run(name, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join(orderDemoDir, name))
			if err != nil {
				t.Fatal(err)
			}
			decoder := json.NewDecoder(bytes.NewReader(original))
			decoder.DisallowUnknownFields()
			var result AnalysisResult
			if err := decoder.Decode(&result); err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) == 0 || (result.Impact != nil) != (name == "impact.json") {
				t.Fatalf("report was not read as expected: %+v", result)
			}

			var want, got any
			if err := json.Unmarshal(original, &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(toJSON(t, result)), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("report changed after decoding and encoding\ngot  %v\nwant %v", got, want)
			}
		})
	}
}

var reportModels = []any{
	Project{}, SourceFile{}, SourceLocation{}, Program{}, Procedure{}, Variable{}, DatabaseTable{},
	DatabaseColumn{}, Dependency{}, Diagnostic{}, AnalysisResult{}, ImpactResult{}, ImpactItem{},
}

var intermediateModels = []any{ParsedUnit{}, Branch{}, Structure{}, Declaration{}, Reference{}, NameExpression{}}

// docTable returns the cells of the first table after marker in the data model
// document, without the header.
func docTable(t *testing.T, marker string) [][]string {
	t.Helper()
	doc, err := os.ReadFile(dataModelDoc)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(doc), "\n"+marker)
	if !found {
		t.Fatalf("%q not found in %s", marker, dataModelDoc)
	}
	if !strings.HasPrefix(marker, "|") {
		_, rest, _ = strings.Cut(rest, "\n| ")
	}
	var rows [][]string
	for _, line := range strings.Split(rest, "\n")[2:] { // skip the header and the separator
		if !strings.HasPrefix(line, "|") {
			break
		}
		var cells []string
		for _, cell := range strings.Split(strings.Trim(line, "|"), " | ") {
			cells = append(cells, strings.TrimSpace(cell))
		}
		rows = append(rows, cells)
	}
	if len(rows) == 0 {
		t.Fatalf("no table after %q", marker)
	}
	return rows
}

// goType describes a field type in the words of the data model document.
func goType(typ reflect.Type) (name string, required bool) {
	required = true
	if typ.Kind() == reflect.Pointer {
		typ, required = typ.Elem(), false
	}
	switch typ.Kind() {
	case reflect.String:
		if typ == reflect.TypeFor[string]() {
			return "string", required
		}
		return "enum", required
	case reflect.Bool:
		return "boolean", required
	case reflect.Int:
		return "integer", required
	case reflect.Slice:
		element, _ := goType(typ.Elem())
		return element + "[]", required
	}
	return typ.Name(), required
}

func TestReportModelsMatchDocument(t *testing.T) {
	for _, m := range reportModels {
		typ := reflect.TypeOf(m)
		t.Run(typ.Name(), func(t *testing.T) {
			marker := "### " + typ.Name() + "\n"
			if strings.HasPrefix(typ.Name(), "Impact") {
				marker = "| " + typ.Name() + " field |"
			}
			var want, got []string
			for _, row := range docTable(t, marker) {
				want = append(want, strings.Trim(row[0], "`")+" "+row[1]+" "+row[2])
			}
			for field := range typ.Fields() {
				name, required := goType(field.Type)
				yesNo := map[bool]string{true: "yes", false: "no"}[required]
				got = append(got, field.Tag.Get("json")+" "+name+" "+yesNo)
			}
			if !slices.Equal(got, want) {
				t.Errorf("fields differ from the document\ngot  %q\nwant %q", got, want)
			}
		})
	}
}

func TestIntermediateModelsMatchDocument(t *testing.T) {
	codeName := regexp.MustCompile("`(\\w+)`")
	for _, m := range intermediateModels {
		typ := reflect.TypeOf(m)
		t.Run(typ.Name(), func(t *testing.T) {
			var want, got []string
			for _, row := range docTable(t, "**"+typ.Name()) {
				for _, match := range codeName.FindAllStringSubmatch(row[0], -1) {
					want = append(want, match[1])
				}
			}
			for field := range typ.Fields() {
				got = append(got, strings.ToLower(field.Name[:1])+field.Name[1:])
				if field.Tag != "" {
					t.Errorf("%s has the tag %q, but this type is never written as JSON", field.Name, field.Tag)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("fields differ from the document\ngot  %q\nwant %q", got, want)
			}
		})
	}
}

func TestReportDoesNotContainIntermediateModels(t *testing.T) {
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		if typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice {
			visit(typ.Elem())
			return
		}
		if typ.Kind() != reflect.Struct || seen[typ] {
			return
		}
		seen[typ] = true
		for field := range typ.Fields() {
			visit(field.Type)
		}
	}
	visit(reflect.TypeFor[AnalysisResult]())

	if len(seen) != len(reportModels) {
		t.Errorf("the report contains %d types, want %d", len(seen), len(reportModels))
	}
	for _, m := range intermediateModels {
		if seen[reflect.TypeOf(m)] {
			t.Errorf("%T is part of the report", m)
		}
	}
}

func TestEnumValues(t *testing.T) {
	want := map[string][]string{
		"Language":       {"RPGLE", "RPG", "COBOL", "CL", "DDS", "SQL"},
		"SourceRole":     {"PROGRAM_SOURCE", "COPYBOOK"},
		"SourceStatus":   {"PARSED", "PARTIAL", "FAILED", "SKIPPED"},
		"VariableKind":   {"VARIABLE", "CONSTANT", "DATA_STRUCTURE", "SUBFIELD", "PARAMETER"},
		"DependencyType": {"CALLS", "READS", "WRITES", "UPDATES", "DELETES", "REFERENCES", "INCLUDES"},
		"Resolution":     {"EXACT", "AMBIGUOUS"},
		"Severity":       {"ERROR", "WARNING", "INFO"},
		"DiagnosticCode": {
			"UNREADABLE_FILE", "INVALID_ENCODING", "PARSER_FAILURE", "SYNTAX_ERROR", "UNSUPPORTED_LANGUAGE",
			"UNSUPPORTED_FORMAT", "UNSUPPORTED_SYNTAX", "UNSUPPORTED_SQL", "UNSUPPORTED_NATIVE_IO",
			"CONDITIONAL_COMPILATION", "DUPLICATE_DECLARATION", "CIRCULAR_INCLUDE", "UNRESOLVED_INCLUDE",
			"UNKNOWN_PROGRAM", "UNKNOWN_PROCEDURE", "UNKNOWN_SYMBOL", "DYNAMIC_CALL", "DYNAMIC_FILE",
			"DYNAMIC_SQL", "AMBIGUOUS_REFERENCE",
		},
		"DeclarationKind":    {"PROCEDURE", "PROTOTYPE", "VARIABLE", "FILE"},
		"Linkage":            {"PROGRAM", "PROCEDURE"},
		"TargetKind":         {"CALLABLE", "TABLE", "COLUMN", "FILE"},
		"Place":              {"CODE", "STRUCTURE", "QUALIFIED", "INTERFACE", "PROTOTYPE", "ENUMERATION"},
		"NameExpressionKind": {"LITERAL", "SYMBOL"},
	}
	got := declaredConstants(t)
	for name, values := range want {
		if !slices.Equal(got[name], values) {
			t.Errorf("%s = %q, want %q", name, got[name], values)
		}
	}
	for name := range got {
		if want[name] == nil {
			t.Errorf("unexpected enum %s", name)
		}
	}
}

// declaredConstants reads the typed string constants from the source files of
// this package, so that a constant missing from a test table is noticed.
func declaredConstants(t *testing.T) map[string][]string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	constants := map[string][]string{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range file.Decls {
			group, ok := declaration.(*ast.GenDecl)
			if !ok || group.Tok != token.CONST {
				continue
			}
			for _, spec := range group.Specs {
				constant := spec.(*ast.ValueSpec)
				typ, ok := constant.Type.(*ast.Ident)
				if !ok {
					continue
				}
				value, err := strconv.Unquote(constant.Values[0].(*ast.BasicLit).Value)
				if err != nil {
					t.Fatal(err)
				}
				constants[typ.Name] = append(constants[typ.Name], value)
			}
		}
	}
	return constants
}
