package rpgle

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

func sourceFile(path string) model.SourceFile {
	return model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE}
}

func describeName(name *model.NameExpression) string {
	if name.Qualifier != nil {
		return fmt.Sprintf("%s(%s:%s)", name.Kind, *name.Qualifier, name.Text)
	}
	return fmt.Sprintf("%s(%s)", name.Kind, name.Text)
}

// describeDeclaration writes a declaration as
//
//	KIND SCOPE/NAME type = value -> LINKAGE name @line-line
//
// without the parts that are nil.
func describeDeclaration(d model.Declaration) string {
	kind := string(d.Kind)
	if d.VariableKind != nil {
		kind = string(*d.VariableKind)
	}
	text := kind + " " + strings.Join(append(append([]string{}, d.Scope...), d.Name), "/")
	if d.DataType != nil {
		text += " " + *d.DataType
	}
	if d.Value != nil {
		text += " = " + describeName(d.Value)
	}
	if d.MayBeCall {
		text += " or a call"
	}
	if d.Linkage != nil {
		text += " -> " + string(*d.Linkage) + " " + describeName(d.LinkageName)
	}
	return fmt.Sprintf("%s @%d-%d", text, d.Location.StartLine, d.Location.EndLine)
}

func describeDeclarations(declarations []model.Declaration) string {
	var lines []string
	for _, d := range declarations {
		lines = append(lines, describeDeclaration(d))
	}
	return strings.Join(lines, "\n")
}

// describeCode writes the statements that are left for the next step as
// SCOPE: STATEMENT.
func describeCode(code []scopedStatement) string {
	var lines []string
	for _, c := range code {
		lines = append(lines, strings.Join(c.Scope, "/")+": "+describe(c.statement))
	}
	return strings.Join(lines, "\n")
}

type parseCase struct {
	name, source string
	want         []string
	diagnostics  []string
	code         []string // not compared if nil
}

// checkParseFree parses fully free code. The line **FREE is added, so the code
// starts on line 2.
func checkParseFree(t *testing.T, tests []parseCase) {
	t.Helper()
	for i := range tests {
		tests[i].source = freeLine + tests[i].source
	}
	checkParse(t, tests)
}

func checkParse(t *testing.T, tests []parseCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := parse("a.rpgle", tt.source)
			unit := Parse(sourceFile("a.rpgle"), tt.source)
			checkUnit(t, tt.source, unit)
			if got, want := describeDeclarations(unit.Declarations), strings.Join(tt.want, "\n"); got != want {
				t.Errorf("source\n%s\ngot\n%s\nwant\n%s", tt.source, got, want)
			}
			if got, want := describeDiagnostics(unit.Diagnostics), strings.Join(tt.diagnostics, "\n"); got != want {
				t.Errorf("source\n%s\ngot diagnostics\n%s\nwant\n%s", tt.source, got, want)
			}
			if got, want := describeCode(p.code), strings.Join(tt.code, "\n"); tt.code != nil && got != want {
				t.Errorf("source\n%s\ngot code\n%s\nwant\n%s", tt.source, got, want)
			}
		})
	}
}

// checkUnit checks what must be true for the result of any text, also for what
// it means inside a declaration of another file.
func checkUnit(t testing.TB, text string, unit model.ParsedUnit) {
	t.Helper()
	includes := func(unit *model.ParsedUnit) (locations []model.SourceLocation) {
		for _, r := range unit.References {
			if r.Type == model.DependencyIncludes {
				locations = append(locations, r.Location)
			}
		}
		return locations
	}
	// A procedure never belongs to the declaration around the file.
	procedures := func(unit *model.ParsedUnit) (found []string) {
		for _, d := range unit.Declarations {
			if d.Kind == model.DeclarationProcedure {
				external := "local"
				if d.LinkageName != nil {
					external = fmt.Sprint(*d.Linkage, *d.LinkageName)
				}
				found = append(found, fmt.Sprint(d.Name, d.Location, external))
			}
		}
		return found
	}
	if (unit.AsSubfields == nil) != (unit.AsParameters == nil) || unit.AsSubfields != nil && unit.AsConstants == nil {
		t.Fatalf("%q: the file is not read at all places", text)
	}
	for _, inside := range []*model.ParsedUnit{unit.AsSubfields, unit.AsParameters, unit.AsConstants} {
		if inside == nil {
			continue
		}
		if inside.AsSubfields != nil || !slices.Equal(includes(inside), includes(&unit)) || !slices.Equal(procedures(inside), procedures(&unit)) {
			t.Fatalf("%q: the results for different places contradict each other", text)
		}
		checkUnit(t, text, *inside)
	}
	lines := strings.Count(text, "\n") + 1
	checkLocation := func(what string, location model.SourceLocation) {
		if location.File != unit.Path || location.StartLine < 1 || location.EndLine < location.StartLine || location.EndLine > lines {
			t.Fatalf("%q: %s has the location %+v", text, what, location)
		}
	}
	if unit.Declarations == nil || unit.References == nil || unit.Diagnostics == nil {
		t.Fatalf("%q: a list is nil", text)
	}
	if unit.CopybookOnly != (lexer.DetectFormat(text) == lexer.FormatColumnLimited) {
		t.Fatalf("%q: CopybookOnly is %t", text, unit.CopybookOnly)
	}

	blocks := map[int][]model.Branch{}
	for i, b := range unit.Branches {
		number := i + 1
		// The branch around the block is the last one before it that has not ended.
		around := 0
		for outer := range b.Block - 1 {
			if unit.Branches[outer].Last >= number {
				around = outer + 1
			}
		}
		isFirst, isNext := b.Block == number, false
		if before := blocks[b.Block]; len(before) > 0 {
			isNext = before[len(before)-1].Last == i && before[0].Alternatives == b.Alternatives
		}
		if b.Last < number || b.Last > len(unit.Branches) || b.Around != around || isFirst == isNext {
			t.Fatalf("%q: got the branches %+v", text, unit.Branches)
		}
		blocks[b.Block] = append(blocks[b.Block], b)
	}
	for _, block := range blocks {
		if count := block[0].Alternatives; count != 0 && (count != len(block) || count < 2) {
			t.Fatalf("%q: got the branches %+v", text, unit.Branches)
		}
	}

	// Names of everything that can own a declaration.
	owners := map[string]bool{"": true}
	line := 0
	for i, d := range unit.Declarations {
		what := describeDeclaration(d)
		checkLocation(what, d.Location)
		if d.Owner < 0 || d.Owner > i || !slices.Equal(d.Scope, scopeInside(unit, d.Owner)) {
			t.Fatalf("%q: %s has the owner %d", text, what, d.Owner)
		}
		if d.Branch < 0 || d.Branch > len(unit.Branches) || d.Branch > 0 && d.Kind != model.DeclarationFile {
			t.Fatalf("%q: %s has the branch %d", text, what, d.Branch)
		}
		if d.Location.StartLine < line {
			t.Fatalf("%q: %s is not in the order of the source", text, what)
		}
		line = d.Location.StartLine
		if d.Name == "" || d.Name != strings.ToUpper(d.Name) || strings.ContainsAny(d.Name, " \n.") {
			t.Fatalf("%q: %s has a wrong name", text, what)
		}
		if d.Scope == nil || !owners[strings.Join(d.Scope, "/")] {
			t.Fatalf("%q: %s has an unknown owner", text, what)
		}
		isVariable := d.Kind == model.DeclarationVariable
		if isVariable != (d.VariableKind != nil) || !isVariable && d.DataType != nil ||
			(d.Value != nil || d.MayBeCall) && *d.VariableKind != model.VariableKindConstant ||
			(d.Linkage != nil) != (d.LinkageName != nil) || isVariable && d.Linkage != nil ||
			d.Kind == model.DeclarationPrototype && d.Linkage == nil ||
			d.Kind == model.DeclarationProcedure && d.Linkage != nil && *d.Linkage != model.LinkageProcedure {
			t.Fatalf("%q: the fields of %s do not fit", text, what)
		}
		isStructure := isVariable && *d.VariableKind == model.VariableKindDataStructure
		isNested := isStructure && d.Owner > 0 && unit.Declarations[d.Owner-1].Kind == model.DeclarationVariable
		if d.Qualified && !isStructure || isNested && !d.Qualified {
			t.Fatalf("%q: %s has the wrong value Qualified %t", text, what, d.Qualified)
		}
		if d.DataType != nil && (*d.DataType == "" || strings.Contains(*d.DataType, "\n")) {
			t.Fatalf("%q: %s has a wrong type", text, what)
		}
		if d.Value != nil && (d.Value.Kind != model.NameLiteral || d.Value.Qualifier != nil) {
			t.Fatalf("%q: %s has a wrong value", text, what)
		}
		if name := d.LinkageName; name != nil && (name.Text == "" || name.Qualifier != nil && (name.Kind != model.NameLiteral || *name.Qualifier == "")) {
			t.Fatalf("%q: %s has a wrong name expression", text, what)
		}
		if d.Kind == model.DeclarationFile && (d.LinkageName != nil || len(d.Scope) > 1 || d.Owner > 0 && unit.Declarations[d.Owner-1].Kind != model.DeclarationProcedure) {
			t.Fatalf("%q: %s has wrong fields", text, what)
		}
		if d.Kind == model.DeclarationProcedure || isVariable && *d.VariableKind == model.VariableKindDataStructure {
			owners[strings.Join(append(append([]string{}, d.Scope...), d.Name), "/")] = true
		}
	}

	checkDepths(t, text, unit)
	for _, r := range unit.References {
		checkLocation(describeReference(r), r.Location)
	}
	checkReferences(t, text, unit)

	line = 0
	for _, d := range unit.Diagnostics {
		if d.ID != "" || d.FileID != model.FileID(unit.Path) || d.Location == nil {
			t.Fatalf("%q: wrong diagnostic %+v", text, d)
		}
		checkLocation(string(d.Code), *d.Location)
		if d.Location.StartLine < line {
			t.Fatalf("%q: diagnostics are not sorted", text)
		}
		line = d.Location.StartLine
	}
}

// checkDepths compares the depths with the data structures that own each other.
// Those without a name own nothing, so a depth can be larger.
func checkDepths(t testing.TB, text string, unit model.ParsedUnit) {
	t.Helper()
	isStructure := func(d model.Declaration) bool {
		return d.VariableKind != nil && *d.VariableKind == model.VariableKindDataStructure
	}
	around := func(number int) (count int, inProcedure bool) {
		for ; number > 0; number = unit.Declarations[number-1].Owner {
			if isStructure(unit.Declarations[number-1]) {
				count++
			}
			inProcedure = inProcedure || unit.Declarations[number-1].Kind == model.DeclarationProcedure
		}
		return count, inProcedure
	}
	hasUnnamed := strings.Contains(strings.ToLower(text), "*n") || len(unit.Diagnostics) > 0
	listed := map[model.Structure]bool{}
	for i, s := range unit.Structures {
		if s.Depth < 1 || s.Depth > model.MaxNesting+1 || i > 0 && s.Location.StartLine < unit.Structures[i-1].Location.StartLine {
			t.Fatalf("%q: wrong structure %+v", text, s)
		}
		listed[s] = true
	}
	for i, d := range unit.Declarations {
		count, inProcedure := around(i + 1)
		isField := isStructure(d) || d.VariableKind != nil && *d.VariableKind == model.VariableKindSubfield
		if !isField && d.Depth != 0 || isField && (d.Depth < count || d.Depth > model.MaxNesting || !hasUnnamed && d.Depth != count) {
			t.Fatalf("%q: %s has the depth %d", text, describeDeclaration(d), d.Depth)
		}
		if isStructure(d) && len(unit.Diagnostics) == 0 && listed[model.Structure{Location: d.Location, Depth: d.Depth}] == inProcedure {
			t.Fatalf("%q: %s in the list of structures: %t", text, describeDeclaration(d), !inProcedure)
		}
	}
	for _, r := range unit.References {
		count, _ := around(r.Declaration)
		isTable := r.Type == model.DependencyReferences && r.TargetKind == model.TargetTable
		if r.Depth < count || r.Depth > model.MaxNesting+1 || r.Depth > 0 && !isTable && r.Type != model.DependencyIncludes || !hasUnnamed && r.Depth != count {
			t.Fatalf("%q: %s has the depth %d", text, describeReference(r), r.Depth)
		}
	}
}

// scopeInside returns the scope of what the declaration with the given number
// contains.
func scopeInside(unit model.ParsedUnit, number int) []string {
	if number == 0 {
		return []string{}
	}
	d := unit.Declarations[number-1]
	return append(slices.Clone(d.Scope), d.Name)
}

func TestParse(t *testing.T) {
	unit := Parse(sourceFile("lib/ORDER.rpgle"), "**FREE\ndcl-s total int(10)\nrealCall();\ndcl-s id int(10);")
	checkUnit(t, "**FREE\n\n\n", unit)
	if unit.Path != "lib/ORDER.rpgle" || unit.CopybookOnly {
		t.Errorf("got %+v", unit)
	}
	if got, want := describeDeclarations(unit.Declarations), "VARIABLE ID int(10) @4-4"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got, want := describeDiagnostics(unit.Diagnostics), "SYNTAX_ERROR@2-2 "+missingSemicolon; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	for _, text := range []string{"", freeLine, "\n\n", "**FREE\n;\n;"} {
		empty := model.ParsedUnit{Path: "a", Declarations: []model.Declaration{}, References: []model.Reference{},
			Diagnostics: []model.Diagnostic{}, CopybookOnly: !strings.HasPrefix(text, freeLine)}
		if got := Parse(sourceFile("a"), text); !reflect.DeepEqual(got, empty) {
			t.Errorf("%q: got %+v", text, got)
		}
	}
}

// Everything that is not a declaration is kept with its scope for the next
// step of the parser.
func TestOtherStatements(t *testing.T) {
	checkParseFree(t, []parseCase{{
		"scopes of code", "ctl-opt main(a);\ndcl-f ORDERS workstn;\nx = 1;\ndcl-proc a;\n  dcl-f RATES printer;\n  exec sql commit;\n  y = 1;\n  on-error;\nend-proc;\nz = 1;",
		[]string{"FILE ORDERS @3-3", "PROCEDURE A @5-10", "FILE A/RATES @6-6"}, nil,
		[]string{": RPG@2-2 ctl-opt main ( a ) ;", ": RPG@4-4 x = 1 ;",
			"A: RPG@8-8 y = 1 ;", "A: RPG@9-9 on-error ;", ": RPG@11-11 z = 1 ;"},
	}, {
		"damaged code is left out", "x = (1;\ny = 1;", nil, []string{"SYNTAX_ERROR@2-2 " + missingParenthesis}, []string{": RPG@3-3 y = 1 ;"},
	}, {
		"enumeration", "dcl-enum sizes qualified;\n  tiny -1;\n  dcl-c big 'B';\nend-enum sizes;\ndcl-enum other end-enum;\ndcl-s id int(10);",
		[]string{"VARIABLE ID int(10) @7-7"}, []string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedEnumeration, "UNSUPPORTED_SYNTAX@6-6 " + unsupportedEnumeration}, []string{""},
	}, {
		"damaged enumeration", "dcl-enum sizes qualified);\n  tiny 1;\nreturn;", nil, []string{"SYNTAX_ERROR@2-2 " + missingOpening}, []string{": RPG@4-4 return ;"},
	}, {
		"enumeration without an end", "dcl-enum sizes;\n  tiny 1;\nx = 1;", nil,
		[]string{"UNSUPPORTED_SYNTAX@2-2 " + unsupportedEnumeration, "SYNTAX_ERROR@2-2 The enumeration has no end-enum."}, []string{": RPG@4-4 x = 1 ;"},
	}})
}

func TestParseColumnLimited(t *testing.T) {
	const free = "Only declarations in free form are supported in column-limited files."
	const fixed = "Fixed-format code is not supported."
	checkParse(t, []parseCase{{
		"supported declarations",
		"      * comment\n      /copy A\n       dcl-s id int(10);\n       dcl-c MAX 10;\n       dcl-ds row qualified;\n         a char(1);\n         dcl-subf b char(2);\n       end-ds;\n" +
			"       dcl-pr send extpgm('SEND');\n         dcl-parm read char(1);\n       end-pr;\n     D a\n      /include B",
		[]string{"VARIABLE ID int(10) @3-3", "CONSTANT MAX @4-4", "DATA_STRUCTURE ROW @5-5", "SUBFIELD ROW/A char(1) @6-6", "SUBFIELD ROW/B char(2) @7-7", "PROTOTYPE SEND -> PROGRAM LITERAL(SEND) @9-9"},
		[]string{"UNSUPPORTED_SYNTAX@12-12 " + fixed}, []string{""},
	}, {
		"free-form code joins fixed-format lines",
		"     D a\n       x = 1;\n       dcl-pi *n;\n         id int(10);\n       end-pi;\n     C b\n       exec sql commit;\n\n       return;\n       dcl-s id int(10);\n       ctl-opt nomain;\n       dcl-f A;\n     D c",
		[]string{"VARIABLE ID int(10) @10-10"},
		[]string{"UNSUPPORTED_SYNTAX@1-7 " + free, "UNSUPPORTED_SYNTAX@9-9 " + free, "UNSUPPORTED_SYNTAX@11-13 " + free}, []string{""},
	}, {
		"damaged code that is not supported is reported once",
		"       x = (1;\n     D a\n       y = ??;\n\n       dcl-s id int(10;\n       dcl-proc a\n       dcl-s b ind;",
		[]string{"VARIABLE B ind @7-7"},
		[]string{"UNSUPPORTED_SYNTAX@1-3 " + free, "SYNTAX_ERROR@5-5 " + missingParenthesis, "UNSUPPORTED_SYNTAX@6-6 " + free}, nil,
	}, {
		"procedures", "       dcl-proc a;\n         dcl-s b ind;\n       end-proc;", []string{"VARIABLE B ind @2-2"},
		[]string{"UNSUPPORTED_SYNTAX@1-1 " + free, "UNSUPPORTED_SYNTAX@3-3 " + free}, nil,
	}, {
		"unsupported lines end a declaration", "       dcl-pr a;\n     D b\n         c int(10);\n       end-pr;\n       dcl-ds d;\n         e = 1;", []string{"PROTOTYPE A -> PROCEDURE LITERAL(A) @1-1", "DATA_STRUCTURE D @5-5"},
		[]string{"SYNTAX_ERROR@1-1 The prototype has no end-pr.", "UNSUPPORTED_SYNTAX@2-3 " + free, "SYNTAX_ERROR@4-4 The prototype has no start.",
			"SYNTAX_ERROR@5-5 The data structure has no end-ds.", "UNSUPPORTED_SYNTAX@6-6 " + free}, nil,
	}, {
		"call after a missing semicolon", "       dcl-s a packed(11:2)\n       realCall();\n       dcl-s b ind;", []string{"VARIABLE B ind @3-3"},
		[]string{"SYNTAX_ERROR@1-1 " + missingSemicolon, "UNSUPPORTED_SYNTAX@2-2 " + free}, nil,
	}, {
		"conditional compilation", "      /if defined(A)\n     D a\n      /endif\n       x = 1;", nil,
		[]string{"CONDITIONAL_COMPILATION@1-1 Conditional compilation directives are not evaluated. All branches are analyzed.",
			"UNSUPPORTED_SYNTAX@2-2 " + fixed, "UNSUPPORTED_SYNTAX@4-4 " + free}, nil,
	}, {
		"ignored columns", "abcde  dcl-s id" + strings.Repeat(" ", 65) + "ignored\nabcde    char(3);", []string{"VARIABLE ID char(3) @1-2"}, nil, nil,
	}})
}
