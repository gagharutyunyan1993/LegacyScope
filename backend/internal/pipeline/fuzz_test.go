package pipeline

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"legacyscope/internal/graph"
	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
	"legacyscope/internal/tempdir"
	"legacyscope/internal/version"
)

// FuzzCollectSources checks the rules of the table in the document
// analysis-pipeline.md for one file of any kind and content between two others.
func FuzzCollectSources(f *testing.F) {
	extensions := []string{".rpgle", ".SQLRPGLE", ".rpgleinc", ".rpg", ".cbl", ".clle", ".dspf", ".sql", ".txt", ""}
	for i, content := range []string{valid, "**FREE\nexec sql select a into :b from c;\n", "      /copy a\n     C\n", "x", "\xff", "a\x00b", "\ufeff**FREE\r\ndcl-s x char(1;\r", "** panic", "**FREE\n/copy a.rpgle\n// panic\n", ""} {
		f.Add([]byte(content), uint8(i%3))
		f.Add([]byte(content), uint8(i))
	}
	files := registry(f)
	unstable := testRegistry(f, func(file model.SourceFile, text string) model.ParsedUnit {
		unit := rpgle.Parse(file, text)
		if strings.Contains(text, "panic") {
			panic(text)
		}
		return unit
	})
	root := tempdir.New(f)
	noError(f, os.WriteFile(filepath.Join(root, "a.rpgle"), []byte(valid), 0o666))
	noError(f, os.WriteFile(filepath.Join(root, "z.rpgle"), []byte(valid), 0o666))
	f.Fuzz(func(t *testing.T, content []byte, kind uint8) {
		extension := extensions[int(kind)%len(extensions)]
		name := "m" + extension
		noError(t, os.WriteFile(filepath.Join(root, name), content, 0o666))
		defer func() { noError(t, os.Remove(filepath.Join(root, name))) }()

		registry, isParsed := files, int(kind)%len(extensions) < 3
		if kind >= 128 {
			registry, isParsed = unstable, extension == ".rpgle"
		}
		language, _ := registry.Lookup(name)
		sources, err := collectSources(root, registry, nil)
		noError(t, err)
		again, err := collectSources(root, registry, nil)
		noError(t, err)
		if !reflect.DeepEqual(sources, again) {
			t.Error("the result is different every time")
		}
		count := 3
		if language == "" {
			count = 2
		}
		if len(sources) != count || sources[0].File.Path != "a.rpgle" || sources[count-1].File.Path != "z.rpgle" || sources[0].Unit == nil || sources[count-1].Unit == nil {
			t.Fatalf("got %+v", sources)
		}
		if _, err := resolver.Resolve(sources, resolver.DefaultConfig()); err != nil {
			t.Errorf("the resolver does not accept the sources: %v", err)
		}
		if count == 2 {
			return
		}
		want := "PARSED"
		switch {
		case !isParsed:
			want = "SKIPPED UNSUPPORTED_LANGUAGE"
		case !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0:
			want = "FAILED INVALID_ENCODING"
		case kind >= 128 && bytes.Contains(content, []byte("panic")):
			want = "FAILED PARSER_FAILURE"
		}
		s := sources[1]
		got := string(s.File.Status)
		for _, d := range s.Diagnostics {
			got += " " + string(d.Code)
		}
		if got != want || (s.Unit != nil) != (want == "PARSED") {
			t.Errorf("got %s, want %s", got, want)
		}
		hash := sha256.Sum256(content)
		if (s.File.SHA256 != nil) != isParsed || isParsed && *s.File.SHA256 != hex.EncodeToString(hash[:]) {
			t.Errorf("wrong hash %v", s.File.SHA256)
		}
	})
}

// analysisSeeds are pairs of sources and a target.
var analysisSeeds = [][3]string{
	{valid, valid, "program:A"},
	{"**FREE\ndcl-pr b extpgm('B');\nend-pr;\nb();\nexec sql select * into :x from T;\n", "**FREE\n/copy a.rpgle\nexec sql update T set C = 1;\n", "table:T"},
	{"**FREE\n/copy b.rpgle\ndcl-proc p export;\na();\nend-proc;\n", "**FREE\n/copy a.rpgle\np();\n", "procedure:A.P"},
	{"\xff", "      /copy a\n     C     x\n", "file:a.rpgle"},
	{"**FREE\ndcl-f F disk;\ndcl-s x char(1;\n", "a\x00", "column:T.C"},
	{"**FREE\nexec sql select A.X into :x from S.T A join T B on A.Y = B.Y;\n", "", "column:S.T.NEW"},
	{"", "**FREE\n", ""},
	{"**FREE\ndcl-ds d extname('F') end-ds;\nq%x(1);\n", "**FREE\n/if defined(x)\n/copy c\n/endif\n", "variable:B.X"},
}

// writePair writes the sources of a project whose other files never change.
func writePair(t testing.TB, root, a, b string) {
	t.Helper()
	noError(t, os.WriteFile(filepath.Join(root, "a.rpgle"), []byte(a), 0o666))
	noError(t, os.WriteFile(filepath.Join(root, "b.rpgle"), []byte(b), 0o666))
}

// Any source gives a report, and any target gives a result or an error.
func FuzzAnalyze(f *testing.F) {
	for _, seed := range analysisSeeds {
		f.Add([]byte(seed[0]), []byte(seed[1]), seed[2])
	}
	root := tempdir.New(f)
	noError(f, os.WriteFile(filepath.Join(root, "c.rpgleinc"), []byte(valid), 0o666))
	noError(f, os.WriteFile(filepath.Join(root, "d.cbl"), nil, 0o666))
	f.Fuzz(func(t *testing.T, a, b []byte, target string) {
		writePair(t, root, string(a), string(b))
		var notices []Notice
		result, err := Analyze(root, Options{OnNotice: func(n Notice) { notices = append(notices, n) }})
		noError(t, err)
		if len(result.Files) != 4 || result.Impact != nil {
			t.Fatalf("got the files %+v", result.Files)
		}
		text := write(t, result)
		if !json.Valid([]byte(text)) {
			t.Errorf("no JSON: %s", text)
		}
		for i, source := range [][]byte{a, b} {
			isValid := utf8.Valid(source) && bytes.IndexByte(source, 0) < 0
			if isFailed := result.Files[i].Status == model.SourceStatusFailed; isFailed == isValid {
				t.Errorf("%q: got the status %s", source, result.Files[i].Status)
			}
			if !isValid && (len(notices) == 0 || notices[0].Code != model.DiagnosticInvalidEncoding || notices[0].Path != result.Files[i].Path) {
				t.Errorf("got the notices %+v", notices)
			} else if !isValid {
				notices = notices[1:]
			}
		}
		if len(notices) != 0 {
			t.Errorf("unexpected notices %+v", notices)
		}

		// Every table, column, program and procedure can be a target.
		existing, _ := targetsOf(result)
		for _, id := range append(existing, target) {
			affected, err := Analyze(root, Options{Target: &id})
			if err != nil {
				if id != target && !strings.HasPrefix(id, "file:") {
					t.Errorf("%s: %v", id, err)
				}
				continue
			}
			if affected.Impact == nil || affected.Impact.Target != id {
				t.Errorf("%s: got %+v", id, affected.Impact)
			}
			affected.Impact = nil
			affected.AnalyzerVersion = result.AnalyzerVersion
			if !reflect.DeepEqual(affected, result) {
				t.Errorf("%s: the target changed the rest of the result", id)
			}
		}
	})
}

// The same files give the same report in another place, written in another
// order, and with other settings that do not belong to the input.
func FuzzAnalyzeDeterminism(f *testing.F) {
	for i, seed := range analysisSeeds {
		f.Add([]byte(seed[0]), []byte(seed[1]), uint8(i))
	}
	one, two := tempdir.New(f), filepath.Join(tempdir.New(f), "Другой каталог")
	noError(f, os.Mkdir(two, 0o777))
	f.Fuzz(func(t *testing.T, a, b []byte, choice uint8) {
		writePair(t, one, string(a), string(b))
		noError(t, os.RemoveAll(filepath.Join(two, "a.rpgle")))
		writePair(t, two, "old", string(b))
		writePair(t, two, string(a), string(b))
		first, err := Analyze(one, Options{})
		noError(t, err)
		// The callback of the second analysis overwrites its settings.
		var options Options
		options.OnNotice = func(Notice) {
			if options.Target != nil {
				*options.Target = "\xff"
			}
		}
		if existing, _ := targetsOf(first); len(existing) > 2 { // the first two are the files
			options.Target = &existing[2+int(choice)%(len(existing)-2)]
			if first, err = Analyze(one, Options{Target: new(*options.Target)}); err != nil {
				t.Fatal(err)
			}
		}
		second, err := Analyze(two, options)
		noError(t, err)
		if got, want := write(t, second), write(t, first); got != want {
			t.Errorf("got\n%s\nand\n%s", got, want)
		}
	})
}

// The settings are used as they are, or rejected.
func FuzzAnalyzeOptions(f *testing.F) {
	for _, name := range []string{"demo", "", " ", "\xff", "\uFFFD", "\x00", "\u2028\"\\", "Заказ"} {
		for _, target := range []string{"program:A", "", "file:a.rpgle", "\xc3", "column:T.X"} {
			f.Add(name, target, name, uint8(3))
			f.Add(name, target, "1.0", uint8(1))
			f.Add(name, target, "", uint8(2))
		}
	}
	root := tempdir.New(f)
	writePair(f, root, valid, "**FREE\nexec sql select * into :x from T;\na();\n")
	noError(f, os.WriteFile(filepath.Join(root, "c.rpgle"), []byte{0xFF}, 0o666)) // causes a notice
	f.Fuzz(func(t *testing.T, name, target, analyzer string, given uint8) {
		options := Options{AnalyzerVersion: analyzer}
		isValid, isTarget := utf8.ValidString(analyzer), true
		if given&1 != 0 {
			options.ProjectName = &name
			isValid = isValid && name != "" && utf8.ValidString(name)
		}
		if given&2 != 0 {
			options.Target = &target
			isValid = isValid && target != "" && utf8.ValidString(target)
			// Only columns of T can be targets without being in the code.
			isTarget = target == "program:A" || target == "program:B" || target == "table:T" || strings.HasPrefix(target, "column:T.")
		}
		givenName, givenTarget, calls := name, target, 0
		options.OnNotice = func(Notice) {
			calls++
			name, target = analyzer+"\xff", name
		}
		result, err := Analyze(root, options)
		name, target = givenName, givenTarget // the options point to them
		if isValid != (calls == 1) {
			t.Errorf("got %d calls", calls)
		}
		if (err == nil) != (result != nil) {
			t.Fatalf("got %v and %v", result, err)
		}
		if err != nil {
			if isInput := strings.HasPrefix(err.Error(), "invalid input: "); isInput == isValid {
				t.Errorf("got %v", err)
			} else if isValid && options.Target == nil {
				t.Errorf("got %v without a target", err)
			}
			return
		}
		if !isValid || !isTarget {
			t.Errorf("%q, %q and %q were accepted", name, target, analyzer)
		}
		var got struct {
			AnalyzerVersion string
			Project         struct{ Name *string }
			Impact          *struct{ Target string }
		}
		noError(t, json.Unmarshal([]byte(write(t, result)), &got))
		if got.AnalyzerVersion != cmp.Or(analyzer, version.Application) || !reflect.DeepEqual(got.Project.Name, options.ProjectName) || (got.Impact != nil) != (options.Target != nil) || got.Impact != nil && got.Impact.Target != target {
			t.Errorf("got %+v", got)
		}
	})
}

// A copybook in a data structure must mean the same as its text at the place of
// the directive, whoever else includes it at other places.
func FuzzIncludeContexts(f *testing.F) {
	for _, text := range []string{
		"code char(10);\namounts packed(11:2) dim(10);", "changedAt timestamp;\nstatus *status;", "dcl-ds inner;\n  id int(10);\nend-ds;\ntax zoned(5:2);", "", "// char(1)", "code char(10;\nname char(5);",
		"dcl-subf select char(10);", "/copy b.rpgleinc\ncode char(10);", "/copy fields.rpgleinc", "end-ds;\ncode char(1);", "helper(1);\ncode char(1);", "dcl-proc p;\nchar(1);\nend-proc;", "/if defined(X)\ncode char(1);\n/endif",
		"dcl-pr char extpgm('X') end-pr;\ncode char(1);", "exec sql include b;", "code char(1)", "x = char(1);", "dcl-ds a;", "dcl-pi *n extproc('x') end-pi;\ncode char(1);", "dcl-proc a export;\nend-proc;\ncode char(1);\ndcl-pi *n extproc('x') end-pi;", "a like(b);\nb likeds(c) dim(2);\nc overlay(a : 2);", "**CTDATA A\ncode char(1);", "\"code char(1);",
		"dcl-pr code extpgm('X') end-pr;\ncode char(1);",
	} {
		f.Add(text, "name varchar(20);\n/copy fields.rpgleinc", byte(0))
		f.Add(text, "dcl-ds more qualified;\n/copy fields.rpgleinc\nend-ds;", byte(7))
	}
	places := []string{"/copy fields.rpgleinc\n", "dcl-ds x;\n/copy fields.rpgleinc\nend-ds;\n", "dcl-ds x qualified;\n/copy fields.rpgleinc\nend-ds;\n", "dcl-pi *n;\n/copy fields.rpgleinc\nend-pi;\n", "dcl-pr x;\n/copy fields.rpgleinc\nend-pr;\n", "dcl-proc x;\ndcl-ds y;\n/copy fields.rpgleinc\nend-ds;\nend-proc;\n", "/copy b.rpgleinc\n", ""}
	const calls = "\nhelper(1);\ndcl-proc helper;\n  char(2);\nend-proc;\ndcl-proc char;\nend-proc;"
	f.Fuzz(func(t *testing.T, text, more string, other byte) {
		if len(text)+len(more) > 5000 {
			return
		}
		source := func(path, text string) resolver.Source {
			file := model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed}
			unit := rpgle.Parse(file, "**FREE\n"+text)
			return resolver.Source{File: file, Unit: &unit}
		}
		resolve := func(sources ...resolver.Source) *resolver.ResolvedProject {
			result, err := resolver.Resolve(sources, resolver.DefaultConfig())
			noError(t, err)
			slices.Reverse(sources)
			again, err := resolver.Resolve(sources, resolver.DefaultConfig())
			noError(t, err)
			if !reflect.DeepEqual(result, again) {
				t.Fatalf("the order of the files matters: %+v and %+v", result, again)
			}
			_, err = graph.Build(graph.Input{Files: result.Files, Programs: result.Programs, Procedures: result.Procedures, Variables: result.Variables, Tables: result.Tables, Columns: result.Columns, Dependencies: result.Dependencies})
			noError(t, err)
			return result
		}
		dependenciesOf := func(result *resolver.ResolvedProject, file string) string {
			var lines []string
			for _, d := range result.Dependencies {
				if d.Evidence.File == file {
					lines = append(lines, fmt.Sprintf("%s %s %s %d %s", d.Source, d.Type, d.Target, d.Evidence.StartLine, d.Resolution))
				}
			}
			return strings.Join(lines, "\n")
		}

		app, fields, b := source("APP.rpgle", "dcl-ds order;\n/copy fields.rpgleinc\nend-ds;"+calls), source("fields.rpgleinc", text), source("b.rpgleinc", more)
		alone := resolve(app, fields, b)
		const own = "program:APP INCLUDES file:fields.rpgleinc 3 EXACT\nprogram:APP CALLS procedure:APP.HELPER 5 EXACT\nprocedure:APP.HELPER CALLS procedure:APP.CHAR 7 EXACT"
		if got := dependenciesOf(alone, "APP.rpgle"); !haveSameLines(got, own) {
			t.Fatalf("got the dependencies\n%s\nof the program", got)
		}

		// Nobody else changes what the copybook means here, or what the program calls.
		shared := resolve(app, fields, b, source("OTHER.rpgle", places[int(other)%len(places)]))
		if got := dependenciesOf(shared, "APP.rpgle"); !haveSameLines(got, own) {
			t.Fatalf("another program changes the dependencies to\n%s", got)
		}
		inside := fields.Unit.At(model.PlaceStructure)
		variables := map[string]bool{}
		for _, v := range shared.Variables {
			variables[v.OwnerID+" "+v.Name] = true
		}
		isReported := map[model.SourceLocation]bool{} // names that are declared twice
		for _, d := range shared.Diagnostics {
			if d.Code == model.DiagnosticDuplicateDeclaration && d.FileID == "file:fields.rpgleinc" {
				isReported[*d.Location] = true
			}
		}
		for _, d := range inside.Declarations {
			if d.Owner == 0 && d.Kind == model.DeclarationVariable && !isReported[d.Location] && !variables["file:fields.rpgleinc "+d.Name] {
				t.Fatalf("the subfield %s is lost", d.Name)
			}
		}

		// The same text without a directive. It must be complete by itself.
		if strings.Contains(text, "**") || strings.Contains(text, "/") || len(inside.Diagnostics) > 0 || inside.Outside != nil {
			return
		}
		inline := source("APP.rpgle", "dcl-ds order qualified;\n"+text+"\nend-ds;")
		if len(inline.Unit.Diagnostics) > 0 {
			return // for example a last statement without a semicolon
		}
		describe := func(unit *model.ParsedUnit, first int, structure string) string {
			var lines []string
			for _, d := range unit.Declarations[first:] {
				scope := strings.TrimPrefix(strings.TrimPrefix(strings.Join(append(d.Scope, ""), "/"), structure), "/")
				dataType := ""
				if d.DataType != nil {
					dataType = *d.DataType
				}
				lines = append(lines, fmt.Sprint(scope, d.Name, *d.VariableKind, dataType, d.Qualified, d.Location.StartLine-first))
			}
			for _, r := range unit.References {
				lines = append(lines, fmt.Sprint(r.Type, r.Name, r.Location.StartLine-first))
			}
			return strings.Join(lines, "\n")
		}
		if got, want := describe(inside, 0, ""), describe(inline.Unit, 1, "ORDER"); got != want {
			t.Fatalf("%q: got\n%s\nbut in a data structure\n%s", text, got, want)
		}
		for _, d := range alone.Dependencies {
			if d.Evidence.File == "fields.rpgleinc" && d.Type == model.DependencyCalls {
				t.Fatalf("%q: subfields call %s", text, d.Target)
			}
		}
	})
}

func haveSameLines(a, b string) bool {
	first, second := strings.Split(a, "\n"), strings.Split(b, "\n")
	slices.Sort(first)
	slices.Sort(second)
	return slices.Equal(first, second)
}
