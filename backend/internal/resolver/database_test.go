package resolver

import (
	"fmt"
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// database resolves the tables and columns of a project and checks what must
// be true for any project: the input is not changed, a repetition and another
// order of the files give the same result, all identifiers are correct and
// unique, and every entity is used.
func database(t testing.TB, sources ...Source) *Database {
	t.Helper()
	files := resolvedFiles(t, sources)
	entities, err := BuildEntities(files)
	if err != nil {
		t.Fatal(err)
	}
	candidates := func() string {
		text := ""
		for _, file := range files.Files {
			if file.Unit != nil {
				for _, r := range file.Unit.References {
					list := r.CandidateTables
					text += toJSON(t, list[:cap(list)]) // nothing is written behind the list
				}
			}
		}
		return text
	}
	before := toJSON(t, files) + toJSON(t, entities) + candidates()
	result := ResolveDatabase(files, entities)
	text := toJSON(t, result)
	if toJSON(t, ResolveDatabase(files, entities)) != text {
		t.Fatal("the second result is different")
	}
	if toJSON(t, files)+toJSON(t, entities)+candidates() != before {
		t.Fatal("the input was changed")
	}
	shuffled := slices.Clone(sources)
	rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	otherFiles := resolvedFiles(t, shuffled)
	otherEntities, _ := BuildEntities(otherFiles)
	if other := ResolveDatabase(otherFiles, otherEntities); toJSON(t, other) != text {
		t.Fatalf("the order of the files changes the result:\n%s\n%s", describeDatabase(result), describeDatabase(other))
	}

	known := map[string]bool{}
	for _, file := range files.Files {
		known[file.ID] = file.Role != nil && *file.Role == model.SourceRoleCopybook
	}
	for _, p := range entities.Programs {
		known[p.ID] = true
	}
	for _, p := range entities.Procedures {
		known[p.ID] = true
	}
	tables, used := map[string]model.DatabaseTable{}, map[string]bool{}
	for i, table := range result.Tables {
		if table.ID != model.TableID(table.Schema, table.Name) || i > 0 && result.Tables[i-1].ID >= table.ID {
			t.Fatalf("wrong table %s", toJSON(t, table))
		}
		tables[table.ID] = table
	}
	columns := map[string]bool{}
	for i, column := range result.Columns {
		table, found := tables[column.TableID]
		if !found || column.ID != model.ColumnID(table.Schema, table.Name, column.Name) || i > 0 && result.Columns[i-1].ID >= column.ID {
			t.Fatalf("wrong column %s", toJSON(t, column))
		}
		columns[column.ID], used[column.TableID] = true, true
	}
	seen := map[model.Dependency]bool{}
	for _, d := range result.Dependencies {
		key := d
		key.Resolution, key.AllColumns = "", false
		_, isTable := tables[d.Target]
		if seen[key] || !known[d.Source] || !isTable && !columns[d.Target] || d.ID != "" || d.AllColumns && !isTable || columns[d.Target] && d.Type == model.DependencyDeletes ||
			d.Type == model.DependencyCalls || d.Type == model.DependencyIncludes || d.Resolution != model.ResolutionExact && d.Resolution != model.ResolutionAmbiguous {
			t.Fatalf("wrong dependency %+v\n%s", d, describeDatabase(result))
		}
		seen[key], used[d.Target] = true, true
	}
	if len(used) != len(tables)+len(columns) {
		t.Fatalf("%d entities are used, but there are %d tables and %d columns", len(used), len(tables), len(columns))
	}
	problems := map[string]bool{}
	for _, d := range result.Diagnostics {
		key := toJSON(t, d)
		if problems[key] || d.ID != "" || d.Location == nil || d.FileID != model.FileID(d.Location.File) {
			t.Fatalf("wrong diagnostic %s", key)
		}
		problems[key] = true
	}
	return result
}

// describeDatabase returns one line for each dependency and then one for each
// diagnostic. A star stands for all columns.
func describeDatabase(d *Database) string {
	var lines []string
	for _, d := range d.Dependencies {
		line := fmt.Sprintf("%s:%d %s %s %s %s", path.Base(d.Evidence.File), d.Evidence.StartLine, d.Source, d.Type, d.Target, d.Resolution)
		if d.AllColumns {
			line += " *"
		}
		lines = append(lines, line)
	}
	for _, d := range d.Diagnostics {
		lines = append(lines, fmt.Sprintf("%s:%d %s", path.Base(d.Location.File), d.Location.StartLine, d.Code))
	}
	return strings.Join(lines, "\n")
}

type databaseCase struct {
	name    string
	sources []Source
	want    string
}

func checkDatabase(t *testing.T, tests []databaseCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describeDatabase(database(t, tt.sources...)); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestTables(t *testing.T) {
	checkDatabase(t, []databaseCase{
		{"nothing", a("dcl-s CUSTOMERS ind;\na();\nexec sql commit;\n/copy b.rpgleinc", source("b.rpgleinc", "")), ""},
		{"names", a("exec sql delete from CUSTOMERS;\nexec sql delete from SALES.ORDERS;\nexec sql delete from sales/orders;\nexec sql delete from \"Sales\".\"Customers\";\nexec sql delete from \"SALES.ORDERS\";\ndcl-f F extfile('*LIBL/CUSTOMERS');"),
			`A.rpgle:2 program:A DELETES table:CUSTOMERS EXACT
A.rpgle:3 program:A DELETES table:SALES.ORDERS EXACT
A.rpgle:4 program:A DELETES table:SALES.ORDERS EXACT
A.rpgle:5 program:A DELETES table:Sales.Customers EXACT
A.rpgle:6 program:A DELETES table:SALES%2EORDERS EXACT
A.rpgle:7 program:A REFERENCES table:F EXACT *
A.rpgle:7 program:A REFERENCES table:CUSTOMERS EXACT *`},
		{"special characters", a("exec sql delete from \"Größe %\".\"a@b:c.d\";\nexec sql delete from 表;\nexec sql delete from \"A%2EB\";"),
			"A.rpgle:2 program:A DELETES table:Größe %25.a%40b%3Ac%2Ed EXACT\nA.rpgle:3 program:A DELETES table:表 EXACT\nA.rpgle:4 program:A DELETES table:A%252EB EXACT"},
		{"types", a("exec sql insert into T values(1);\nexec sql update T set row = :r;\nexec sql select count(*) into :n from T;\nexec sql select * into :r from T;\nexec sql delete from T;"),
			"A.rpgle:2 program:A WRITES table:T EXACT *\nA.rpgle:3 program:A UPDATES table:T EXACT *\nA.rpgle:4 program:A READS table:T EXACT\nA.rpgle:5 program:A READS table:T EXACT *\nA.rpgle:6 program:A DELETES table:T EXACT"},
		{"sources", append(a("dcl-proc p;\nexec sql delete from T;\nend-proc;\nexec sql delete from T;"), source("x/B.rpgle", "dcl-f T;"), source("y/B.rpgle", "dcl-f T;"), source("c.rpgleinc", "dcl-f T;\ndcl-proc q;\ndcl-ds r extname('T') end-ds;\nend-proc;")),
			`A.rpgle:3 procedure:A.P DELETES table:T EXACT
A.rpgle:5 program:A DELETES table:T EXACT
c.rpgleinc:2 file:c.rpgleinc REFERENCES table:T EXACT *
c.rpgleinc:4 procedure:@c.rpgleinc:Q REFERENCES table:T EXACT *
B.rpgle:2 program:B@x/B.rpgle REFERENCES table:T EXACT *
B.rpgle:2 program:B@y/B.rpgle REFERENCES table:T EXACT *`},
		{"files that are not analyzed", a("exec sql delete from T;", limited("OLD.rpgle"), failed("x.rpgle"), skipped("y.cbl")), "A.rpgle:2 program:A DELETES table:T EXACT"},
		{"unused code", a("dcl-proc p;\nend-proc;\ndcl-proc p;\ndcl-f F;\nexec sql delete from T;\nend-proc;\ndcl-proc;\nexec sql delete from U;\nend-proc;"), ""},

		// One statement with one table is one dependency.
		{"self-join", a("exec sql select A.* into :r from T A join T B on 1 = 1;"), "A.rpgle:2 program:A READS table:T EXACT *"},
		{"self-join in the other order", a("exec sql select B.* into :r from T A join T B on 1 = 1;"), "A.rpgle:2 program:A READS table:T EXACT *"},
		{"two statements in one line", a("exec sql delete from T; exec sql delete from T;\nexec sql delete from T;"), "A.rpgle:2 program:A DELETES table:T EXACT\nA.rpgle:3 program:A DELETES table:T EXACT"},
		{"two types in one line", a("exec sql delete from T; exec sql update T set row = :r;"), "A.rpgle:2 program:A DELETES table:T EXACT\nA.rpgle:2 program:A UPDATES table:T EXACT *"},
		{"two sources in one line", a("dcl-proc p; exec sql delete from T; end-proc; dcl-proc q; exec sql delete from T; end-proc;"), "A.rpgle:2 procedure:A.P DELETES table:T EXACT\nA.rpgle:2 procedure:A.Q DELETES table:T EXACT"},
	})
}

func TestAmbiguousTables(t *testing.T) {
	three := "exec sql select * from CUSTOMERS;\nexec sql select * from SALES.CUSTOMERS;\nexec sql select * from ARCHIVE.CUSTOMERS;"
	three = strings.ReplaceAll(three, " from", " into :r from")
	checkDatabase(t, []databaseCase{
		{"with and without a schema", a(three), `A.rpgle:2 program:A READS table:ARCHIVE.CUSTOMERS AMBIGUOUS *
A.rpgle:2 program:A READS table:CUSTOMERS AMBIGUOUS *
A.rpgle:2 program:A READS table:SALES.CUSTOMERS AMBIGUOUS *
A.rpgle:3 program:A READS table:SALES.CUSTOMERS EXACT *
A.rpgle:4 program:A READS table:ARCHIVE.CUSTOMERS EXACT *
A.rpgle:2 AMBIGUOUS_REFERENCE`},
		{"in other files", a("exec sql delete from T;\nexec sql delete from T;", source("B.rpgle", "dcl-f F extfile('LIB/T');"), source("C.rpgle", "exec sql delete from X.U;\nexec sql delete from \"t\";")), `A.rpgle:2 program:A DELETES table:LIB.T AMBIGUOUS
A.rpgle:2 program:A DELETES table:T AMBIGUOUS
A.rpgle:3 program:A DELETES table:LIB.T AMBIGUOUS
A.rpgle:3 program:A DELETES table:T AMBIGUOUS
B.rpgle:2 program:B REFERENCES table:F EXACT *
B.rpgle:2 program:B REFERENCES table:LIB.T EXACT *
C.rpgle:2 program:C DELETES table:X.U EXACT
C.rpgle:3 program:C DELETES table:t EXACT
A.rpgle:2 AMBIGUOUS_REFERENCE
A.rpgle:3 AMBIGUOUS_REFERENCE`},
		{"only with schemas", a("exec sql delete from A.T;\nexec sql delete from B.T;"), "A.rpgle:2 program:A DELETES table:A.T EXACT\nA.rpgle:3 program:A DELETES table:B.T EXACT"},
		{"name with a dot", a("exec sql delete from \"A.T\";\nexec sql delete from A.T;"), "A.rpgle:2 program:A DELETES table:A%2ET EXACT\nA.rpgle:3 program:A DELETES table:A.T EXACT"},
		{"native files", a("dcl-f T;\ndcl-ds r extname('LIB/T') end-ds;"), "A.rpgle:2 program:A REFERENCES table:LIB.T AMBIGUOUS *\nA.rpgle:2 program:A REFERENCES table:T AMBIGUOUS *\nA.rpgle:3 program:A REFERENCES table:LIB.T EXACT *\nA.rpgle:2 AMBIGUOUS_REFERENCE"},

		// The same target is exact and ambiguous in one statement.
		{"exact after ambiguous", a("dcl-f T extfile('LIB/T');"), "A.rpgle:2 program:A REFERENCES table:LIB.T EXACT *\nA.rpgle:2 program:A REFERENCES table:T AMBIGUOUS *\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
		{"ambiguous after exact", a("exec sql select B.* into :r from LIB.T A join T B on 1 = 1;"), "A.rpgle:2 program:A READS table:LIB.T EXACT *\nA.rpgle:2 program:A READS table:T AMBIGUOUS *\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
		{"twice in one statement", a("exec sql select * into :r from T A join T B on 1 = 1;\nexec sql delete from LIB.T;"), "A.rpgle:2 program:A READS table:LIB.T AMBIGUOUS *\nA.rpgle:2 program:A READS table:T AMBIGUOUS *\nA.rpgle:3 program:A DELETES table:LIB.T EXACT\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
		{"two tables in one statement", a("exec sql select * into :r from T join U on 1 = 1;\nexec sql delete from L.T;\nexec sql delete from L.U;"), `A.rpgle:2 program:A READS table:L.T AMBIGUOUS *
A.rpgle:2 program:A READS table:T AMBIGUOUS *
A.rpgle:2 program:A READS table:L.U AMBIGUOUS *
A.rpgle:2 program:A READS table:U AMBIGUOUS *
A.rpgle:3 program:A DELETES table:L.T EXACT
A.rpgle:4 program:A DELETES table:L.U EXACT
A.rpgle:2 AMBIGUOUS_REFERENCE
A.rpgle:2 AMBIGUOUS_REFERENCE`},

		// The same location, but not the same reference.
		{"two sources in one line", a("dcl-proc p; exec sql delete from T; end-proc; exec sql delete from T;\nexec sql delete from L.T;"), `A.rpgle:2 procedure:A.P DELETES table:L.T AMBIGUOUS
A.rpgle:2 procedure:A.P DELETES table:T AMBIGUOUS
A.rpgle:2 program:A DELETES table:L.T AMBIGUOUS
A.rpgle:2 program:A DELETES table:T AMBIGUOUS
A.rpgle:3 program:A DELETES table:L.T EXACT
A.rpgle:2 AMBIGUOUS_REFERENCE`},
		{"some and all columns in one line", a("exec sql select count(*) into :n from T; exec sql select * into :r from T;\nexec sql delete from L.T;"),
			"A.rpgle:2 program:A READS table:L.T AMBIGUOUS *\nA.rpgle:2 program:A READS table:T AMBIGUOUS *\nA.rpgle:3 program:A DELETES table:L.T EXACT\nA.rpgle:2 AMBIGUOUS_REFERENCE"},

		// What is not used has no influence.
		{"schema in unused code", a("exec sql delete from T;\ndcl-ds r extname('T') end-ds;\ndcl-ds r extname('LIB/T') end-ds;\ndcl-proc p;\nend-proc;\ndcl-proc p;\nexec sql delete from X.T;\nend-proc;", limited("OLD.rpgle").refersTo("Y", "T")), "A.rpgle:2 program:A DELETES table:T EXACT\nA.rpgle:3 program:A REFERENCES table:T EXACT *"},
	})
}

// refersTo adds a reference to a table.
func (s Source) refersTo(schema, name string) Source {
	s.Unit.References = append(s.Unit.References, model.Reference{Type: model.DependencyDeletes, TargetKind: model.TargetTable, Name: model.NameExpression{Kind: model.NameLiteral, Text: name, Qualifier: &schema}})
	return s
}

// ISSUE-028
func TestTableOfDuplicateStructure(t *testing.T) {
	sources := a("dcl-ds row extname('T1') end-ds;\ndcl-ds row extname('T2') end-ds;")
	if got, want := describeDatabase(database(t, sources...)), "A.rpgle:2 program:A REFERENCES table:T1 EXACT *"; got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if e := build(t, sources...); len(e.Variables) != 1 || len(e.Diagnostics) != 1 || e.Diagnostics[0].Code != model.DiagnosticDuplicateDeclaration {
		t.Errorf("got %s", toJSON(t, e))
	}
}

// ISSUE-062
func TestExternalStructures(t *testing.T) {
	reference := func(file string, line int, source, table string) string {
		return fmt.Sprintf("%s:%d %s REFERENCES table:%s EXACT *", file, line, source, table)
	}
	checkDatabase(t, []databaseCase{
		{"program", a("dcl-ds custinfo ext;\nend-ds;"), reference("A.rpgle", 2, "program:A", "CUSTINFO")},
		{"procedure", a("dcl-proc p;\ndcl-ds T ext end-ds;\nend-proc;"), reference("A.rpgle", 3, "procedure:A.P", "T")},
		{"copybook", a("/copy b.rpgleinc", source("b.rpgleinc", "dcl-ds T ext;\nend-ds;")), reference("b.rpgleinc", 2, "file:b.rpgleinc", "T")},
		{"duplicate", a("dcl-ds T ext end-ds;\ndcl-ds T ext end-ds;"), reference("A.rpgle", 2, "program:A", "T")},
		{"duplicate of a variable", a("dcl-s T ind;\ndcl-ds T ext end-ds;"), ""},
		{"in a duplicate procedure", a("dcl-proc p;\nend-proc;\ndcl-proc p;\ndcl-ds T ext end-ds;\nend-proc;"), ""},
		// The same as with extname('T'): the structure can mean both tables.
		{"known schema", a("dcl-ds T ext end-ds;\nexec sql delete from S.T;"), "A.rpgle:2 program:A REFERENCES table:S.T AMBIGUOUS *\nA.rpgle:2 program:A REFERENCES table:T AMBIGUOUS *\nA.rpgle:3 program:A DELETES table:S.T EXACT\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
		{"known schema with extname", a("dcl-ds x extname('T') end-ds;\nexec sql delete from S.T;"), "A.rpgle:2 program:A REFERENCES table:S.T AMBIGUOUS *\nA.rpgle:2 program:A REFERENCES table:T AMBIGUOUS *\nA.rpgle:3 program:A DELETES table:S.T EXACT\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
	})
}

func TestNativeFiles(t *testing.T) {
	references := func(tables ...string) string {
		var lines []string
		for _, name := range tables {
			lines = append(lines, "A.rpgle:2 program:A REFERENCES table:"+name+" EXACT *")
		}
		return strings.Join(lines, "\n")
	}
	const dynamic = "A.rpgle:2 DYNAMIC_FILE"
	checkDatabase(t, []databaseCase{
		{"declared name", a("dcl-f CUSTOMERS;"), references("CUSTOMERS")},
		{"extfile", a("dcl-f CUST extfile('LIB/HISTORY');"), references("CUST", "LIB.HISTORY")},
		{"extdesc", a("dcl-f CUST extdesc('MASTER');"), references("MASTER", "CUST")},
		{"extdesc for both", a("dcl-f CUST extdesc('MASTER') extfile(*extdesc);"), references("MASTER")},
		{"dynamic name", a("dcl-f CUST extfile(fileName);\ndcl-s fileName char(21);"), references("CUST") + "\n" + dynamic},
		{"program-described", a("dcl-f DATA disk(80);"), references("DATA")},
		{"program-described with a dynamic name", a("dcl-f DATA disk(80) extfile(fileName);\ndcl-s fileName char(21);"), dynamic},
		{"extname", a("dcl-ds row extname('LIB/CUSTOMERS') end-ds;"), references("LIB.CUSTOMERS")},
		{"case", a("dcl-f cust extfile('lib/History');"), references("CUST", "lib.History")},
		{"not a table", a("dcl-f DSP workstn;\ndcl-f PRT printer;"), ""},
	})
}

func TestNamesInSymbols(t *testing.T) {
	const file = "dcl-f CUST extfile(theName);\n"
	cust := "A.rpgle:2 program:A REFERENCES table:CUST EXACT *\n"
	table := func(name string) string { return cust + "A.rpgle:2 program:A REFERENCES table:" + name + " EXACT *" }
	const dynamic, unknown, unsupported = "A.rpgle:2 DYNAMIC_FILE", "A.rpgle:2 UNKNOWN_SYMBOL", "A.rpgle:2 UNSUPPORTED_SYNTAX"
	tests := []databaseCase{
		{"constant", a(file + "dcl-c theName 'SALES/CUSTOMERS';"), table("SALES.CUSTOMERS")},
		{"constant with const", a(file + "dcl-c theName const('*LIBL/Customers ');"), table("Customers")},
		{"constant with the declared name", a(file + "dcl-c theName 'CUST';"), strings.TrimSpace(cust)},
		{"constant in a copybook", a(file+"/copy b.rpgleinc", source("b.rpgleinc", "/copy c.rpgleinc"), source("c.rpgleinc", "dcl-c theName 'T';")), table("T")},
		{"number", a(file + "dcl-c theName 5;"), cust + dynamic},
		{"special value", a(file + "dcl-c theName *blanks;"), cust + dynamic},
		{"hexadecimal constant", a(file + "dcl-c theName x'';"), cust + dynamic},
		{"expression", a(file + "dcl-c theName '' + '';"), cust + dynamic},
		{"empty constant", a(file + "dcl-c theName '';"), cust + unsupported},
		{"empty constant with const", a(file + "dcl-c theName const('');"), cust + unsupported},
		{"variable", a(file + "dcl-s theName char(10) inz('T');"), cust + dynamic},
		{"parameter", a(file + "dcl-pi *n;\ntheName char(10);\nend-pi;"), cust + dynamic},
		{"subfield", a(file + "dcl-ds *n;\ntheName char(10);\nend-ds;"), cust + dynamic},
		{"subfield of an open structure", a(file + "dcl-ds s;\ntheName char(10);\nend-ds;"), cust + dynamic},
		{"structure", a(file + "dcl-ds theName;\nx char(10);\nend-ds;"), cust + dynamic},
		{"procedure", a(file + "dcl-proc theName;\nend-proc;"), cust + dynamic},
		{"prototype", a(file + "dcl-pr theName extpgm('T') end-pr;"), cust + dynamic},
		{"qualified name", a("dcl-f CUST extfile(s.theName);\ndcl-ds s qualified;\ntheName char(10);\nend-ds;"), cust + dynamic},
		{"qualified name in a constant", a("dcl-f CUST extfile(s.theName);\ndcl-c s 'T';"), cust + dynamic},
		{"subfield that needs its structure", a(file + "dcl-ds s qualified;\ntheName char(10);\nend-ds;"), cust + unknown},
		{"not declared", a(file), cust + unknown},
		{"qualified name that is not declared", a("dcl-f CUST extfile(s.theName);\ndcl-c theName 'T';"), cust + unknown},
		{"declared in another file", a(file, source("b.rpgleinc", "dcl-c theName 'T';")), cust + unknown},
		{"declared in another procedure", a(file + "dcl-proc p;\ndcl-c theName 'T';\nend-proc;"), cust + unknown},
		{"copybook of another procedure", a(file+"dcl-proc p;\n/copy b.rpgleinc\nend-proc;", source("b.rpgleinc", "dcl-c theName 'T';")), cust + unknown},
		{"member", a(file + "dcl-c theName 'LIB/T(M)';"), cust + unsupported},
		{"path", a(file + "dcl-c theName '/home/data.txt';"), cust + unsupported},
		{"long path", a(file + "dcl-c theName 'A/B/C';"), cust + unsupported},
		{"library without a name", a(file + "dcl-c theName 'LIB/';"), cust + unsupported},
		{"blanks", a(file + "dcl-c theName '  ';"), cust + unsupported},
		{"two symbols", a("dcl-f CUST extdesc(one) extfile(two);"), unknown + "\n" + unknown},
		{"the same symbol twice", a("dcl-f CUST extdesc(one) extfile(one);\ndcl-s one char(5);"), dynamic},
		{"extname", a("dcl-ds row extname(theName : *all) end-ds;\ndcl-c theName 'LIB/T';"), "A.rpgle:2 program:A REFERENCES table:LIB.T EXACT *"},
		{"extname with a variable", a("dcl-ds row extname(theName) end-ds;\ndcl-s theName char(5);"), dynamic},
		{"used for the index", a("exec sql delete from T;\ndcl-ds row extname(theName) end-ds;\ndcl-c theName 'LIB/T';"), "A.rpgle:2 program:A DELETES table:LIB.T AMBIGUOUS\nA.rpgle:2 program:A DELETES table:T AMBIGUOUS\nA.rpgle:3 program:A REFERENCES table:LIB.T EXACT *\nA.rpgle:2 AMBIGUOUS_REFERENCE"},
		{"in the order of the source", a("dcl-f F extfile(x);\nexec sql delete from T;\nexec sql delete from L.T;\ndcl-f G extfile(y);"),
			"A.rpgle:2 program:A REFERENCES table:F EXACT *\nA.rpgle:3 program:A DELETES table:L.T AMBIGUOUS\nA.rpgle:3 program:A DELETES table:T AMBIGUOUS\nA.rpgle:4 program:A DELETES table:L.T EXACT\nA.rpgle:5 program:A REFERENCES table:G EXACT *\nA.rpgle:2 UNKNOWN_SYMBOL\nA.rpgle:3 AMBIGUOUS_REFERENCE\nA.rpgle:5 UNKNOWN_SYMBOL"},
		{"local constants", a("dcl-c theName 'GLOBAL';\ndcl-proc p;\ndcl-c theName 'LOCAL';\ndcl-ds r extname(theName) end-ds;\nend-proc;\ndcl-proc q;\n/copy b.rpgleinc\ndcl-ds r extname(theName) end-ds;\nend-proc;\ndcl-proc s;\ndcl-ds r extname(theName) end-ds;\nend-proc;", source("b.rpgleinc", "dcl-c theName 'COPIED';")),
			"A.rpgle:5 procedure:A.P REFERENCES table:LOCAL EXACT *\nA.rpgle:9 procedure:A.Q REFERENCES table:COPIED EXACT *\nA.rpgle:12 procedure:A.S REFERENCES table:GLOBAL EXACT *"},
		{"copybook without the constant of the program", a("dcl-c theName 'T';\n/copy b.rpgleinc", source("b.rpgleinc", "dcl-ds r extname(theName) end-ds;")), "b.rpgleinc:2 UNKNOWN_SYMBOL"},
	}
	checkDatabase(t, tests)
}

func TestMessagesOfTables(t *testing.T) {
	var got []string
	for _, d := range database(t, a("dcl-f F extfile(x);\ndcl-f G extfile(s.t);\ndcl-s s ind;\ndcl-f H extfile(c);\ndcl-c c 'A/B/C';\nexec sql delete from T;\nexec sql delete from L.T;")...).Diagnostics {
		got = append(got, d.Message)
	}
	want := []string{
		`The name of a file is in "X", but "X" is not declared.`,
		`The name of a file is in "S.T". It is known only at run time.`,
		`The name of a file is in "C", but the text of this constant is not a supported file name.`,
		`"T" is written without a schema and matches 2 tables. All of them are taken as used.`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Nothing in the result may be shared with the input.
func TestTablesAreCopied(t *testing.T) {
	files, entities := builtEntities(t, a("exec sql delete from SALES.T;"))
	before := toJSON(t, files)
	*ResolveDatabase(files, entities).Tables[0].Schema = "X"
	if toJSON(t, files) != before {
		t.Error("changing a table changes the input")
	}
}
