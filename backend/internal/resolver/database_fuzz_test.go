package resolver

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// simpleTable is a name of a table in the simple version of the resolver.
type simpleTable struct{ schema, name string }

func (t simpleTable) id() string { return strings.TrimPrefix(t.schema+"."+t.name, ".") }

func (t simpleTable) expression() model.NameExpression { return literal(t.schema, t.name) }

// simpleUse is a reference that counts.
type simpleUse struct {
	source, place string
	use           model.DependencyType
	all           bool
	column        string        // empty for a table
	tables        []simpleTable // one, or the candidates of a column

	symbol    string              // contains the name of a file
	constants []map[string]string // where to look for it: in the procedure, in the file
	problem   string              // instead of a table
}

// readSymbol finds the table that a symbol stands for. The order of the
// declarations does not matter, so this comes after all of them.
func (u *simpleUse) readSymbol() {
	if u.symbol == "" {
		return
	}
	value := u.constants[0][u.symbol]
	if value == "" {
		value = u.constants[1][u.symbol]
	}
	switch value {
	case "":
		u.problem = "UNKNOWN_SYMBOL"
	case "?":
		u.problem = "DYNAMIC_FILE"
	case "L/T(M)":
		u.problem = "UNSUPPORTED_SYNTAX"
	default:
		u.tables = []simpleTable{map[string]simpleTable{"T": {"", "T"}, "L/T": {"L", "T"}, "*LIBL/U": {"", "U"}, " M / U ": {"M", "U"}}[value]}
	}
}

// FuzzDatabase compares the result for small projects with that of a simple
// version, which goes through all references for each reference and remembers
// nothing.
func FuzzDatabase(f *testing.F) {
	f.Add([]byte{2, 0, 0, 0, 0, 1, 1, 0, 0, 1, 1, 0, 2, 2, 0, 3, 1, 1, 0, 0, 1, 2})
	f.Add([]byte("a program with some tables, columns and constants"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650 0101020305081321"))
	f.Add([]byte{3, 5, 1, 1, 5, 2, 5, 2, 5, 1, 4, 0, 1, 2, 3, 4, 5, 0, 1, 2, 3, 4, 5, 5, 4, 3, 2, 1, 0, 2, 4, 1, 3, 5, 0, 3, 3, 3, 1, 2, 2, 1, 1, 4, 4, 0, 1, 0, 2})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 0 && len(program) <= 200 {
			checkSimpleDatabase(t, program)
		}
	})
}

func TestDatabaseOfRandomProjects(t *testing.T) {
	repeated, exact := 0, 0
	randomPrograms(8, 10_000, 200, func(program []byte) {
		a, b := checkSimpleDatabase(t, program)
		repeated, exact = repeated+a, exact+b
	})
	if min(repeated, exact) < 1000 {
		t.Errorf("the projects are too simple: %d and %d", repeated, exact)
	}
}

// checkSimpleDatabase returns how often a line reads a column of a table again
// together with other tables, and how often a dependency is exact although the
// same line also has an ambiguous reference to its target.
func checkSimpleDatabase(t *testing.T, program []byte) (repeated, exact int) {
	take := func(count int) int {
		if len(program) == 0 {
			return 0
		}
		b := program[0]
		program = program[1:]
		return int(b) % count
	}
	takeTable := func() simpleTable {
		return simpleTable{[]string{"", "", "L", "M"}[take(4)], []string{"T", "U", "t"}[take(3)]}
	}
	types := []model.DependencyType{model.DependencyReads, model.DependencyWrites, model.DependencyUpdates, model.DependencyReferences}

	var sources []Source
	var uses []simpleUse
	for i := range 1 + take(3) {
		file := newFile(fmt.Sprintf("P%d.rpgle", i))
		owner, source, isUsed := 0, fmt.Sprintf("program:P%d", i), true
		procedures, taken := map[string]bool{}, map[string]bool{}
		global := map[string]string{} // values of constants at file level; "?" for a variable
		constants := global           // of the current procedure
		pool := []simpleTable{takeTable(), takeTable(), takeTable()}
		var shared []model.NameExpression
		for _, table := range pool {
			shared = append(shared, table.expression())
		}
		for len(program) > 0 && take(12) > 0 {
			reference := model.Reference{Type: types[take(len(types))], TargetKind: model.TargetTable, Owner: owner}
			if owner > 0 {
				reference.Scope = []string{file.Unit.Declarations[owner-1].Name}
			}
			use := simpleUse{source: source, use: reference.Type}
			counts := isUsed
			switch take(10) {
			case 0: // a new procedure, which can be a duplicate
				name := []string{"A", "B"}[take(2)]
				owner = file.add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: name})
				source, isUsed = fmt.Sprintf("procedure:P%d.%s", i, name), !procedures[name]
				procedures[name], constants = true, map[string]string{}
				continue
			case 1: // a constant or variable, unless the name is taken
				name, value := []string{"X", "Y"}[take(2)], []string{"?", "T", "L/T", "*LIBL/U", "L/T(M)", " M / U "}[take(6)]
				if constants[name] != "" {
					continue
				}
				if value == "?" {
					file.variable(owner, name, model.VariableKindVariable)
				} else {
					file.textConstant(owner, name, value)
				}
				constants[name] = value
				continue
			case 2: // a table
				table := takeTable()
				reference.Name, reference.AllColumns = table.expression(), take(2) == 0
				use.tables = []simpleTable{table}
			case 3, 7, 8, 9: // a column of some tables
				from := take(3)
				to := from + 1 + take(3-from)
				reference.TargetKind, reference.CandidateTables = model.TargetColumn, shared[from:to]
				if take(2) == 1 { // the same tables, but another list
					reference.CandidateTables = slices.Clone(shared[from:to])
					slices.Reverse(reference.CandidateTables)
				}
				use.column, use.tables = []string{"C", "D"}[take(2)], pool[from:to]
				reference.Name = literal("", use.column)
			case 4: // a structure with a table, which can be a duplicate
				name, table := []string{"R", "S"}[take(2)], takeTable()
				key := fmt.Sprintf("%d %s", owner, name)
				counts = isUsed && !taken[key]
				taken[key] = true
				reference.Declaration = file.variable(owner, name, model.VariableKindDataStructure)
				reference.Name = table.expression()
				use.tables = []simpleTable{table}
			case 5: // a file whose name is in a symbol
				use.symbol = []string{"X", "Y", "Z"}[take(3)]
				reference.Name = model.NameExpression{Kind: model.NameSymbol, Text: use.symbol}
				use.constants = []map[string]string{constants, global}
			case 6: // a native file, which can be a duplicate, but not of a structure or a symbol
				name, table := []string{"R", "X"}[take(2)], takeTable()
				key := fmt.Sprintf("%d file %s", owner, name)
				counts = isUsed && !taken[key]
				taken[key] = true
				reference.Declaration = file.add(owner, model.Declaration{Kind: model.DeclarationFile, Name: name})
				reference.Name, reference.AllColumns = table.expression(), true
				use.tables = []simpleTable{table}
			}
			line := 1 + take(2)
			use.place, use.all = fmt.Sprintf("P%d:%d", i, line), reference.AllColumns
			reference.Location = model.SourceLocation{File: file.Unit.Path, StartLine: line, EndLine: line}
			file.Unit.References = append(file.Unit.References, reference)
			if counts {
				uses = append(uses, use)
			}
		}
		sources = append(sources, file.Source)
	}
	for i := range uses {
		uses[i].readSymbol()
	}

	result := database(t, sources...)
	var got, want []string
	for _, d := range result.Dependencies {
		place := fmt.Sprintf("%s:%d", strings.TrimSuffix(d.Evidence.File, ".rpgle"), d.Evidence.StartLine)
		got = append(got, fmt.Sprintf("%s %s %s %s %s %t", place, d.Source, d.Type, d.Target, d.Resolution, d.AllColumns))
	}
	for _, d := range result.Diagnostics {
		_, name, _ := strings.Cut(d.Message, "\"")
		name, _, _ = strings.Cut(name, "\"")
		if d.Code == model.DiagnosticAmbiguousReference {
			_, count, _ := strings.Cut(d.Message, "\" ")
			name += " " + strings.Trim(count[:strings.Index(count, " table")], "abcdefghijklmnopqrstuvwxyz ")
		}
		got = append(got, fmt.Sprintf("%s:%d %s %s", strings.TrimSuffix(d.Location.File, ".rpgle"), d.Location.StartLine, d.Code, name))
	}
	for _, table := range result.Tables {
		got = append(got, table.ID)
	}
	for _, column := range result.Columns {
		got = append(got, column.ID)
	}
	want = simpleDatabase(uses)
	// The lines do not say which tables are meant, so two of them can be equal.
	slices.Sort(got)
	got = slices.Compact(got)
	if !slices.Equal(got, want) {
		t.Fatalf("uses %+v\ngot\n%s\nwant\n%s", uses, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return countRepeated(uses)
}

func countRepeated(uses []simpleUse) (repeated, exact int) {
	type target struct {
		source, place, column string
		use                   model.DependencyType
		table                 simpleTable
	}
	sizes := map[target]int{}
	for _, u := range uses {
		for _, table := range u.tables {
			at := target{u.source, u.place, u.column, u.use, table}
			if before := sizes[at]; before > 1 && len(u.tables) > 1 {
				repeated++
			} else if before > 0 && before != len(u.tables) {
				exact++
			}
			sizes[at] = max(sizes[at], len(u.tables))
		}
	}
	return repeated, exact
}

// simpleDatabase returns the expected lines, sorted and without repetitions.
func simpleDatabase(uses []simpleUse) []string {
	tables := map[simpleTable]bool{}
	for _, use := range uses {
		for _, table := range use.tables {
			tables[table] = true
		}
	}
	lines := map[string]bool{}
	type found struct{ exact, all bool }
	dependencies := map[string]found{}
	for table := range tables {
		lines["table:"+table.id()] = true
	}
	for _, use := range uses {
		if use.problem != "" {
			lines[fmt.Sprintf("%s %s %s", use.place, use.problem, use.symbol)] = true
			continue
		}
		targets := map[string]bool{}
		for _, named := range use.tables {
			for table := range tables {
				if table == named || named.schema == "" && table.name == named.name {
					target := "table:" + table.id()
					if use.column != "" {
						target = "column:" + table.id() + "." + use.column
						lines[target] = true
					}
					targets[target] = true
				}
			}
		}
		for target := range targets {
			key := fmt.Sprintf("%s %s %s %s", use.place, use.source, use.use, target)
			before := dependencies[key]
			dependencies[key] = found{before.exact || len(targets) == 1, before.all || use.all}
		}
		if len(targets) > 1 {
			name := cmp.Or(use.column, use.tables[0].name)
			lines[fmt.Sprintf("%s AMBIGUOUS_REFERENCE %s %d", use.place, name, len(targets))] = true
		}
	}
	for key, d := range dependencies {
		resolution := "AMBIGUOUS"
		if d.exact {
			resolution = "EXACT"
		}
		lines[fmt.Sprintf("%s %s %t", key, resolution, d.all)] = true
	}
	var sorted []string
	for line := range lines {
		sorted = append(sorted, line)
	}
	slices.Sort(sorted)
	return sorted
}

// FuzzFileNames checks that a text means the same table, or gives the same
// diagnostic, in a literal and in a constant.
func FuzzFileNames(f *testing.F) {
	for _, text := range []string{"T", "LIB/T", "*libl/T", " LIB / T ", "", " ", "/", "A/B/C", "/T", "LIB/T(M)", "a'b", "größe/表", "*CURLIB/T", "A.B"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) > 100 || strings.ContainsAny(text, "\r\n") {
			return
		}
		quoted := "'" + strings.ReplaceAll(text, "'", "''") + "'"
		meaning := func(code string) string {
			file := source("A.rpgle", code)
			result := database(t, file)
			text := toJSON(t, result.Tables)
			for _, d := range slices.Concat(file.Unit.Diagnostics, result.Diagnostics) {
				text += " " + string(d.Code)
			}
			return text
		}
		literal, constant := meaning("dcl-ds r extname("+quoted+") end-ds;"), meaning("dcl-ds r extname(NAME) end-ds;\ndcl-c NAME "+quoted+";")
		if literal != constant {
			t.Fatalf("%q: the literal means %s, the constant %s", text, literal, constant)
		}
	})
}

// FuzzDatabaseSources checks with any source text that all steps fit
// together. The rest is checked by database.
func FuzzDatabaseSources(f *testing.F) {
	f.Add("dcl-f A extfile(target);\n/copy b.rpgleinc\nexec sql select X, B.Y into :x, :y from A join S.B on A.Z = B.Z;", "dcl-c target 'LIB/A';\ndcl-ds row extname('A') end-ds;\ndcl-ds row extname('X/A') end-ds;")
	f.Add("dcl-proc p; exec sql delete from T where A = 1; end-proc;\ndcl-proc p; exec sql delete from L.T; end-proc;", "exec sql insert into T select * from L.T;\ndcl-f F disk(80) extfile(n.m);")
	f.Add("dcl-proc;\nexec sql update T set A = 1;\nend-proc;\ndcl-ds a qualified; dcl-ds *n extname(b) end-ds; end-ds;", "exec sql select \"a.b\" into :c from \"d\".\"e\" cross join T f;\ndcl-c b '*LIBL/T(M)';")
	f.Fuzz(func(t *testing.T, first, second string) {
		if len(first)+len(second) < 2000 {
			database(t, source("a.rpgle", first), source("b.rpgleinc", second), source("c/a.rpgle", second))
		}
	})
}
