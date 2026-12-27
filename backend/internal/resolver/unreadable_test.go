package resolver

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// includesOfAPI are the ways to include the file api.rpgleinc.
var includesOfAPI = []string{"/copy api.rpgleinc", "/include api.rpgleinc", "exec sql include API;"}

const (
	alphaPrototype = "dcl-pr doWork extpgm('ALPHA') end-pr;\n"
	barCalls       = "dcl-proc bar;\n  doWork();\nend-proc;\n" // 3 lines
)

func appWith(text string, others ...string) []Source {
	sources := []Source{source("APP.sqlrpgle", text), source("ALPHA.rpgle", ""), source("GLOBAL.rpgle", ""), source("global.rpgleinc", theGlobal)}
	for i := 0; i < len(others); i += 2 {
		sources = append(sources, source(others[i], others[i+1]))
	}
	return sources
}

// ISSUE-033: nobody can use what a procedure without a readable name includes.
func TestCopybooksOfUnreadableProcedures(t *testing.T) {
	for _, include := range includesOfAPI {
		for _, header := range []string{"dcl-proc;", "dcl-proc na?me;", "dcl-proc foo;"} {
			for _, end := range []string{"", copyGlobal} {
				t.Run(include+" "+header+" "+end, func(t *testing.T) {
					sources := appWith("doWork();\n"+header+"\n  "+include+"\nend-proc;\n"+barCalls+end, "api.rpgleinc", alphaPrototype)
					want := "APP.sqlrpgle:2 UNKNOWN_SYMBOL\nAPP.sqlrpgle:7 UNKNOWN_SYMBOL"
					if end != "" {
						want = "APP.sqlrpgle:2 program:APP -> program:GLOBAL EXACT\nAPP.sqlrpgle:7 procedure:APP.BAR -> program:GLOBAL EXACT"
					}
					if got := describeCalls(call(t, sources...)); got != want {
						t.Errorf("got\n%s\nwant\n%s", got, want)
					}

					files, entities := builtEntities(t, sources)
					owner, problems := "program:APP", 1
					if header == "dcl-proc foo;" {
						owner, problems = "procedure:APP.FOO", 0
					}
					want = "APP.sqlrpgle:4 " + owner + " -> file:api.rpgleinc EXACT"
					if end != "" {
						want += "\nAPP.sqlrpgle:9 program:APP -> file:global.rpgleinc EXACT"
					}
					if got := describeDependencies(entities.Includes); got != want {
						t.Errorf("got\n%s\nwant\n%s", got, want)
					}
					if len(files.Diagnostics) != problems || problems > 0 && files.Diagnostics[0].Code != model.DiagnosticSyntaxError {
						t.Errorf("got %s", toJSON(t, files.Diagnostics))
					}
				})
			}
		}
	}
}

func TestNamesInUnreadableProcedures(t *testing.T) {
	const (
		damaged       = "DAMAGED\n  INCLUDE\nend-proc;\n" // 3 lines
		inAPP         = "APP.sqlrpgle:4 program:APP -> file:api.rpgleinc EXACT"
		unknownBefore = "APP.sqlrpgle:2 UNKNOWN_SYMBOL"
	)
	for _, tt := range []struct {
		name, text string
		files      []string
		calls      string
		includes   string
	}{
		{"constant with an external name", "doWork();\n" + damaged + "dcl-pr doWork extpgm(TARGET) end-pr;", []string{"api.rpgleinc", "dcl-c TARGET 'ALPHA';"}, unknownBefore, inAPP},
		{"constant for a prototype in a copybook", "doWork();\n" + damaged + copyGlobal, []string{"api.rpgleinc", "dcl-c TARGET 'ALPHA';", "global.rpgleinc", "dcl-pr doWork extpgm(TARGET) end-pr;"}, unknownBefore, inAPP + "\nAPP.sqlrpgle:6 program:APP -> file:global.rpgleinc EXACT"},
		{"array", "x = doWork(1);\n" + damaged + copyGlobal, []string{"api.rpgleinc", "dcl-s doWork ind dim(5);"}, "APP.sqlrpgle:2 program:APP -> program:GLOBAL EXACT", inAPP + "\nAPP.sqlrpgle:6 program:APP -> file:global.rpgleinc EXACT"},
		{"array without another declaration", "x = doWork(1);\n" + damaged, []string{"api.rpgleinc", "dcl-s doWork ind dim(5);"}, unknownBefore, inAPP},
		{"procedure behind a prototype", "doWork();\n" + damaged + "dcl-pr doWork extproc('WORK') end-pr;", []string{"api.rpgleinc", "dcl-proc work; end-proc;"}, "APP.sqlrpgle:2 program:APP -> procedure:WORK EXACT\nAPP.sqlrpgle:2 UNKNOWN_PROCEDURE", inAPP},
		{"name of an exported procedure", "\n" + damaged + "dcl-proc bar export;\n  dcl-pi *n extproc(theName) end-pi;\nend-proc;", []string{"api.rpgleinc", "dcl-c theName 'x';"}, "APP.sqlrpgle:6 UNKNOWN_SYMBOL", inAPP},
		{"through another copybook", "doWork();\n" + damaged + barCalls, []string{"api.rpgleinc", "/copy inner.rpgleinc", "inner.rpgleinc", alphaPrototype}, unknownBefore + "\nAPP.sqlrpgle:7 UNKNOWN_SYMBOL", inAPP + "\napi.rpgleinc:2 file:api.rpgleinc -> file:inner.rpgleinc EXACT"},
		{"structure in the procedure", "doWork();\nDAMAGED\n  dcl-ds row;\n    INCLUDE\n  end-ds;\nend-proc;", []string{"api.rpgleinc", alphaPrototype}, unknownBefore, "APP.sqlrpgle:5 program:APP -> file:api.rpgleinc EXACT"},

		// The next procedure and the file have their own names again.
		{"file after the procedure", damaged + "INCLUDE\n" + "doWork();\n" + barCalls, []string{"api.rpgleinc", alphaPrototype},
			"APP.sqlrpgle:6 program:APP -> program:ALPHA EXACT\nAPP.sqlrpgle:8 procedure:APP.BAR -> program:ALPHA EXACT", "APP.sqlrpgle:3 program:APP -> file:api.rpgleinc EXACT\nAPP.sqlrpgle:5 program:APP -> file:api.rpgleinc EXACT"},
		{"next procedure", damaged + "dcl-proc foo;\n  INCLUDE\n  doWork();\nend-proc;\n" + barCalls, []string{"api.rpgleinc", alphaPrototype},
			"APP.sqlrpgle:7 procedure:APP.FOO -> program:ALPHA EXACT\nAPP.sqlrpgle:10 UNKNOWN_SYMBOL", "APP.sqlrpgle:3 program:APP -> file:api.rpgleinc EXACT\nAPP.sqlrpgle:6 procedure:APP.FOO -> file:api.rpgleinc EXACT"},
		{"next procedure without end-proc", "DAMAGED\n  INCLUDE\ndcl-proc foo;\n  INCLUDE\n  doWork();\nend-proc;\n" + barCalls, []string{"api.rpgleinc", alphaPrototype},
			"APP.sqlrpgle:6 procedure:APP.FOO -> program:ALPHA EXACT\nAPP.sqlrpgle:9 UNKNOWN_SYMBOL", "APP.sqlrpgle:3 program:APP -> file:api.rpgleinc EXACT\nAPP.sqlrpgle:5 procedure:APP.FOO -> file:api.rpgleinc EXACT"},

		{"in a copybook", "/copy outer.rpgleinc\ndoWork();", []string{"api.rpgleinc", alphaPrototype, "outer.rpgleinc", damaged + "doWork();\n" + barCalls},
			"APP.sqlrpgle:3 UNKNOWN_SYMBOL\nouter.rpgleinc:5 UNKNOWN_SYMBOL\nouter.rpgleinc:7 UNKNOWN_SYMBOL", "APP.sqlrpgle:2 program:APP -> file:outer.rpgleinc EXACT\nouter.rpgleinc:3 file:outer.rpgleinc -> file:api.rpgleinc EXACT"},
	} {
		for _, include := range includesOfAPI {
			for _, header := range []string{"dcl-proc;", "dcl-proc na?me;"} {
				t.Run(tt.name+" "+include+" "+header, func(t *testing.T) {
					replace := strings.NewReplacer("DAMAGED", header, "INCLUDE", include).Replace
					files := slices.Clone(tt.files)
					for i := range files {
						files[i] = replace(files[i])
					}
					sources := appWith(replace(tt.text), files...)
					// A file of the test replaces the one that is always there.
					if i := slices.Index(files, "global.rpgleinc"); i >= 0 {
						sources = slices.Delete(sources, 3, 4)
					}
					calls := call(t, sources...)
					if got := describeCalls(calls); got != tt.calls {
						t.Errorf("got\n%s\nwant\n%s", got, tt.calls)
					}
					if len(calls.Exports) > 0 {
						t.Errorf("got the exports %v", calls.Exports)
					}
					if _, entities := builtEntities(t, sources); describeDependencies(entities.Includes) != tt.includes {
						t.Errorf("got\n%s\nwant\n%s", describeDependencies(entities.Includes), tt.includes)
					}
				})
			}
		}
	}
}

// Directives in such a procedure still count for roles and cycles.
func TestRolesAndCyclesOfUnreadableProcedures(t *testing.T) {
	for _, include := range includesOfAPI {
		for _, header := range []string{"dcl-proc;", "dcl-proc na?me;"} {
			sources := []Source{source("APP.sqlrpgle", header+"\n"+include+"\nend-proc;\ndoWork();"), source("api.rpgle", "/copy APP.sqlrpgle\n"+alphaPrototype), source("ALPHA.rpgle", "")}
			if !strings.HasPrefix(include, "exec") {
				sources[0] = source("APP.sqlrpgle", header+"\n"+strings.TrimSuffix(include, "inc")+"\nend-proc;\ndoWork();")
			}
			files, entities := builtEntities(t, sources)
			want := "APP.sqlrpgle:3 file:APP.sqlrpgle -> file:api.rpgle EXACT\napi.rpgle:2 file:api.rpgle -> file:APP.sqlrpgle EXACT"
			if got := describeDependencies(entities.Includes); got != want {
				t.Errorf("%s %s: got\n%s\nwant\n%s", header, include, got, want)
			}
			if got, want := describeDiagnostics(files), "APP.sqlrpgle:2 SYNTAX_ERROR\nAPP.sqlrpgle:3 CIRCULAR_INCLUDE"; got != want {
				t.Errorf("%s %s: got\n%s\nwant\n%s", header, include, got, want)
			}
			if len(entities.Programs) != 1 || entities.Programs[0].Name != "ALPHA" {
				t.Errorf("%s %s: got the programs %v", header, include, entities.Programs)
			}
			if got, want := describeCalls(call(t, sources...)), "APP.sqlrpgle:5 UNKNOWN_SYMBOL"; got != want {
				t.Errorf("%s %s: got\n%s\nwant\n%s", header, include, got, want)
			}
		}
	}
}

// ISSUE-035: the end of a procedure without a name does not become a procedure
// END, which would hide the real one and take the calls of the program.
func TestProcedureEndAfterDamagedHeader(t *testing.T) {
	sources := appWith(alphaPrototype+"dcl-proc\nend-proc;\ndoWork();\n/copy api.rpgleinc\ndcl-s x int(10);\ndcl-proc end;\n  doWork();\nend-proc;", "api.rpgleinc", "")
	want := "APP.sqlrpgle:5 program:APP -> program:ALPHA EXACT\nAPP.sqlrpgle:9 procedure:APP.END -> program:ALPHA EXACT"
	if got := describeCalls(call(t, sources...)); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	files, entities := builtEntities(t, sources)
	if got, want := describeDiagnostics(files), "APP.sqlrpgle:3 SYNTAX_ERROR"; got != want || len(entities.Diagnostics) > 0 {
		t.Errorf("got %s and %s", got, toJSON(t, entities.Diagnostics))
	}
	if got, want := describeDependencies(entities.Includes), "APP.sqlrpgle:6 program:APP -> file:api.rpgleinc EXACT"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(entities.Procedures) != 1 || entities.Procedures[0].Location.StartLine != 8 || len(entities.Variables) != 1 || entities.Variables[0].ID != "variable:APP.X" {
		t.Errorf("got\n%s", describeEntities(entities))
	}
}

// ISSUE-036: the name in a call or an assignment after a damaged header does
// not hide the real procedure.
func TestProcedureAfterDamagedHeader(t *testing.T) {
	for damaged, line := range map[string]int{
		"dcl-proc\n  helper();\n  /copy api.rpgleinc\nend-proc;\n": 5, "dcl-ds\n  helper = 1;\n/copy api.rpgleinc\nend-ds;\n": 5, "dcl-c\n  helper();\n/copy api.rpgleinc\n\n": 5,
	} {
		sources := appWith(alphaPrototype+damaged+"dcl-proc helper;\n  doWork();\nend-proc;", "api.rpgleinc", "dcl-s v ind;")
		if got, want := describeCalls(call(t, sources...)), "APP.sqlrpgle:8 procedure:APP.HELPER -> program:ALPHA EXACT"; got != want {
			t.Errorf("%q: got\n%s\nwant\n%s", damaged, got, want)
		}
		files, entities := builtEntities(t, sources)
		if got, want := describeDependencies(entities.Includes), fmt.Sprintf("APP.sqlrpgle:%d program:APP -> file:api.rpgleinc EXACT", line); got != want {
			t.Errorf("%q: got\n%s\nwant\n%s", damaged, got, want)
		}
		if got, want := describeDiagnostics(files), "APP.sqlrpgle:3 SYNTAX_ERROR"; got != want || len(entities.Diagnostics) > 0 {
			t.Errorf("%q: got %s and %s", damaged, got, toJSON(t, entities.Diagnostics))
		}
		if app := slices.IndexFunc(files.Files, func(f File) bool { return f.Path == "APP.sqlrpgle" }); files.Includes[0].File != app || files.Includes[0].UnknownOwner != strings.HasPrefix(damaged, "dcl-proc") {
			t.Errorf("%q: got %+v", damaged, files.Includes[0])
		}
	}
}
