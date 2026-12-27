package rpgle

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"strings"
	"testing"

	"legacyscope/internal/lexer"
	"legacyscope/internal/model"
)

const expectedDir = "../../../tests/fixtures/expected"

// fixture is the part of the expected results that the parser decides alone.
type fixture struct {
	Variables  int
	FileStates []struct{ Path, Role, Status string }
	Entities   []struct {
		ID, Kind, OwnerID string
		DataType          *string
	}
}

func readFixture(t *testing.T, name string, target any) {
	t.Helper()
	content, err := os.ReadFile(path.Join(expectedDir, name))
	if err == nil {
		err = json.Unmarshal(content, target)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// resolved is what the resolver will make of a variable.
type resolved struct {
	kind     model.VariableKind
	dataType string
	ownerID  string
}

// resolveVariables returns the variables of a file by their identifiers.
func resolveVariables(owner model.Unit, unit model.ParsedUnit) map[string]resolved {
	procedures := map[string]bool{}
	variables := map[string]resolved{}
	for _, d := range unit.Declarations {
		if d.Kind == model.DeclarationProcedure {
			procedures[d.Name] = true
		}
		if d.Kind != model.DeclarationVariable {
			continue
		}
		parent := owner.Owner
		for i, name := range d.Scope {
			if i == 0 && procedures[name] {
				parent = owner.Procedure(name)
			} else {
				parent = parent.Variable(name)
			}
		}
		dataType := "null"
		if d.DataType != nil {
			dataType = *d.DataType
		}
		variables[parent.Variable(d.Name).ID()] = resolved{*d.VariableKind, dataType, parent.ID()}
	}
	return variables
}

// The expected results were written by hand from the documents, so they check
// the parser independently.
func TestExpectedVariables(t *testing.T) {
	samples := readSamples(t)
	scenarios := []string{"01-basic", "02-procedures", "03-program-calls", "04-copybooks", "05-embedded-sql", "06-native-files", "07-dynamic-references", "08-circular-dependencies", "09-unsupported-syntax", "10-ambiguous-references"}
	checked := 0
	for _, scenario := range scenarios {
		var file struct{ Expected fixture }
		readFixture(t, scenario+"/expectations.json", &file)
		variables := map[string]resolved{}
		for _, state := range file.Expected.FileStates {
			text, ok := samples[scenario+"/"+state.Path]
			if !ok || state.Status == "SKIPPED" || state.Status == "FAILED" {
				continue
			}
			name, _, _ := strings.Cut(path.Base(state.Path), ".")
			owner := model.ProgramUnit(name)
			if state.Role == "COPYBOOK" {
				owner = model.CopybookUnit(state.Path)
			} else if name == "PAYMENT" && scenario == "10-ambiguous-references" {
				owner = model.ProgramUnitAt(name, state.Path)
			}
			for id, v := range resolveVariables(owner, Parse(sourceFile(state.Path), text)) {
				variables[id] = v
			}
		}
		if len(variables) != file.Expected.Variables {
			t.Errorf("%s: got %d variables, want %d", scenario, len(variables), file.Expected.Variables)
		}
		for _, entity := range file.Expected.Entities {
			if !strings.HasPrefix(entity.ID, "variable:") {
				continue
			}
			checked++
			got, ok := variables[entity.ID]
			if !ok || string(got.kind) != entity.Kind ||
				entity.OwnerID != "" && got.ownerID != entity.OwnerID || entity.DataType != nil && got.dataType != *entity.DataType {
				t.Errorf("%s: %s: got %+v, want %+v", scenario, entity.ID, got, entity)
			}
		}
	}
	if checked < 20 {
		t.Errorf("only %d variables were compared in detail", checked)
	}
}

func TestExpectedOrderDemo(t *testing.T) {
	var report struct {
		Variables  []model.Variable
		Procedures []model.Procedure
	}
	readFixture(t, "11-order-demo/analyze.json", &report)
	unit := Parse(sourceFile("ORDER.sqlrpgle"), readSamples(t)["11-order-demo/ORDER.sqlrpgle"])
	got := resolveVariables(model.ProgramUnit("ORDER"), unit)
	if len(got) != len(report.Variables) {
		t.Errorf("got %d variables, want %d", len(got), len(report.Variables))
	}
	locations := map[string]model.SourceLocation{}
	for _, d := range unit.Declarations {
		locations[d.Name] = d.Location
	}
	for _, want := range report.Variables {
		if got := got[want.ID]; got != (resolved{want.Kind, *want.DataType, want.OwnerID}) || locations[want.Name] != want.Location {
			t.Errorf("%s: got %+v at %+v, want %+v", want.ID, got, locations[want.Name], want)
		}
	}
	for _, want := range report.Procedures {
		if !want.External && locations[want.Name] != *want.Location {
			t.Errorf("%s: got %+v, want %+v", want.ID, locations[want.Name], *want.Location)
		}
	}
}

// Every expected dependency that does not come from SQL needs a reference on
// the same lines and with the same owner. For SQL, see
// TestExpectedSQLDependencies.
func TestExpectedDependencies(t *testing.T) {
	type dependency struct {
		Source, Target, Type string
		Evidence             model.SourceLocation
	}
	samples := readSamples(t)
	check := func(scenario string, dependencies []dependency) (checked int) {
		for _, d := range dependencies {
			text := samples[scenario+"/"+d.Evidence.File]
			if isSQL := strings.Contains(strings.ToLower(strings.Split(text, "\n")[d.Evidence.StartLine-1]), "exec sql"); isSQL ||
				d.Type != "CALLS" && d.Type != "INCLUDES" && d.Type != "REFERENCES" {
				continue
			}
			checked++
			owner := ""
			if name, isProcedure := strings.CutPrefix(d.Source, "procedure:"); isProcedure {
				owner = name[strings.LastIndexByte(name, '.')+1:]
			}
			found := false
			for _, r := range Parse(sourceFile(d.Evidence.File), text).References {
				table := r.Name.Text
				if r.Name.Qualifier != nil {
					table = *r.Name.Qualifier + "." + table
				}
				found = found || string(r.Type) == d.Type && r.Location == d.Evidence && strings.Join(r.Scope, "/") == owner &&
					(d.Type != "REFERENCES" || "table:"+table == d.Target)
			}
			if !found {
				t.Errorf("%s: there is no reference for %+v", scenario, d)
			}
		}
		return checked
	}

	checked := 0
	for _, scenario := range []string{"01-basic", "02-procedures", "03-program-calls", "04-copybooks", "05-embedded-sql", "06-native-files", "07-dynamic-references", "08-circular-dependencies", "09-unsupported-syntax", "10-ambiguous-references"} {
		var file struct {
			Expected struct{ Dependencies []dependency }
		}
		readFixture(t, scenario+"/expectations.json", &file)
		checked += check(scenario, file.Expected.Dependencies)
	}
	var report struct{ Dependencies []dependency }
	readFixture(t, "11-order-demo/analyze.json", &report)
	if n := check("11-order-demo", report.Dependencies); n != 3 {
		t.Errorf("compared %d dependencies of the order demo, want 3", n)
	}
	if checked < 20 {
		t.Errorf("only %d dependencies were compared", checked)
	}
}

// The references from SQL must become exactly the expected dependencies, no
// more and no fewer. The test takes over the work of the resolver.
func TestExpectedSQLDependencies(t *testing.T) {
	type dependency struct {
		Source, Target, Type, Resolution string
		AllColumns                       bool
		Evidence                         model.SourceLocation
	}
	samples := readSamples(t)
	checked := 0
	for _, scenario := range []string{"05-embedded-sql", "07-dynamic-references", "09-unsupported-syntax", "10-ambiguous-references", "11-order-demo"} {
		isSQL := func(l model.SourceLocation) bool {
			return strings.Contains(strings.Split(samples[scenario+"/"+l.File], "\n")[l.StartLine-1], "exec sql")
		}
		var file struct {
			Expected     struct{ Dependencies []dependency }
			Dependencies []dependency
		}
		if scenario == "11-order-demo" {
			readFixture(t, scenario+"/analyze.json", &file)
		} else {
			readFixture(t, scenario+"/expectations.json", &file)
		}
		want := map[dependency]bool{}
		for _, d := range append(file.Dependencies, file.Expected.Dependencies...) {
			if isSQL(d.Evidence) {
				want[d] = true
			}
		}

		schemas := map[string][]*string{} // with which a table is used
		var references []model.Reference
		for name, text := range samples {
			if name, ok := strings.CutPrefix(name, scenario+"/"); ok {
				for _, r := range Parse(sourceFile(name), text).References {
					if isSQL(r.Location) {
						references = append(references, r)
					}
					if r.TargetKind == model.TargetTable && r.Name.Qualifier != nil {
						schemas[r.Name.Text] = append(schemas[r.Name.Text], r.Name.Qualifier)
					}
				}
			}
		}
		got := map[dependency]bool{}
		for _, r := range references {
			name, _, _ := strings.Cut(path.Base(r.Location.File), ".")
			source := model.ProgramUnit(name).ID()
			if len(r.Scope) > 0 {
				source = model.ProgramUnit(name).Procedure(r.Scope[0]).ID()
			}
			tables := r.CandidateTables
			if r.TargetKind == model.TargetTable {
				tables = []model.NameExpression{r.Name}
			}
			targets := map[string]bool{}
			for _, table := range tables {
				uses := []*string{table.Qualifier}
				if table.Qualifier == nil {
					uses = append(uses, schemas[table.Text]...)
				}
				for _, schema := range uses {
					if r.TargetKind == model.TargetTable {
						targets[model.TableID(schema, table.Text)] = true
					} else {
						targets[model.ColumnID(schema, table.Text, r.Name.Text)] = true
					}
				}
			}
			resolution := "EXACT"
			if len(targets) > 1 {
				resolution = "AMBIGUOUS"
			}
			for target := range targets {
				got[dependency{source, target, string(r.Type), resolution, r.AllColumns, r.Location}] = true
			}
		}
		for d := range want {
			checked++
			if !got[d] {
				t.Errorf("%s: there is no reference for %+v", scenario, d)
			}
		}
		for d := range got {
			if !want[d] {
				t.Errorf("%s: %+v is not expected", scenario, d)
			}
		}
	}
	if checked < 45 {
		t.Errorf("only %d dependencies were compared", checked)
	}
}

// Diagnostics of all samples. Those of files that are skipped later are here,
// too, because the parser cannot know that.
func TestParseSamples(t *testing.T) {
	want := map[string]string{
		"04-copybooks/QRPGLEREF/TAXPR.rpgle":                   "UNSUPPORTED_SYNTAX@12-13",
		"04-copybooks/QRPGLESRC/PAYROLL.rpgle":                 "UNSUPPORTED_SYNTAX@4-5 UNSUPPORTED_SYNTAX@8-9",
		"04-copybooks/QRPGLESRC/PAYUTIL.rpgle":                 "UNSUPPORTED_SYNTAX@3-5",
		"06-native-files/CUSTINQ.rpgle":                        "UNSUPPORTED_NATIVE_IO@7-7",
		"06-native-files/PRICEUPD.rpgle":                       "UNSUPPORTED_NATIVE_IO@7-7 UNSUPPORTED_NATIVE_IO@10-10 UNSUPPORTED_NATIVE_IO@13-13",
		"06-native-files/REGIONLD.rpgle":                       "UNSUPPORTED_NATIVE_IO@7-7 UNSUPPORTED_NATIVE_IO@10-10 UNSUPPORTED_NATIVE_IO@11-11 UNSUPPORTED_NATIVE_IO@29-29",
		"07-dynamic-references/FILELOAD.rpgle":                 "UNSUPPORTED_NATIVE_IO@6-6",
		"08-circular-dependencies/copybooks/address.rpgleinc":  "CONDITIONAL_COMPILATION@2-2",
		"08-circular-dependencies/copybooks/customer.rpgleinc": "CONDITIONAL_COMPILATION@2-2",
		"07-dynamic-references/BATCHRUN.sqlrpgle":              "DYNAMIC_SQL@45-45 DYNAMIC_SQL@47-47",
		"09-unsupported-syntax/INVCHECK.sqlrpgle":              "UNSUPPORTED_SYNTAX@7-7 SYNTAX_ERROR@16-16 SYNTAX_ERROR@21-21 UNSUPPORTED_SQL@24-28 UNSUPPORTED_SQL@31-34",
		"09-unsupported-syntax/NOENDPRC.rpgle":                 "SYNTAX_ERROR@10-10",
		"09-unsupported-syntax/PAYROLL.rpgle":                  "UNSUPPORTED_SYNTAX@2-4",
	}
	for name, text := range readSamples(t) {
		unit := Parse(sourceFile(name), text)
		checkUnit(t, text, unit)
		var got []string
		for _, d := range unit.Diagnostics {
			got = append(got, fmt.Sprintf("%s@%d-%d", d.Code, d.Location.StartLine, d.Location.EndLine))
		}
		if got := strings.Join(got, " "); got != want[name] {
			t.Errorf("%s: got %q, want %q", name, got, want[name])
		}
		if want := lexer.DetectFormat(text) != lexer.FormatFree; unit.CopybookOnly != want {
			t.Errorf("%s: CopybookOnly is %t", name, unit.CopybookOnly)
		}
	}
}

func TestSampleDeclarations(t *testing.T) {
	samples := readSamples(t)
	tests := []struct {
		name                              string
		variables, procedures, prototypes int
		want                              []string // some of the declarations, in order
	}{
		{"01-basic/INVENTORY.rpgle", 19, 0, 0, []string{"CONSTANT MAX_ITEMS @7-7", "CONSTANT FIELD_SEPARATOR = LITERAL(;) @9-9", "VARIABLE REPORTLINE varchar(120) @21-22",
			"DATA_STRUCTURE STOCKITEM @25-25", "SUBFIELD STOCKITEM/CODE char(10) @26-26", "SUBFIELD BATCHYEAR char(4) @34-34"}},
		{"02-procedures/ORDERCALC.rpgle", 7, 2, 4, []string{"PROTOTYPE LINETOTAL -> PROCEDURE LITERAL(LINETOTAL) @7-7", "PROTOTYPE ROUNDAMOUNT -> PROCEDURE LITERAL(roundAmount) @18-18",
			"PARAMETER ORDERQUANTITY int(10) @28-28", "PROCEDURE LINETOTAL @46-53", "PARAMETER LINETOTAL/QUANTITY int(10) @48-48", "PROCEDURE LOGTOTAL @55-60", "VARIABLE LOGTOTAL/MESSAGE varchar(50) @56-56"}},
		{"02-procedures/TAXLIB.rpgle", 3, 2, 0, []string{"PROCEDURE CALCTAX -> PROCEDURE LITERAL(CALCTAX) @8-14", "PROCEDURE ROUNDAMOUNT -> PROCEDURE LITERAL(roundAmount) @16-22"}},
		{"03-program-calls/ORDER.rpgle", 3, 0, 4, []string{"PROTOTYPE PAYMENT -> PROGRAM LITERAL(PAYMENT) @7-7", "PROTOTYPE PRINTINVOICE -> PROGRAM LITERAL(BILLING:INVOICE) @13-13",
			"PROTOTYPE RESERVESTOCK -> PROGRAM LITERAL(STOCKRSV) @18-18", "PROTOTYPE NOTIFYSALES -> PROGRAM LITERAL(NOTIFY) @23-23"}},
		{"04-copybooks/copybooks/pricing.rpgleinc", 3, 0, 1, []string{"DATA_STRUCTURE PRICEREQUEST @5-5", "SUBFIELD PRICEREQUEST/ITEMCODE char(10) @6-6", "SUBFIELD PRICEREQUEST/QUANTITY int(10) @7-7",
			"PROTOTYPE GETPRICE -> PROGRAM LITERAL(PRICING) @10-10"}},
		{"04-copybooks/QRPGLEREF/TAXPR.rpgle", 1, 0, 1, []string{"CONSTANT STANDARD_RATE @4-4", "PROTOTYPE CALCTAX -> PROGRAM LITERAL(TAXCALC) @6-6"}},
		{"06-native-files/REGIONLD.rpgle", 3, 1, 0, []string{"PARAMETER REGIONFILE char(21) @14-14", "PARAMETER EXPORTFILE char(21) @15-15", "PROCEDURE LOADRATES @28-34", "DATA_STRUCTURE LOADRATES/RATEROW @30-30"}},
		{"07-dynamic-references/BATCHRUN.sqlrpgle", 5, 0, 4, []string{"CONSTANT NIGHTLY_REPORT = LITERAL(NIGHTRPT) @6-6", "VARIABLE COMPLETIONHANDLER pointer(*proc) @9-9", "PROTOTYPE RUNNIGHTLYREPORT -> PROGRAM SYMBOL(NIGHTLY_REPORT) @14-14",
			"PROTOTYPE RUNREPORT -> PROGRAM SYMBOL(REPORTPROGRAM) @18-18", "PROTOTYPE RUNHANDLER -> PROCEDURE SYMBOL(COMPLETIONHANDLER) @22-22", "PROTOTYPE RUNCOMMAND -> PROGRAM LITERAL(QCMDEXC) @26-26"}},
		{"09-unsupported-syntax/NOENDPRC.rpgle", 0, 2, 0, []string{"PROCEDURE STARTCHECK @10-11", "PROCEDURE FINISHCHECK @14-16"}},
		{"11-order-demo/ORDER.sqlrpgle", 3, 1, 0, []string{"PARAMETER CUSTOMERID int(10) @7-7", "VARIABLE CUSTOMERNAME varchar(50) @10-10", "PROCEDURE NOTIFYCUSTOMER @23-29", "PARAMETER NOTIFYCUSTOMER/NAME varchar(50) @25-25"}},
		{"11-order-demo/copybooks/invoice.rpgleinc", 0, 0, 1, []string{"PROTOTYPE PRINTINVOICE -> PROGRAM LITERAL(INVOICE) @2-2"}},
	}
	for _, tt := range tests {
		unit := Parse(sourceFile("a.rpgle"), samples[tt.name])
		counts := map[model.DeclarationKind]int{}
		rest := tt.want
		for _, d := range unit.Declarations {
			counts[d.Kind]++
			if len(rest) > 0 && describeDeclaration(d) == rest[0] {
				rest = rest[1:]
			}
		}
		if len(rest) > 0 {
			t.Errorf("%s: %s is missing in\n%s", tt.name, rest[0], describeDeclarations(unit.Declarations))
		}
		if counts[model.DeclarationVariable] != tt.variables || counts[model.DeclarationProcedure] != tt.procedures || counts[model.DeclarationPrototype] != tt.prototypes {
			t.Errorf("%s: got %v, want %d variables, %d procedures and %d prototypes", tt.name, counts, tt.variables, tt.procedures, tt.prototypes)
		}
	}
}
