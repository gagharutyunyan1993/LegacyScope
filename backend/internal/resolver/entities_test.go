package resolver

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// build checks what must be true for any project: the input stays as it is,
// the order of the files has no influence, identifiers are unique, and every
// entity has an owner that exists.
func build(t testing.TB, sources ...Source) *Entities {
	t.Helper()
	files, err := ResolveIncludes(sources)
	if err != nil {
		t.Fatal(err)
	}
	before := toJSON(t, files)
	entities, err := BuildEntities(files)
	if err != nil {
		t.Fatal(err)
	}
	if toJSON(t, files) != before {
		t.Fatal("the input was changed")
	}
	shuffled := slices.Clone(sources)
	rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	otherFiles, _ := ResolveIncludes(shuffled)
	if other, err := BuildEntities(otherFiles); err != nil || describeEntities(other) != describeEntities(entities) || toJSON(t, other) != toJSON(t, entities) {
		t.Fatalf("the order of the files changes the result:\n%s\n%s", describeEntities(entities), describeEntities(other))
	}

	owners := map[string]string{} // kind of every entity
	add := func(id, kind string) {
		if owners[id] != "" {
			t.Fatalf("the identifier %s is used twice:\n%s", id, describeEntities(entities))
		}
		owners[id] = kind
	}
	for _, file := range files.Files {
		if file.Role != nil && *file.Role == model.SourceRoleCopybook {
			add(file.ID, "unit")
		}
	}
	for _, p := range entities.Programs {
		add(p.ID, "unit")
		if p.External || p.FileID == nil {
			t.Fatalf("wrong program %+v", p)
		}
	}
	for _, p := range entities.Procedures {
		add(p.ID, "procedure")
		if p.External || p.Location == nil || p.OwnerID == nil || owners[*p.OwnerID] != "unit" {
			t.Fatalf("wrong procedure %+v", p)
		}
	}
	for _, v := range entities.Variables {
		kind := "variable"
		if v.Kind == model.VariableKindDataStructure {
			kind = "structure"
		}
		add(v.ID, kind)
		// The subfields of a structure without a name belong to what contains it.
		if owner := owners[v.OwnerID]; owner == "" || owner == "variable" {
			t.Fatalf("wrong variable %+v", v)
		}
	}
	return entities
}

func describeEntities(e *Entities) string {
	var lines []string
	for _, p := range e.Programs {
		lines = append(lines, fmt.Sprintf("%s %s %s", p.ID, p.Name, *p.FileID))
	}
	for _, p := range e.Procedures {
		name := "-"
		if p.ExternalName != nil {
			name = *p.ExternalName
		}
		lines = append(lines, fmt.Sprintf("%s %s %s %s @%d-%d", p.ID, p.Name, *p.OwnerID, name, p.Location.StartLine, p.Location.EndLine))
	}
	for _, v := range e.Variables {
		dataType := "-"
		if v.DataType != nil {
			dataType = *v.DataType
		}
		lines = append(lines, fmt.Sprintf("%s %s %s %s %s @%d", v.ID, v.Name, v.OwnerID, v.Kind, dataType, v.Location.StartLine))
	}
	return strings.Join(lines, "\n")
}

func checkEntities(t *testing.T, want string, sources ...Source) *Entities {
	t.Helper()
	entities := build(t, sources...)
	if got := describeEntities(entities); got != strings.TrimSpace(want) {
		t.Errorf("got\n%s\nwant\n%s", got, strings.TrimSpace(want))
	}
	return entities
}

func TestNoEntities(t *testing.T) {
	checkEntities(t, "")
	checkEntities(t, "", skipped("a.cbl"), failed("b.rpgle"), failed("c.rpgleinc"), limited("d.rpgle"))
}

func TestPrograms(t *testing.T) {
	checkEntities(t, `
program:ORDER ORDER file:ORDER.rpgle
program:TAXLIB TAXLIB file:liba/TaxLib.rpgle
program:PAYMENT PAYMENT file:src.v2/payment.rpgle
program:ORDER%40HOME ORDER@HOME file:src/Order%40home.x.y.rpgle
program:ЗАКАЗ ЗАКАЗ file:заказ.rpgle`,
		source("ORDER.rpgle", ""), source("src/Order@home.x.y.rpgle", ""), source("src.v2/payment.rpgle", ""), source("liba/TaxLib.rpgle", "ctl-opt nomain;"), source("заказ.rpgle", ""))
}

// Only programs of the project count for the uniqueness of a name.
func TestProgramsWithTheSameName(t *testing.T) {
	entities := checkEntities(t, `
program:A A file:A.rpgle
program:PAYMENT@liba/PAYMENT.rpgle PAYMENT file:liba/PAYMENT.rpgle
program:PAYMENT@libb/payment.pgm.sqlrpgle PAYMENT file:libb/payment.pgm.sqlrpgle
procedure:PAYMENT@liba/PAYMENT.rpgle:P P program:PAYMENT@liba/PAYMENT.rpgle - @3-5
variable:PAYMENT@liba/PAYMENT.rpgle:X X program:PAYMENT@liba/PAYMENT.rpgle VARIABLE ind @2
variable:PAYMENT@liba/PAYMENT.rpgle:P.X X procedure:PAYMENT@liba/PAYMENT.rpgle:P VARIABLE ind @4
variable:PAYMENT@libb/payment.pgm.sqlrpgle:X X program:PAYMENT@libb/payment.pgm.sqlrpgle VARIABLE ind @2`,
		source("liba/PAYMENT.rpgle", "dcl-s x ind;\ndcl-proc p;\ndcl-s x ind;\nend-proc;"), source("libb/payment.pgm.sqlrpgle", "dcl-s x ind;"),
		source("A.rpgle", "/copy libc/a.rpgle"), source("libc/a.rpgle", ""), failed("libd/a.rpgle"), skipped("libe/a.cbl"), limited("libf/a.rpgle"), source("a.rpgleinc", ""))
	if entities.Programs[0].Name != "A" {
		t.Errorf("got %+v", entities.Programs[0])
	}
}

func TestProcedures(t *testing.T) {
	checkEntities(t, `
program:TAXLIB TAXLIB file:TAXLIB.rpgle
procedure:TAXLIB.CALCULATETAX CALCULATETAX program:TAXLIB CALCULATETAX @2-7
procedure:TAXLIB.LOCAL LOCAL program:TAXLIB - @8-8
procedure:TAXLIB.SENDMAIL SENDMAIL program:TAXLIB sendMail @9-10
procedure:TAXLIB.ROUND ROUND program:TAXLIB round it @11-12
procedure:TAXLIB.SYMBOLIC SYMBOLIC program:TAXLIB - @13-14
procedure:@copy/x.rpgleinc:HELP HELP file:copy/x.rpgleinc HELP @2-2
variable:TAXLIB.CALCULATETAX.AMOUNT AMOUNT procedure:TAXLIB.CALCULATETAX PARAMETER packed(11:2) @4`,
		source("TAXLIB.rpgle", `dcl-proc calculateTax export;
    dcl-pi *n packed(11:2);
        amount packed(11:2) const;
    end-pi;
    return amount * 0.2;
end-proc;
dcl-proc local; end-proc;
dcl-proc sendMail export;
dcl-pi *n extproc(*dclcase) end-pi; end-proc;
dcl-proc round export;
dcl-pi *n extproc('round it') end-pi; end-proc;
dcl-proc symbolic export;
dcl-pi *n extproc(theName) end-pi; end-proc;`),
		source("copy/x.rpgleinc", "dcl-proc help export; end-proc;"))
}

func TestVariables(t *testing.T) {
	checkEntities(t, `
program:ORDER ORDER file:ORDER.rpgle
procedure:ORDER.CALCULATE CALCULATE program:ORDER - @25-34
variable:ORDER.CUSTOMER CUSTOMER program:ORDER DATA_STRUCTURE - @2
variable:ORDER.CUSTOMER.CUSTOMERID CUSTOMERID variable:ORDER.CUSTOMER SUBFIELD int(10) @3
variable:ORDER.CUSTOMER.ADDRESS ADDRESS variable:ORDER.CUSTOMER DATA_STRUCTURE - @4
variable:ORDER.CUSTOMER.ADDRESS.CITY CITY variable:ORDER.CUSTOMER.ADDRESS SUBFIELD varchar(50) @5
variable:ORDER.CUSTOMER.CITY CITY variable:ORDER.CUSTOMER SUBFIELD - @7
variable:ORDER.CITY CITY program:ORDER SUBFIELD char(5) @10
variable:ORDER.TOTAL TOTAL program:ORDER VARIABLE packed(11:2) @12
variable:ORDER.RATE RATE program:ORDER CONSTANT - @13
variable:ORDER.COPY COPY program:ORDER DATA_STRUCTURE - @14
variable:ORDER.ID ID program:ORDER PARAMETER int(10) @16
variable:ORDER.CALCULATE.TOTAL TOTAL procedure:ORDER.CALCULATE VARIABLE packed(15:2) @26
variable:ORDER.CALCULATE.ROW ROW procedure:ORDER.CALCULATE DATA_STRUCTURE - @27
variable:ORDER.CALCULATE.ROW.TOTAL TOTAL variable:ORDER.CALCULATE.ROW SUBFIELD ind @28
variable:ORDER.CALCULATE.FREE FREE procedure:ORDER.CALCULATE SUBFIELD ind @31
variable:@a.rpgleinc:TOTAL TOTAL file:a.rpgleinc VARIABLE ind @2`,
		source("ORDER.rpgle", `dcl-ds customer qualified;
    customerId int(10);
    dcl-ds address qualified;
        city varchar(50);
    end-ds;
    city like(name);
end-ds;
dcl-ds *n;
    city char(5);
end-ds;
dcl-s total packed(11:2);
dcl-c rate 5;
dcl-ds copy likeds(customer);
dcl-pi ORDER;
    id int(10);
end-pi;
dcl-pr other extpgm;
    parameter int(10);
end-pr;
dcl-pr calculate;
    parameter int(10);
end-pr;

dcl-proc calculate;
    dcl-s total packed(15:2);
    dcl-ds row qualified;
        total ind;
    end-ds;
    dcl-ds *n;
        free ind;
    end-ds;
    total = 1;
end-proc;`),
		source("a.rpgleinc", "dcl-s total ind;"))
}

// The values must be those of the declaration, and nothing may be shared with
// it that somebody could change.
func TestFieldsOfEntities(t *testing.T) {
	order := source("src/ORDER.rpgle", "dcl-proc p export;\ndcl-s x\n  char(5);\nend-proc;")
	e := build(t, order)
	want := &Entities{
		Programs:   []model.Program{{ID: "program:ORDER", Name: "ORDER", FileID: new("file:src/ORDER.rpgle")}},
		Procedures: []model.Procedure{{ID: "procedure:ORDER.P", Name: "P", OwnerID: new("program:ORDER"), ExternalName: new("P"), Location: &model.SourceLocation{File: "src/ORDER.rpgle", StartLine: 2, EndLine: 5}}},
		Variables: []model.Variable{{ID: "variable:ORDER.P.X", Name: "X", Kind: model.VariableKindVariable, DataType: new("char(5)"), OwnerID: "procedure:ORDER.P",
			Location: model.SourceLocation{File: "src/ORDER.rpgle", StartLine: 3, EndLine: 4}}},
	}
	if !reflect.DeepEqual(e.Programs, want.Programs) || !reflect.DeepEqual(e.Procedures, want.Procedures) || !reflect.DeepEqual(e.Variables, want.Variables) {
		t.Errorf("got\n%s\nwant\n%s", toJSON(t, e), toJSON(t, want))
	}
	before := toJSON(t, order)
	*e.Programs[0].FileID, *e.Procedures[0].OwnerID, *e.Procedures[0].ExternalName, e.Procedures[0].Location.StartLine, *e.Variables[0].DataType = "", "", "", 0, ""
	if toJSON(t, order) != before {
		t.Error("changing an entity changes the input")
	}
}

// Lists of candidate tables can share an array, but have different lengths.
func TestSharedListsOfTables(t *testing.T) {
	tables := []model.NameExpression{literal("", "T"), literal("", "U"), literal("", "V"), {Kind: model.NameSymbol, Text: "W"}}
	for _, tt := range []struct {
		name    string
		lists   [][]model.NameExpression
		isValid bool
	}{
		{"valid", [][]model.NameExpression{tables[:2], tables[:1], tables[:3], tables[1:3], tables[:2]}, true},
		{"longer list", [][]model.NameExpression{tables[:1], tables[:3], tables[:4]}, false},
		{"longer list after a shorter one", [][]model.NameExpression{tables[:3], tables[:1], tables[:4]}, false},
		{"other start", [][]model.NameExpression{tables[:3], tables[1:4]}, false},
		{"invalid from the start", [][]model.NameExpression{tables[3:4]}, false},
	} {
		f := newFile("A.rpgle")
		for _, list := range tt.lists {
			f.column(model.DependencyReads, "C", list)
		}
		if _, err := BuildEntities(resolvedFiles(t, []Source{f.Source})); (err == nil) != tt.isValid {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

// fileInside returns a file in the place of another declaration.
func fileInside(d model.Declaration) model.Declaration {
	return model.Declaration{Kind: model.DeclarationFile, Name: "G", Scope: d.Scope, Owner: d.Owner, Location: d.Location}
}

func TestInvalidUnits(t *testing.T) {
	for name, change := range map[string]func(unit *model.ParsedUnit){
		"declaration elsewhere":       func(u *model.ParsedUnit) { u.Declarations[1].Location.File = "OTHER.rpgle" },
		"declaration without a line":  func(u *model.ParsedUnit) { u.Declarations[1].Location.StartLine = 0 },
		"reference elsewhere":         func(u *model.ParsedUnit) { u.References[0].Location.File = "" },
		"reference that ends early":   func(u *model.ParsedUnit) { u.References[0].Location.EndLine = 0 },
		"negative owner":              func(u *model.ParsedUnit) { u.Declarations[1].Owner = -1 },
		"owner is the same":           func(u *model.ParsedUnit) { u.Declarations[1].Owner = 2 },
		"owner is a variable":         func(u *model.ParsedUnit) { u.Declarations[2].Owner = 2; u.Declarations[2].Scope = []string{"P", "X"} },
		"owner is a prototype":        func(u *model.ParsedUnit) { u.Declarations[4].Owner = 4; u.Declarations[4].Scope = []string{"Q"} },
		"other scope":                 func(u *model.ParsedUnit) { u.Declarations[1].Scope = []string{"Q"} },
		"scope without an owner":      func(u *model.ParsedUnit) { u.Declarations[1].Owner = 0 },
		"owner without a scope":       func(u *model.ParsedUnit) { u.Declarations[1].Scope = nil },
		"procedure in a procedure":    func(u *model.ParsedUnit) { u.Declarations[1].Kind = model.DeclarationProcedure },
		"qualified variable":          func(u *model.ParsedUnit) { u.Declarations[1].Qualified = true },
		"qualified procedure":         func(u *model.ParsedUnit) { u.Declarations[0].Qualified = true },
		"nested, but not qualified":   func(u *model.ParsedUnit) { u.Declarations[5].Qualified = false },
		"structure without a depth":   func(u *model.ParsedUnit) { u.Declarations[4].Depth = 0 },
		"depth of the owner":          func(u *model.ParsedUnit) { u.Declarations[5].Depth = 1 },
		"negative depth":              func(u *model.ParsedUnit) { u.Declarations[5].Depth = -1 },
		"too large depth":             func(u *model.ParsedUnit) { u.Declarations[5].Depth = model.MaxNesting + 1 },
		"depth of a variable":         func(u *model.ParsedUnit) { u.Declarations[1].Depth = 1 },
		"depth of a procedure":        func(u *model.ParsedUnit) { u.Declarations[0].Depth = 1 },
		"negative depth of a table":   func(u *model.ParsedUnit) { u.References[1].Depth = -1 },
		"too large depth of a table":  func(u *model.ParsedUnit) { u.References[1].Depth = model.MaxNesting + 2 },
		"variable without a kind":     func(u *model.ParsedUnit) { u.Declarations[1].VariableKind = nil },
		"unknown kind":                func(u *model.ParsedUnit) { u.Declarations[1].Kind = "" },
		"prototype without a linkage": func(u *model.ParsedUnit) { u.Declarations[3].Linkage = nil },
		"export without a linkage":    func(u *model.ParsedUnit) { u.Declarations[0].LinkageName = &model.NameExpression{} },
		"export without a name":       func(u *model.ParsedUnit) { u.Declarations[0].Linkage = new(model.LinkageProcedure) },
		"prototype without a name":    func(u *model.ParsedUnit) { u.Declarations[3].LinkageName = nil },
		"negative owner of a call":    func(u *model.ParsedUnit) { u.References[0].Owner = -1 },
		"unknown owner of a call":     func(u *model.ParsedUnit) { u.References[0].Owner = 8 },
		"call in a structure":         func(u *model.ParsedUnit) { u.References[0].Owner = 5; u.References[0].Scope = []string{"S"} },
		"other scope of a call":       func(u *model.ParsedUnit) { u.References[0].Scope = []string{"Q"} },
		"no known owner of a call": func(u *model.ParsedUnit) {
			u.References[0].Owner, u.References[0].Scope, u.References[0].UnknownOwner = 0, nil, true
		},
		"column without tables": func(u *model.ParsedUnit) {
			u.References[1].Declaration, u.References[1].TargetKind = 0, model.TargetColumn
		},
		"column in a symbol": func(u *model.ParsedUnit) {
			u.References[1].Declaration, u.References[1].TargetKind, u.References[1].CandidateTables, u.References[1].Name.Kind = 0, model.TargetColumn, []model.NameExpression{{Kind: model.NameLiteral, Text: "T"}}, model.NameSymbol
		},
		"table of a column in a symbol": func(u *model.ParsedUnit) {
			u.References[1].Declaration, u.References[1].TargetKind, u.References[1].CandidateTables = 0, model.TargetColumn, []model.NameExpression{{Kind: model.NameLiteral, Text: "T"}, {Kind: model.NameSymbol, Text: "T"}}
		},
		"call of a structure":         func(u *model.ParsedUnit) { u.References[0].Declaration = 5 },
		"negative declaration":        func(u *model.ParsedUnit) { u.References[1].Declaration = -1 },
		"unknown declaration":         func(u *model.ParsedUnit) { u.References[1].Declaration = 8 },
		"reference of a procedure":    func(u *model.ParsedUnit) { u.References[1].Declaration = 1 },
		"reference of a variable":     func(u *model.ParsedUnit) { u.References[1].Declaration = 2 },
		"file in a structure":         func(u *model.ParsedUnit) { u.Declarations[5], u.References = fileInside(u.Declarations[5]), nil },
		"file with a kind":            func(u *model.ParsedUnit) { u.Declarations[6].VariableKind = new(model.VariableKindVariable) },
		"file with a linkage":         func(u *model.ParsedUnit) { u.Declarations[6].LinkageName = &model.NameExpression{} },
		"file with a depth":           func(u *model.ParsedUnit) { u.Declarations[6].Depth = 1 },
		"file in an unknown branch":   func(u *model.ParsedUnit) { u.Declarations[6].Branch = 3 },
		"file in a negative branch":   func(u *model.ParsedUnit) { u.Declarations[6].Branch = -1 },
		"variable that may be a call": func(u *model.ParsedUnit) { u.Declarations[1].MayBeCall = true },
		"file that may be a call":     func(u *model.ParsedUnit) { u.Declarations[6].MayBeCall = true },
		"variable in a branch":        func(u *model.ParsedUnit) { u.Declarations[1].Branch = 1 },
		"constant in a structure": func(u *model.ParsedUnit) {
			d := &u.Declarations[5]
			d.VariableKind, d.Qualified, d.Depth, d.MayBeCall = new(model.VariableKindConstant), false, 0, true
			u.Declarations, u.References = u.Declarations[:6], nil
		},
		"branch that ends early":   func(u *model.ParsedUnit) { u.Branches[1].Last = 1 },
		"branch that ends late":    func(u *model.ParsedUnit) { u.Branches[1].Last = 3 },
		"branch in a negative one": func(u *model.ParsedUnit) { u.Branches[0].Around, u.Branches[1].Around = -1, -1 },
		"branch in itself":         func(u *model.ParsedUnit) { u.Branches[0].Around, u.Branches[1].Around = 2, 2 },
		"branch without a block":   func(u *model.ParsedUnit) { u.Branches[0].Block = 0 },
		"branch in a later block":  func(u *model.ParsedUnit) { u.Branches[0].Block, u.Branches[1].Block = 2, 2 },
		"block that starts in another": func(u *model.ParsedUnit) {
			u.Branches = []model.Branch{{Last: 1, Block: 1}, {Last: 2, Block: 1}, {Last: 3, Block: 2}}
		},
		"block in two places": func(u *model.ParsedUnit) {
			u.Branches = []model.Branch{{Last: 1, Block: 1}, {Last: 3, Block: 1}, {Last: 3, Around: 2, Block: 1}}
		},
		"branch that ends after the outer one": func(u *model.ParsedUnit) { u.Branches = append(u.Branches, model.Branch{Last: 3, Around: 1, Block: 3}) },
		"different numbers of alternatives":    func(u *model.ParsedUnit) { u.Branches[1].Alternatives = 0 },
		"too many alternatives":                func(u *model.ParsedUnit) { u.Branches[0].Alternatives, u.Branches[1].Alternatives = 3, 3 },
		"too few alternatives": func(u *model.ParsedUnit) {
			u.Branches = append(u.Branches, model.Branch{Last: 3, Block: 1, Alternatives: 2})
		},
		"file of another scope": func(u *model.ParsedUnit) { u.References[2].Owner = 1; u.References[2].Scope = []string{"P"} },
		"column of a file": func(u *model.ParsedUnit) {
			u.References[2].TargetKind, u.References[2].CandidateTables = model.TargetColumn, []model.NameExpression{{Kind: model.NameLiteral, Text: "T"}}
		},
		"include in a file": func(u *model.ParsedUnit) {
			u.References[2].Type, u.References[2].TargetKind, u.References[2].Place = model.DependencyIncludes, model.TargetFile, model.PlaceStructure
		},
		"known and unknown owner": func(u *model.ParsedUnit) {
			u.References[0].Type, u.References[0].UnknownOwner = model.DependencyIncludes, true
		},
	} {
		order := source("ORDER.rpgle", "dcl-proc p; dcl-s x ind; dcl-s y ind; a(); end-proc; dcl-pr q end-pr; dcl-ds s qualified; dcl-ds n extname('T'); end-ds; end-ds;\n/if defined(A)\ndcl-f f;\n/else\n/endif")
		change(order.Unit)
		files, err := ResolveIncludes([]Source{order})
		if err != nil {
			t.Fatal(err)
		}
		if entities, err := BuildEntities(files); err == nil || entities != nil || !strings.Contains(err.Error(), "ORDER.rpgle") {
			t.Errorf("%s: got %v and error %v", name, entities, err)
		} else if want := map[string]string{"other scope": `declaration 2 (VARIABLE "X")`, "other scope of a call": `reference 1 (CALLS "A")`}[name]; !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v", name, err)
		}
	}
}
