package resolver

import (
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// visibleCase is a project in which doWork stands for different programs or
// procedures. The first of the files is A.rpgle; the others are given by path
// and text. Copybooks for ALPHA, BETA and GLOBAL are always there.
type visibleCase struct {
	name  string
	text  string
	files []string
	want  string
}

const (
	callAlpha  = "dcl-proc foo;\n  /copy alpha.rpgleinc\n  doWork();\nend-proc;\n" // 4 lines
	callBeta   = "dcl-proc bar;\n  /copy beta.rpgleinc\n  doWork();\nend-proc;\n"
	callOnly   = "dcl-proc baz;\n  doWork();\nend-proc;\n" // 3 lines
	copyGlobal = "/copy global.rpgleinc\n"
	theGlobal  = "dcl-pr doWork extpgm('GLOBAL') end-pr;\n"
)

// What a procedure includes belongs to this procedure only, and comes before
// the names of the file.
func TestScopedCopybooks(t *testing.T) {
	const array = "dcl-s doWork ind dim(5);"
	for _, tt := range []visibleCase{
		{"two procedures", callAlpha + callBeta, nil, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:8 A.BAR -> BETA"},
		{"other order", callBeta + callAlpha, nil, "A.rpgle:4 A.BAR -> BETA\nA.rpgle:8 A.FOO -> ALPHA"},
		{"prototype of the file", theGlobal + callAlpha + callBeta + callOnly + "doWork();", nil, "A.rpgle:5 A.FOO -> ALPHA\nA.rpgle:9 A.BAR -> BETA\nA.rpgle:12 A.BAZ -> GLOBAL\nA.rpgle:14 A -> GLOBAL"},
		{"copybook of the file", copyGlobal + callAlpha + callBeta + callOnly + "doWork();", nil, "A.rpgle:5 A.FOO -> ALPHA\nA.rpgle:9 A.BAR -> BETA\nA.rpgle:12 A.BAZ -> GLOBAL\nA.rpgle:14 A -> GLOBAL"},
		{"copybook of the file at the end", callAlpha + callOnly + copyGlobal, nil, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:7 A.BAZ -> GLOBAL"},
		{"own prototype", "dcl-proc foo;\n  /copy alpha.rpgleinc\n  dcl-pr doWork extpgm('BETA') end-pr;\n  doWork();\nend-proc;", nil, "A.rpgle:5 A.FOO -> BETA"},
		{"no own directive", callAlpha + callOnly, nil, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:7 UNKNOWN_SYMBOL"},
		{"no own directive, before the other procedure", callOnly + callAlpha, nil, "A.rpgle:7 A.FOO -> ALPHA\nA.rpgle:3 UNKNOWN_SYMBOL"},
		{"file level", "doWork();\n" + callAlpha + "doWork();", nil, "A.rpgle:5 A.FOO -> ALPHA\nA.rpgle:2 UNKNOWN_SYMBOL\nA.rpgle:7 UNKNOWN_SYMBOL"},
		{"through another copybook", strings.ReplaceAll(callAlpha, "alpha", "outer") + callOnly + "doWork();", []string{"outer.rpgleinc", "/copy alpha.rpgleinc"}, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:7 UNKNOWN_SYMBOL\nA.rpgle:9 UNKNOWN_SYMBOL"},
		{"cycle of copybooks", strings.ReplaceAll(callAlpha, "alpha", "outer") + callOnly, []string{"outer.rpgleinc", "/copy inner.rpgleinc", "inner.rpgleinc", "/copy outer.rpgleinc\n/copy alpha.rpgleinc"}, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:7 UNKNOWN_SYMBOL"},
		{"cycle through the file", "dcl-proc foo;\n  /copy outer.rpgleinc\n  doWork();\nend-proc;\n" + theGlobal, []string{"outer.rpgleinc", "/copy A.rpgle\n/copy alpha.rpgleinc"}, "A.rpgle:4 @A.rpgle:FOO -> GLOBAL"},
		{"cycle through a procedure of the file", callAlpha + callOnly, []string{"alpha.rpgleinc", "/copy A.rpgle\ndoWork();"}, "A.rpgle:4 UNKNOWN_SYMBOL\nA.rpgle:7 UNKNOWN_SYMBOL\nalpha.rpgleinc:3 UNKNOWN_SYMBOL"},
		{"the same copybook in the file and in a procedure", copyGlobal + "/copy alpha.rpgleinc\n" + callAlpha + callOnly, nil, "A.rpgle:6 A.FOO -> ALPHA\nA.rpgle:9 A.BAZ -> GLOBAL"},
		{"only one copybook, in the file and in a procedure", "/copy alpha.rpgleinc\n" + callAlpha + callOnly, nil, "A.rpgle:5 A.FOO -> ALPHA\nA.rpgle:8 A.BAZ -> ALPHA"},
		{"the same copybook in two procedures", callAlpha + strings.ReplaceAll(callBeta, "beta", "alpha") + callOnly, nil, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:8 A.BAR -> ALPHA\nA.rpgle:11 UNKNOWN_SYMBOL"},
		{"two copybooks in a procedure", "dcl-proc foo;\n  /copy beta.rpgleinc\n  /copy alpha.rpgleinc\n  doWork();\nend-proc;", nil, "A.rpgle:5 A.FOO -> BETA"},
		{"the same directive twice in a procedure", "dcl-proc foo;\n  /copy alpha.rpgleinc\n  /copy beta.rpgleinc\n  /copy alpha.rpgleinc\n  x = last(1);\n  doWork();\nend-proc;\n/copy last.rpgleinc", []string{"last.rpgleinc", "dcl-s last ind dim(5);"}, "A.rpgle:7 A.FOO -> ALPHA"},
		{"directive after the call", "dcl-proc foo;\n  doWork();\n  /copy alpha.rpgleinc\nend-proc;", nil, "A.rpgle:3 A.FOO -> ALPHA"},

		// Other declarations hide the prototype of the file as well.
		{"array", copyGlobal + strings.ReplaceAll(callAlpha, "doWork()", "x = doWork(1)") + callOnly, []string{"alpha.rpgleinc", array}, "A.rpgle:8 A.BAZ -> GLOBAL"},
		{"array of another procedure", callAlpha + callOnly, []string{"alpha.rpgleinc", array}, "A.rpgle:7 UNKNOWN_SYMBOL"},
		{"constant", theGlobal + callAlpha, []string{"alpha.rpgleinc", "dcl-c doWork 'x';"}, ""},
		{"array of the file", array + "\n" + callAlpha + callOnly, nil, "A.rpgle:5 A.FOO -> ALPHA"},
		{"subfield", theGlobal + callAlpha + callOnly, []string{"alpha.rpgleinc", "dcl-ds row;\n  doWork ind dim(5);\nend-ds;"}, "A.rpgle:8 A.BAZ -> GLOBAL"},
		{"qualified subfield", theGlobal + callAlpha, []string{"alpha.rpgleinc", "dcl-ds row qualified;\n  doWork ind dim(5);\nend-ds;"}, "A.rpgle:5 A.FOO -> GLOBAL"},
		{"procedure in a copybook", callAlpha + callBeta, []string{"alpha.rpgleinc", "dcl-proc doWork; end-proc;", "beta.rpgleinc", ""}, "A.rpgle:4 A.FOO -> procedure:@alpha.rpgleinc:DOWORK\nA.rpgle:8 UNKNOWN_SYMBOL"},

		// The external name is in a constant.
		{"constant of another procedure", "dcl-pr doWork extpgm(TARGET) end-pr;\n" + callAlpha + callOnly, []string{"alpha.rpgleinc", "dcl-c TARGET 'ALPHA';"}, "A.rpgle:5 UNKNOWN_SYMBOL\nA.rpgle:8 UNKNOWN_SYMBOL"},
		{"constant of another procedure for an own prototype", "dcl-proc foo;\n  /copy names.rpgleinc\nend-proc;\ndcl-proc bar;\n  dcl-pr doWork extpgm(TARGET) end-pr;\n  doWork();\nend-proc;", []string{"names.rpgleinc", "dcl-c TARGET 'ALPHA';"}, "A.rpgle:7 UNKNOWN_SYMBOL"},
		{"constant of another procedure for a copybook", "dcl-proc foo;\n  /copy names.rpgleinc\nend-proc;\n" + callBeta, []string{"names.rpgleinc", "dcl-c TARGET 'ALPHA';", "beta.rpgleinc", "dcl-pr doWork extpgm(TARGET) end-pr;"}, "A.rpgle:7 UNKNOWN_SYMBOL"},
		{"constant in a procedure of a copybook", copyGlobal + callOnly, []string{"global.rpgleinc", "dcl-pr doWork extpgm(TARGET) end-pr;\ndcl-proc p;\n  /copy names.rpgleinc\nend-proc;", "names.rpgleinc", "dcl-c TARGET 'ALPHA';"}, "A.rpgle:4 UNKNOWN_SYMBOL"},

		// Nothing in a duplicate is used.
		{"duplicate", "dcl-proc foo; end-proc;\n" + callAlpha + callOnly, nil, "A.rpgle:8 UNKNOWN_SYMBOL"},
		{"duplicate of a procedure with a directive", callAlpha + strings.ReplaceAll(callBeta, "bar", "foo") + callOnly, nil, "A.rpgle:4 A.FOO -> ALPHA\nA.rpgle:11 UNKNOWN_SYMBOL"},
		{"procedure with the name of a variable", "dcl-s foo ind;\n" + callAlpha + "doWork();", nil, "A.rpgle:7 UNKNOWN_SYMBOL"},

		{"procedure in the copybook of a procedure", strings.ReplaceAll(callBeta, "beta", "outer") + callOnly, []string{"outer.rpgleinc", callAlpha}, "outer.rpgleinc:4 @outer.rpgleinc:FOO -> ALPHA\nA.rpgle:4 UNKNOWN_SYMBOL\nA.rpgle:7 UNKNOWN_SYMBOL"},
		{"procedure in the copybook of the file", "/copy outer.rpgleinc\n" + callOnly, []string{"outer.rpgleinc", callAlpha}, "outer.rpgleinc:4 @outer.rpgleinc:FOO -> ALPHA\nA.rpgle:4 UNKNOWN_SYMBOL"},
	} {
		for _, kind := range []string{"extpgm", "extproc"} {
			for _, directive := range []string{"/copy", "/include"} {
				t.Run(tt.name+"/"+kind+directive, func(t *testing.T) {
					if got := describeVisible(call(t, tt.sources(kind, directive)...)); got != tt.want {
						t.Errorf("got\n%s\nwant\n%s", got, tt.want)
					}
				})
			}
		}
	}
}

func (c visibleCase) sources(kind, directive string) []Source {
	texts := map[string]string{"A.rpgle": c.text}
	module := ""
	for _, name := range []string{"ALPHA", "BETA", "GLOBAL"} {
		texts[strings.ToLower(name)+".rpgleinc"] = "dcl-pr doWork extpgm('" + name + "') end-pr;"
		if kind == "extpgm" {
			texts[name+".rpgle"] = ""
		}
		module += "dcl-proc " + name + " export; end-proc;\n"
	}
	if kind == "extproc" {
		texts["MODULE.rpgle"] = module
	}
	for i := 0; i < len(c.files); i += 2 {
		texts[c.files[i]] = c.files[i+1]
	}
	var sources []Source
	for path, text := range texts {
		sources = append(sources, withLinkage(source(path, strings.ReplaceAll(text, "/copy", directive)), kind))
	}
	return sources
}

// describeVisible describes calls without what is the same in all cases.
func describeVisible(calls *Calls) string {
	text := strings.NewReplacer(" program:", " ", " procedure:MODULE.", " ", " procedure:A.", " A.", " procedure:@", " @", " EXACT", "").Replace(describeCalls(calls))
	return strings.ReplaceAll(text, "-> @", "-> procedure:@")
}

// The tree of the document: each file declares a procedure with its name.
func TestVisibilityOfNestedCopybooks(t *testing.T) {
	names := []string{"global", "common", "alpha", "private", "beta"}
	sources := []Source{
		source("global.rpgleinc", "/copy common.rpgleinc\ndcl-pr global extpgm('X') end-pr;"), source("common.rpgleinc", "dcl-pr common extpgm('X') end-pr;"),
		source("alpha.rpgleinc", "/copy private.rpgleinc\ndcl-pr alpha extpgm('X') end-pr;"), source("private.rpgleinc", "dcl-pr private extpgm('X') end-pr;"),
		source("beta.rpgleinc", "dcl-pr beta extpgm('X') end-pr;"), source("X.rpgle", ""),
	}
	var calls strings.Builder
	for _, name := range names {
		calls.WriteString("  " + name + "();\n")
	}
	app := source("APP.rpgle", "/copy global.rpgleinc\n"+calls.String()+"dcl-proc foo;\n  /copy alpha.rpgleinc\n"+calls.String()+"end-proc;\ndcl-proc bar;\n  /copy beta.rpgleinc\n"+calls.String()+"end-proc;")
	visible := map[string][]string{}
	for _, d := range call(t, append(sources, app)...).Dependencies {
		text := []string{"", "", ""}
		for i, first := range []int{3, 10, 18} {
			if at := d.Evidence.StartLine - first; at >= 0 && at < len(names) {
				text[i] = names[at]
			}
		}
		visible[d.Source] = append(visible[d.Source], strings.Join(text, ""))
	}
	for source, want := range map[string][]string{"program:APP": {"global", "common"}, "procedure:APP.FOO": {"global", "common", "alpha", "private"}, "procedure:APP.BAR": {"global", "common", "beta"}} {
		if got := visible[source]; !slices.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", source, got, want)
		}
	}
}

// The procedure behind a prototype is looked for in the same files.
func TestScopedImplementations(t *testing.T) {
	const (
		foo      = "dcl-proc foo;\n  /copy local.rpgleinc\n  doWork();\nend-proc;\n"
		bar      = "dcl-proc bar;\n  doWork();\nend-proc;\n"
		describe = "dcl-pr doWork extproc('WORK') end-pr;\n"
	)
	local, exported := source("local.rpgleinc", "dcl-proc work; end-proc;"), source("M.rpgle", "dcl-proc work export; end-proc;")
	checkCalls(t, []callCase{
		{"not exported", a(describe+foo+bar, local), "A.rpgle:5 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:8 procedure:A.BAR -> procedure:WORK EXACT\nA.rpgle:8 UNKNOWN_PROCEDURE"},
		{"other order", a(describe+bar+foo, local), "A.rpgle:4 procedure:A.BAR -> procedure:WORK EXACT\nA.rpgle:8 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:4 UNKNOWN_PROCEDURE"},
		{"exported by another module", a(describe+foo+bar, local, exported), "A.rpgle:5 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:8 procedure:A.BAR -> procedure:M.WORK EXACT"},
		{"exported by the copybook", a(describe+foo+bar, source("local.rpgleinc", "dcl-proc work export; end-proc;"), exported), "A.rpgle:5 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:8 procedure:A.BAR -> procedure:M.WORK AMBIGUOUS\nA.rpgle:8 procedure:A.BAR -> procedure:@local.rpgleinc:WORK AMBIGUOUS\nA.rpgle:8 AMBIGUOUS_REFERENCE"},
		{"before that of the file", a(describe+foo+bar+"dcl-proc work; end-proc;", local), "A.rpgle:5 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:8 procedure:A.BAR -> procedure:A.WORK EXACT"},
		{"that of the file", a(describe+foo+bar+"dcl-proc work; end-proc;", source("local.rpgleinc", "")), "A.rpgle:5 procedure:A.FOO -> procedure:A.WORK EXACT\nA.rpgle:8 procedure:A.BAR -> procedure:A.WORK EXACT"},
		{"that of a copybook of the file", a("/copy work.rpgleinc\n"+describe+foo+bar, local, source("work.rpgleinc", "dcl-proc work; end-proc;")), "A.rpgle:6 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:9 procedure:A.BAR -> procedure:@work.rpgleinc:WORK EXACT"},
		{"in a duplicate", a(describe+"dcl-proc foo; end-proc;\n"+foo+bar, local), "A.rpgle:9 procedure:A.BAR -> procedure:WORK EXACT\nA.rpgle:9 UNKNOWN_PROCEDURE"},
		{"in different copybooks", a(describe+foo+"dcl-proc bar;\n  /copy other.rpgleinc\n  doWork();\nend-proc;", local, source("other.rpgleinc", "dcl-proc work; end-proc;")), "A.rpgle:5 procedure:A.FOO -> procedure:@local.rpgleinc:WORK EXACT\nA.rpgle:9 procedure:A.BAR -> procedure:@other.rpgleinc:WORK EXACT"},
	})
}

// The external name of an exported procedure cannot come from another one.
func TestScopedNamesOfExports(t *testing.T) {
	const foo, bar = "dcl-proc foo;\n  /copy names.rpgleinc\nend-proc;\n", "dcl-proc bar export;\n  dcl-pi *n extproc(theName) end-pi;\nend-proc;\n"
	names := source("names.rpgleinc", "dcl-c theName 'x';")
	for _, tt := range []struct {
		text string
		want []ResolvedExport
	}{
		{foo + bar, nil}, {bar + foo, nil}, {foo + bar + foo, nil}, {foo + strings.ReplaceAll(bar, "bar", "foo") + bar, nil},
		{foo + bar + "/copy names.rpgleinc", []ResolvedExport{{"procedure:A.BAR", "x"}}},
		{foo + strings.Replace(bar, "end-proc", "  /copy names.rpgleinc\nend-proc", 1), []ResolvedExport{{"procedure:A.BAR", "x"}}},
	} {
		calls := call(t, a(tt.text, names)...)
		if !slices.Equal(calls.Exports, tt.want) || (len(calls.Diagnostics) == 0) != (tt.want != nil) || tt.want == nil && calls.Diagnostics[0].Code != model.DiagnosticUnknownSymbol {
			t.Errorf("%s\ngot %s", tt.text, toJSON(t, calls))
		}
	}
}

// All directives still count for dependencies, roles and cycles.
func TestDirectivesWithoutVisibleNames(t *testing.T) {
	files, entities := builtEntities(t, a("dcl-proc p; end-proc;\ndcl-proc p;\n  /copy b.rpgleinc\nend-proc;\ndcl-proc q;\n  /copy c.rpgle\nend-proc;", source("b.rpgleinc", "/copy A.rpgle"), source("c.rpgle", "")))
	want := "A.rpgle:4 file:A.rpgle -> file:b.rpgleinc EXACT\nA.rpgle:7 procedure:@A.rpgle:Q -> file:c.rpgle EXACT\nb.rpgleinc:2 file:b.rpgleinc -> file:A.rpgle EXACT"
	if got := describeDependencies(entities.Includes); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if len(files.Diagnostics) != 1 || files.Diagnostics[0].Code != model.DiagnosticCircularInclude || *files.Files[2].Role != model.SourceRoleCopybook || !slices.Equal(files.Files[0].Included, []int{1, 2}) {
		t.Errorf("got %s", toJSON(t, files))
	}
}

func TestMessageForNamesThatAreNotVisible(t *testing.T) {
	calls := call(t, a(callOnly+callAlpha, source("alpha.rpgleinc", theGlobal), source("GLOBAL.rpgle", ""))...)
	const want = `"DOWORK" is used like a call, but no declaration of it is visible here.`
	if len(calls.Diagnostics) != 1 || calls.Diagnostics[0].Message != want {
		t.Errorf("got %s", toJSON(t, calls.Diagnostics))
	}
}
