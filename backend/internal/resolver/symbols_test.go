package resolver

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// describeSymbol returns the kind, the line and the identifier of a symbol.
func describeSymbol(s *symbol) string {
	if s == nil {
		return "-"
	}
	return strings.TrimSpace(fmt.Sprintf("%s @%d %s", s.Kind, s.Location.StartLine, s.id))
}

func TestSymbolTable(t *testing.T) {
	e := build(t,
		source("ORDER.rpgle", `dcl-s total ind;
dcl-c target 'BILLING';
dcl-c size 5;
dcl-pr notify;
end-pr;
dcl-proc notify;
  dcl-pi *n;
    name char(5);
  end-pi;
  dcl-pr total extpgm('T') end-pr;
  dcl-ds row qualified;
    dcl-ds part;
      id ind;
    end-ds;
  end-ds;
  total();
end-proc;
notify(name);`),
		source("a.rpgleinc", "dcl-s total ind;"), skipped("b.cbl"))
	table := e.symbols

	order := table.scopes[0][0]
	calls := []model.Reference{{Owner: 0}, {Owner: 5}}
	if table.scopeOf(0, calls[0]) != order || table.scopeOf(1, calls[0]) != table.scopes[1][0] {
		t.Fatal("the scope of a file was not found")
	}
	notify := table.scopeOf(0, calls[1])
	row := notify.names["ROW"].entity.inside
	part := row.names["PART"].entity.inside
	for _, tt := range []struct {
		name              string
		scope             *scope
		owner             string
		parent            *scope
		file              int
		symbol            string
		entity, prototype string
	}{
		{"file", order, "program:ORDER", nil, 0, "TOTAL", "VARIABLE @2 variable:ORDER.TOTAL", "-"},
		{"prototype and procedure", order, "program:ORDER", nil, 0, "NOTIFY", "PROCEDURE @7 procedure:ORDER.NOTIFY", "PROTOTYPE @5"},
		{"name from inside", order, "program:ORDER", nil, 0, "NAME", "-", "-"},
		{"procedure", notify, "procedure:ORDER.NOTIFY", order, 0, "NAME", "VARIABLE @9 variable:ORDER.NOTIFY.NAME", "-"},
		{"prototype only", notify, "procedure:ORDER.NOTIFY", order, 0, "TOTAL", "-", "PROTOTYPE @11"},
		{"name from outside", notify, "procedure:ORDER.NOTIFY", order, 0, "TARGET", "-", "-"},
		{"structure", row, "variable:ORDER.NOTIFY.ROW", notify, 0, "PART", "VARIABLE @13 variable:ORDER.NOTIFY.ROW.PART", "-"},
		{"nested structure", part, "variable:ORDER.NOTIFY.ROW.PART", row, 0, "ID", "VARIABLE @14 variable:ORDER.NOTIFY.ROW.PART.ID", "-"},
		{"copybook", table.scopes[1][0], "file:a.rpgleinc", nil, 1, "TOTAL", "VARIABLE @2 variable:@a.rpgleinc:TOTAL", "-"},
	} {
		found := tt.scope.names[tt.symbol]
		if got := [2]string{describeSymbol(found.entity), describeSymbol(found.prototype)}; got != [2]string{tt.entity, tt.prototype} {
			t.Errorf("%s: %s is %q", tt.name, tt.symbol, got)
		}
		if tt.scope.owner.ID() != tt.owner || tt.scope.parent != tt.parent || tt.scope.reading != tt.file {
			t.Errorf("%s: the scope belongs to %s in file %d", tt.name, tt.scope.owner.ID(), tt.scope.reading)
		}
	}
	if value := order.names["TARGET"].entity.Value; value == nil || value.Text != "BILLING" {
		t.Errorf("got the value %v", value)
	}
	if value := order.names["SIZE"].entity.Value; value != nil {
		t.Errorf("got the value %v", value)
	}
	if table.scopes[2] != nil {
		t.Error("a file that was not parsed has scopes")
	}
}

func describeExports(symbols []*symbol) string {
	var ids []string
	for _, s := range symbols {
		ids = append(ids, s.id)
	}
	return strings.Join(ids, " ")
}

func TestProgramsAndExportsByName(t *testing.T) {
	const export = "dcl-proc format export; end-proc;\ndcl-proc other export; dcl-pi *n extproc('Format') end-pi; end-proc;\ndcl-proc local; end-proc;\n"
	e := build(t, source("b/PAY.rpgle", export), source("a/pay.rpgle", ""), source("X.rpgle", export+"dcl-proc symbolic export; dcl-pi *n extproc(theName) end-pi; end-proc;"), source("a.rpgleinc", export))
	table := e.symbols
	for name, want := range map[string]string{"PAY": "program:PAY@a/pay.rpgle program:PAY@b/PAY.rpgle", "X": "program:X", "pay": "", "A": ""} {
		var ids []string
		for _, i := range table.programs[name] {
			ids = append(ids, e.Programs[i].ID)
		}
		if got := strings.Join(ids, " "); got != want {
			t.Errorf("program %s: got %q, want %q", name, got, want)
		}
	}
	for name, want := range map[string]string{
		"FORMAT": "procedure:X.FORMAT procedure:@a.rpgleinc:FORMAT procedure:PAY@b/PAY.rpgle:FORMAT", "Format": "procedure:X.OTHER procedure:@a.rpgleinc:OTHER procedure:PAY@b/PAY.rpgle:OTHER",
		"LOCAL": "", "OTHER": "", "SYMBOLIC": "", "THENAME": "",
	} {
		if got := describeExports(table.exports[name]); got != want {
			t.Errorf("export %s: got %q, want %q", name, got, want)
		}
	}
	if got, want := describeExports(table.symbolicExports), "procedure:X.SYMBOLIC"; got != want {
		t.Errorf("symbolic names: got %q, want %q", got, want)
	}
	if name := table.symbolicExports[0].LinkageName; name.Kind != model.NameSymbol || name.Text != "THENAME" {
		t.Errorf("got the name %+v", name)
	}
}

// A copybook has one set of symbols, however many files include it.
func TestSharedCopybookIsNotCopied(t *testing.T) {
	const include = "/copy a.rpgleinc\n"
	e := build(t, source("A.rpgle", include), source("B.rpgle", include+include), source("a.rpgleinc", "dcl-s total ind;\n/copy b.rpgleinc"), source("b.rpgleinc", "dcl-pr p end-pr;"))
	if len(e.Variables) != 1 || len(e.symbols.scopes[0][0].names)+len(e.symbols.scopes[1][0].names) != 0 {
		t.Errorf("got\n%s", describeEntities(e))
	}
}

func TestPrototypesOfSamples(t *testing.T) {
	want := map[string]int{"02-procedures": 4, "03-program-calls": 5, "04-copybooks": 4, "07-dynamic-references": 4, "08-circular-dependencies": 3, "09-unsupported-syntax": 1, "10-ambiguous-references": 2, "11-order-demo": 1}
	total := 0
	for scenario := range sampleCounts {
		e := build(t, readProject(t, path.Join(samplesDir, scenario))...)
		var names []string
		for _, scopes := range e.symbols.scopes {
			for _, s := range scopes {
				if s != nil {
					for name, found := range s.names {
						if found.prototype != nil {
							names = append(names, name)
						}
					}
				}
			}
		}
		if len(names) != want[scenario] {
			t.Errorf("%s: got %d prototypes, want %d: %q", scenario, len(names), want[scenario], names)
		}
		if scenario == "11-order-demo" && !slices.Equal(names, []string{"PRINTINVOICE"}) {
			t.Errorf("got %q", names)
		}
		if len(e.Diagnostics) != 0 {
			t.Errorf("%s: got %v", scenario, e.Diagnostics)
		}
		total += len(names)
	}
	if total != 24 {
		t.Errorf("got %d prototypes, want 24", total)
	}
}

// ISSUE-028: a structure that is a duplicate refers to nothing.
func TestScopeOfReferencesInDuplicates(t *testing.T) {
	for _, tt := range []struct{ name, text, want string }{
		{"structures", "dcl-ds row extname('T1') end-ds; dcl-ds row extname('T2') end-ds;", "T1"},
		{"structure after a variable", "dcl-s row ind;\ndcl-ds row extname('T') end-ds;", ""},
		{"nested structures", "dcl-ds a qualified;\ndcl-ds b extname('T1') end-ds;\ndcl-ds b extname('T2') end-ds;\ndcl-ds c extname('T3') end-ds;\nend-ds;", "T1 T3"},
		{"inside a duplicate", "dcl-s a ind;\ndcl-ds a qualified;\ndcl-ds b extname('T1') end-ds;\ndcl-ds *n extname('T2') end-ds;\nend-ds;\ndcl-ds b extname('T3') end-ds;", "T3"},
		{"in procedures", "dcl-ds row extname('T1') end-ds;\ndcl-proc p;\ndcl-ds row extname('T2') end-ds;\ndcl-ds row extname('T3') end-ds;\nend-proc;\ndcl-proc p;\ndcl-ds other extname('T4') end-ds;\ndcl-f F;\nend-proc;", "T1 T2"},
		{"without extname", "dcl-ds T1 ext end-ds;\ndcl-ds T1 ext end-ds;\ndcl-s T2 ind;\ndcl-ds T2 ext end-ds;\ndcl-proc p;\ndcl-ds T1 ext end-ds;\nend-proc;\ndcl-proc p;\ndcl-ds T3 ext end-ds;\nend-proc;", "T1 T1"},
		{"without a name", "dcl-ds *n extname('T1') end-ds;\ndcl-ds *n extname('T2') end-ds;", "T1 T2"},
	} {
		sources := []Source{source("A.rpgle", tt.text)}
		var got []string
		table := build(t, sources...).symbols
		for _, r := range sources[0].Unit.References {
			if table.scopeOf(0, r) != nil {
				got = append(got, r.Name.Text)
			}
		}
		if got := strings.Join(got, " "); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}
