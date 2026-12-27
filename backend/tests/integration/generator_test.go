package integration

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// sources are the files of a project: the content of each path.
type sources map[string]string

// Statements that are used in the sources and, for their lines, in the
// expected reports.
const (
	declareAmount = "dcl-s amount packed(11:2);"
	callPosting   = "postEntry();"
	callSettle    = "startSettle();"
	callLoad      = "loadAmount();"
	include       = "/copy common.rpgleinc"
	selectInLine  = "exec sql select AMOUNT into :amount from ORDERS where ID = 1;"
	selectInLines = "exec sql select AMOUNT into :amount\n    from ORDERS where ID = 1;"
	loadAmount    = "dcl-proc loadAmount;\n  " + declareAmount + "\n  " + selectInLines + "\nend-proc;"
	end           = "*inlr = *on;\nreturn;\n"
)

const badFile = "BAD.rpgle"

func appName(i int) string { return fmt.Sprintf("APP%04d", i) }

func postingFile(library string) string { return library + "/POSTENTRY.sqlrpgle" }

func prototype(name, program string) string {
	return "dcl-pr " + name + " extpgm('" + program + "');\nend-pr;\n"
}

// massDependency is a project in which the given number of programs uses the
// same copybook, program and table.
func massDependency(programs int) sources {
	files := sources{
		"POSTENTRY.rpgle": "**FREE\n" + end,
		"common.rpgleinc": "**FREE\n" + prototype("postEntry", "POSTENTRY"),
	}
	for i := range programs {
		files[appName(i)+".sqlrpgle"] = "**FREE\n" + include + "\n" + declareAmount + "\n" + selectInLine + "\n" + callPosting + "\n" + end
	}
	return files
}

// settlement is a project with several levels: programs call SETTLE, which
// calls POSTENTRY, which has the only access to the table in a procedure. Each
// library contains a program POSTENTRY.
func settlement(programs int, libraries ...string) sources {
	files := sources{
		"common.rpgleinc": "**FREE\n" + prototype("startSettle", "SETTLE"),
		"SETTLE.rpgle":    "**FREE\n" + prototype("postEntry", "POSTENTRY") + callPosting + "\n" + end,
	}
	for i := range programs {
		files[appName(i)+".rpgle"] = "**FREE\n" + include + "\n" + callSettle + "\n" + end
	}
	for _, library := range libraries {
		files[postingFile(library)] = "**FREE\n" + callLoad + "\n" + end + "\n" + loadAmount + "\n"
	}
	return files
}

// with returns the project with one more or another file.
func (s sources) with(path, content string) sources {
	changed := maps.Clone(s)
	changed[path] = content
	return changed
}

// damaged returns the project with a file that is not text.
func (s sources) damaged() sources { return s.with(badFile, "**FREE\n\x00") }

// withCRLF returns the project with the line ends of Windows.
func (s sources) withCRLF() sources {
	changed := sources{}
	for path, content := range s {
		changed[path] = strings.ReplaceAll(content, "\n", "\r\n")
	}
	return changed
}

func (s sources) paths() []string { return slices.Sorted(maps.Keys(s)) }

// shuffled returns the paths in an order that depends only on the seed.
func (s sources) shuffled(seed uint64) []string {
	paths := s.paths()
	rand.New(rand.NewPCG(seed, 0)).Shuffle(len(paths), func(i, j int) { paths[i], paths[j] = paths[j], paths[i] })
	return paths
}

// write creates the files with the given paths in this order.
func (s sources) write(t testing.TB, root string, paths []string) {
	t.Helper()
	for _, path := range paths {
		file := filepath.Join(root, filepath.FromSlash(path))
		noError(t, os.MkdirAll(filepath.Dir(file), 0o777))
		noError(t, os.WriteFile(file, []byte(s[path]), 0o666))
	}
}

// TestGenerators compares some files with the text in the description of the
// projects.
func TestGenerators(t *testing.T) {
	mass, enterprise := massDependency(1000), settlement(32, "LIBA", "LIBB")
	if len(mass) != 1002 || len(enterprise) != 36 || len(settlement(32, "LIBA")) != 35 || len(enterprise.damaged()) != 37 {
		t.Errorf("got %d and %d files", len(mass), len(enterprise))
	}
	posting := `**FREE
loadAmount();
*inlr = *on;
return;

dcl-proc loadAmount;
  dcl-s amount packed(11:2);
  exec sql select AMOUNT into :amount
    from ORDERS where ID = 1;
end-proc;
`
	for _, tt := range []struct {
		files      sources
		path, want string
	}{
		{mass, "APP0999.sqlrpgle", "**FREE\n/copy common.rpgleinc\ndcl-s amount packed(11:2);\nexec sql select AMOUNT into :amount from ORDERS where ID = 1;\npostEntry();\n*inlr = *on;\nreturn;\n"},
		{mass, "POSTENTRY.rpgle", "**FREE\n*inlr = *on;\nreturn;\n"},
		{mass, "common.rpgleinc", "**FREE\ndcl-pr postEntry extpgm('POSTENTRY');\nend-pr;\n"},
		{enterprise, "APP0031.rpgle", "**FREE\n/copy common.rpgleinc\nstartSettle();\n*inlr = *on;\nreturn;\n"},
		{enterprise, "SETTLE.rpgle", "**FREE\ndcl-pr postEntry extpgm('POSTENTRY');\nend-pr;\npostEntry();\n*inlr = *on;\nreturn;\n"},
		{enterprise, "common.rpgleinc", "**FREE\ndcl-pr startSettle extpgm('SETTLE');\nend-pr;\n"},
		{enterprise, "LIBA/POSTENTRY.sqlrpgle", posting}, {enterprise, "LIBB/POSTENTRY.sqlrpgle", posting},
		{enterprise.damaged(), "BAD.rpgle", "**FREE\n\x00"},
		{enterprise.withCRLF(), "common.rpgleinc", "**FREE\r\ndcl-pr startSettle extpgm('SETTLE');\r\nend-pr;\r\n"},
	} {
		if got := tt.files[tt.path]; got != tt.want {
			t.Errorf("%s: got\n%s", tt.path, got)
		}
	}
}
