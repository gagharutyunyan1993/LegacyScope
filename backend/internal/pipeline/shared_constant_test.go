package pipeline

import (
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// A copybook with a constant that can also be a call, a program that uses its
// name inside a procedure, and another one where the name is a prototype.
const (
	doubtfulCopybook = "dcl-c\nK ('REAL');\n"
	usesConstant     = "dcl-c K 'TARGET';\ndcl-proc P;\n/copy F.rpgleinc\ndcl-pr runIt extpgm(K) end-pr;\nrunIt();\nend-proc;"
	hasPrototype     = "/copy F.rpgleinc\ndcl-pr K extpgm('REAL') end-pr;\nK();"

	ofUser      = "procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:4"
	ofPrototype = "program:B CALLS program:REAL B.rpgle:4\nprogram:B INCLUDES file:F.rpgleinc B.rpgle:2"
	isCall      = "F.rpgleinc:2 SYNTAX_ERROR"

	keptConstant = "@F.rpgleinc:K CONSTANT - F.rpgleinc:2"
	ownConstant  = "APP.K CONSTANT - APP.rpgle:2"
)

func withPrograms(files map[string]string) map[string]string {
	files["REAL.rpgle"], files["TARGET.rpgle"] = "*inlr = *on;", "*inlr = *on;"
	return files
}

func inLines(parts ...string) string { return strings.Join(parts, "\n") }

// ISSUE-122: whether the copybook declares a constant depends on the place
// where its name is used. No program changes the meaning in another one.
func TestSharedAmbiguousConstants(t *testing.T) {
	app := func(second, last string) string { // the name is used in the procedure P
		return "dcl-c K 'TARGET';\ndcl-proc P;\n/copy F.rpgleinc\n" + second + "\n" + last + "\nend-proc;"
	}
	procedures := func(first, second string) string { return "dcl-c K 'TARGET';\n" + first + second }
	use := func(name string) string {
		return "dcl-proc " + name + ";\n/copy F.rpgleinc\ndcl-pr runIt extpgm(K) end-pr;\nrunIt();\nend-proc;\n"
	}
	call := func(name string) string {
		return "dcl-proc " + name + ";\n/copy F.rpgleinc\ndcl-pr K extpgm('REAL') end-pr;\nK();\nend-proc;\n"
	}
	checkFragments(t, []fragmentCase{
		{name: "1 two programs", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "APP.rpgle:6 DYNAMIC_CALL", isCall), variables: inLines(keptConstant, ownConstant)},
		{name: "2 two procedures", files: withPrograms(map[string]string{"APP.rpgle": procedures(use("P"), call("Q")), "F.rpgleinc": doubtfulCopybook}),
			want:      inLines("procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:4", "procedure:APP.Q CALLS program:REAL APP.rpgle:11", "procedure:APP.Q INCLUDES file:F.rpgleinc APP.rpgle:9", "APP.rpgle:6 DYNAMIC_CALL", isCall),
			variables: inLines(keptConstant, ownConstant)},
		{name: "3 only the first of three", files: withPrograms(map[string]string{"APP.rpgle": procedures(call("P"), use("Q")+use("R")), "F.rpgleinc": doubtfulCopybook}),
			want: inLines("procedure:APP.P CALLS program:REAL APP.rpgle:6", "procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:4", "procedure:APP.Q INCLUDES file:F.rpgleinc APP.rpgle:9",
				"procedure:APP.R INCLUDES file:F.rpgleinc APP.rpgle:14", "APP.rpgle:11 DYNAMIC_CALL", "APP.rpgle:16 DYNAMIC_CALL", isCall), variables: inLines(keptConstant, ownConstant)},
		{name: "4 only the last of three", files: withPrograms(map[string]string{"APP.rpgle": procedures(use("P"), use("Q")+call("R")), "F.rpgleinc": doubtfulCopybook}),
			want: inLines("procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:4", "procedure:APP.Q INCLUDES file:F.rpgleinc APP.rpgle:9", "procedure:APP.R CALLS program:REAL APP.rpgle:16",
				"procedure:APP.R INCLUDES file:F.rpgleinc APP.rpgle:14", "APP.rpgle:6 DYNAMIC_CALL", "APP.rpgle:11 DYNAMIC_CALL", isCall), variables: inLines(keptConstant, ownConstant)},
		{name: "5 all", files: withPrograms(map[string]string{"B.rpgle": hasPrototype, "C.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofPrototype, strings.NewReplacer(":B ", ":C ", "B.rpgle", "C.rpgle").Replace(ofPrototype), isCall), variables: keptConstant},
		{name: "6 none", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "/copy F.rpgleinc\ndcl-pr runIt extpgm(K) end-pr;\nrunIt();", "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, "program:B INCLUDES file:F.rpgleinc B.rpgle:2", "APP.rpgle:6 DYNAMIC_CALL", "B.rpgle:4 DYNAMIC_CALL"), variables: inLines(keptConstant, ownConstant)},
		{name: "7 prototype in another copybook", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "/copy F.rpgleinc\n/copy G.rpgleinc\nK();", "F.rpgleinc": doubtfulCopybook, "G.rpgleinc": "dcl-pr K extpgm('REAL') end-pr;"}),
			want: inLines(ofUser, ofPrototype, "program:B INCLUDES file:G.rpgleinc B.rpgle:3", "APP.rpgle:6 DYNAMIC_CALL", isCall), variables: inLines(keptConstant, ownConstant)},
		{name: "8 prototype in a nested copybook", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "/copy F.rpgleinc\n/copy G.rpgleinc\nK();", "F.rpgleinc": doubtfulCopybook, "G.rpgleinc": "/copy H.rpgleinc", "H.rpgleinc": "dcl-pr K extpgm('REAL') end-pr;"}),
			want:      inLines("file:G.rpgleinc INCLUDES file:H.rpgleinc G.rpgleinc:2", ofUser, ofPrototype, "program:B INCLUDES file:G.rpgleinc B.rpgle:3", "APP.rpgle:6 DYNAMIC_CALL", isCall),
			variables: inLines(keptConstant, ownConstant)},
		{name: "9 local procedure", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "/copy F.rpgleinc\nK();\n\ndcl-proc K;\nend-proc;", "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, "program:B CALLS procedure:B.K B.rpgle:3", "program:B INCLUDES file:F.rpgleinc B.rpgle:2", "APP.rpgle:6 DYNAMIC_CALL", isCall), variables: inLines(keptConstant, ownConstant)},
		{name: "10 procedure that is not visible", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "K();\ndcl-proc K export;\nend-proc;", "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, "program:B CALLS procedure:B.K B.rpgle:2", "APP.rpgle:6 DYNAMIC_CALL"), variables: inLines(keptConstant, ownConstant)},
		{name: "11 nearer variable", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "dcl-pr K extpgm('REAL') end-pr;\ndcl-proc P;\n/copy F.rpgleinc\ndcl-s K char(10);\ndcl-pr runIt extpgm(K) end-pr;\nrunIt();\nend-proc;", "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, "procedure:B.P INCLUDES file:F.rpgleinc B.rpgle:4", "APP.rpgle:6 DYNAMIC_CALL", "B.rpgle:7 DYNAMIC_CALL"), variables: inLines(keptConstant, ownConstant, "B.P.K VARIABLE char(10) B.rpgle:5")},
		{name: "12 nearer array", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "dcl-pr K extpgm('REAL') end-pr;\ndcl-proc P;\n/copy F.rpgleinc\ndcl-s K char(10) dim(5);\nx = K(1);\nend-proc;", "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, "procedure:B.P INCLUDES file:F.rpgleinc B.rpgle:4", "APP.rpgle:6 DYNAMIC_CALL"), variables: inLines(keptConstant, ownConstant, "B.P.K VARIABLE char(10) B.rpgle:5")},
		{name: "13 nearer constant", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": "dcl-pr K extpgm('REAL') end-pr;\ndcl-proc P;\n/copy F.rpgleinc\ndcl-c K 'TARGET';\ndcl-pr runIt extpgm(K) end-pr;\nrunIt();\nend-proc;", "F.rpgleinc": doubtfulCopybook}),
			want:      inLines(ofUser, "procedure:B.P CALLS program:TARGET B.rpgle:7", "procedure:B.P INCLUDES file:F.rpgleinc B.rpgle:4", "APP.rpgle:6 DYNAMIC_CALL"),
			variables: inLines(keptConstant, ownConstant, "B.P.K CONSTANT - B.rpgle:5")},
		{name: "14 extpgm", files: withPrograms(map[string]string{"APP.rpgle": app("dcl-pr runIt extpgm(K) end-pr;", "runIt();"), "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "APP.rpgle:6 DYNAMIC_CALL", isCall)},
		{name: "15 extproc", files: withPrograms(map[string]string{"APP.rpgle": app("dcl-pr runIt extproc(K) end-pr;", "runIt();"), "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "APP.rpgle:6 DYNAMIC_CALL", isCall)},
		{name: "16 extfile", files: withPrograms(map[string]string{"APP.rpgle": app("dcl-f X disk(80) extfile(K);", ""), "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "APP.rpgle:5 DYNAMIC_FILE", "APP.rpgle:5 UNSUPPORTED_NATIVE_IO", isCall)},
		{name: "17 extdesc", files: withPrograms(map[string]string{"APP.rpgle": app("dcl-f X disk extdesc(K) extfile(*extdesc);", ""), "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "APP.rpgle:5 DYNAMIC_FILE", "APP.rpgle:5 UNSUPPORTED_NATIVE_IO", isCall)},
		{name: "18 extname", files: withPrograms(map[string]string{"APP.rpgle": app("dcl-ds D extname(K) end-ds;", ""), "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "APP.rpgle:5 DYNAMIC_FILE", isCall)},
		// The name of an exported procedure is looked up inside of it. Another
		// module must not find the procedure under the name in the wrong constant.
		{name: "19 symbolic export", files: withPrograms(map[string]string{"APP.rpgle": "dcl-c K 'work';\ndcl-proc P export;\ndcl-pi *n extproc(K) end-pi;\n/copy F.rpgleinc\nend-proc;", "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook,
			"C.rpgle": "dcl-pr work extproc('work') end-pr;\nwork();"}),
			want: inLines("procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:5", ofPrototype, "program:C CALLS procedure:work C.rpgle:3", "APP.rpgle:3 DYNAMIC_CALL", "C.rpgle:3 UNKNOWN_PROCEDURE", isCall)},
		{name: "20 several names", files: withPrograms(map[string]string{
			"APP.rpgle": "dcl-c K 'TARGET';\ndcl-c L 'TARGET';\ndcl-proc P;\n/copy F.rpgleinc\ndcl-pr one extpgm(K) end-pr;\ndcl-pr two extpgm(L) end-pr;\none();\ntwo();\nend-proc;",
			"B.rpgle":   hasPrototype, "C.rpgle": "/copy F.rpgleinc\ndcl-pr L extpgm('REAL') end-pr;\nL();", "F.rpgleinc": doubtfulCopybook + "dcl-c\nL (1);\ndcl-c\nM (1);"}),
			want: inLines("procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:5", ofPrototype, "program:C CALLS program:REAL C.rpgle:4", "program:C INCLUDES file:F.rpgleinc C.rpgle:2",
				"APP.rpgle:8 DYNAMIC_CALL", "APP.rpgle:9 DYNAMIC_CALL", isCall, "F.rpgleinc:4 SYNTAX_ERROR"),
			variables: inLines(keptConstant, "@F.rpgleinc:L CONSTANT - F.rpgleinc:4", "@F.rpgleinc:M CONSTANT - F.rpgleinc:6", ownConstant, "APP.L CONSTANT - APP.rpgle:3")},
		{name: "21 two chains", files: withPrograms(map[string]string{"APP.rpgle": strings.ReplaceAll(usesConstant, "F.", "C1."), "B.rpgle": strings.ReplaceAll(hasPrototype, "F.", "C2."), "C1.rpgleinc": "/copy F.rpgleinc", "C2.rpgleinc": "/copy F.rpgleinc", "F.rpgleinc": doubtfulCopybook}),
			want: inLines("file:C1.rpgleinc INCLUDES file:F.rpgleinc C1.rpgleinc:2", "file:C2.rpgleinc INCLUDES file:F.rpgleinc C2.rpgleinc:2", strings.ReplaceAll(ofUser, "F.", "C1."), strings.ReplaceAll(ofPrototype, "F.", "C2."),
				"APP.rpgle:6 DYNAMIC_CALL", isCall), variables: inLines(keptConstant, ownConstant)},
		{name: "22 circle", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": hasPrototype, "F.rpgleinc": doubtfulCopybook + "/copy G.rpgleinc", "G.rpgleinc": "/copy F.rpgleinc"}),
			want:      inLines("file:F.rpgleinc INCLUDES file:G.rpgleinc F.rpgleinc:4", "file:G.rpgleinc INCLUDES file:F.rpgleinc G.rpgleinc:2", ofUser, ofPrototype, "APP.rpgle:6 DYNAMIC_CALL", isCall, "F.rpgleinc:4 CIRCULAR_INCLUDE"),
			variables: inLines(keptConstant, ownConstant)},
		{name: "23 enumeration", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "B.rpgle": hasPrototype, "C.rpgle": "dcl-enum e;\n/copy F.rpgleinc\nend-enum;", "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, ofPrototype, "program:C INCLUDES file:F.rpgleinc C.rpgle:3", "APP.rpgle:6 DYNAMIC_CALL", "C.rpgle:2 UNSUPPORTED_SYNTAX", isCall), variables: inLines(keptConstant, ownConstant)},
		// The name in the prototype belongs to the place where the copybook with
		// the prototype is included, not to that of the constant.
		{name: "symbolic name of the prototype", files: withPrograms(map[string]string{"APP.rpgle": "/copy C.rpgleinc\ndcl-c NAME 'REAL';\ndcl-proc P;\n/copy F.rpgleinc\ndcl-c NAME 'TARGET';\nK();\nend-proc;",
			"C.rpgleinc": "dcl-pr K extpgm(NAME) end-pr;", "F.rpgleinc": doubtfulCopybook}),
			want: inLines("procedure:APP.P CALLS program:REAL APP.rpgle:7", "procedure:APP.P INCLUDES file:F.rpgleinc APP.rpgle:5", "program:APP INCLUDES file:C.rpgleinc APP.rpgle:2", isCall)},
		// Without the program with the prototype, the rest is the same: see 1.
		{name: "24 without a conflict", files: withPrograms(map[string]string{"APP.rpgle": usesConstant, "F.rpgleinc": doubtfulCopybook}),
			want: inLines(ofUser, "APP.rpgle:6 DYNAMIC_CALL"), variables: inLines(keptConstant, ownConstant)},
	})
}

// The project of the review with its impact.
func TestImpactOfSharedConstants(t *testing.T) {
	files := map[string]string{"APP.rpgle": usesConstant, "F.rpgleinc": doubtfulCopybook}
	for name, tt := range map[string]struct{ target, item string }{
		"alone":     {"program:TARGET", ""},
		"B":         {"program:TARGET", ""},
		"B, caller": {"program:REAL", "program:B"},
	} {
		if name != "alone" {
			files["B.rpgle"] = hasPrototype
		} else {
			delete(files, "B.rpgle")
		}
		written := map[string]string{}
		for path, text := range withPrograms(files) {
			written[path] = "**FREE\n" + text
		}
		result, err := Analyze(writeProject(t, written), Options{Target: &tt.target})
		noError(t, err)
		var items []string
		for _, item := range result.Impact.Items {
			items = append(items, item.EntityID)
		}
		if got := strings.Join(items, " "); got != tt.item || result.Impact.Complete {
			t.Errorf("%s: got %q, complete %t", name, got, result.Impact.Complete)
		}
		reported := 0
		for _, d := range result.Diagnostics {
			if d.Code == model.DiagnosticSyntaxError {
				reported++
			}
		}
		if want := map[bool]int{true: 0, false: 1}[name == "alone"]; reported != want {
			t.Errorf("%s: the constant is reported %d times", name, reported)
		}
	}
}
