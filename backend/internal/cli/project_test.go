package cli

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/tempdir"
)

const (
	app  = "**FREE\ndcl-s id packed(9);\ndcl-pr next2 extpgm('SHIP');\nend-pr;\nnext2();\nexec sql select ID into :id from CUSTOMERS;\nexec sql insert into LOG values(:id);\n"
	ship = "**FREE\n"
)

// writeProject creates a project and makes its parent the current directory.
func writeProject(t *testing.T, files map[string]string) {
	t.Helper()
	t.Chdir(tempdir.New(t))
	noError(t, os.Mkdir("project", 0o777))
	for name, text := range files {
		name = filepath.Join("project", filepath.FromSlash(name))
		noError(t, os.MkdirAll(filepath.Dir(name), 0o777))
		noError(t, os.WriteFile(name, []byte(text), 0o666))
	}
}

// tree returns the content of all files in the current directory.
func tree(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	noError(t, filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			files[filepath.ToSlash(path)], err = os.Readlink(path)
			return err
		}
		text, err := os.ReadFile(path)
		files[filepath.ToSlash(path)] = string(text)
		return err
	}))
	return files
}

func decode(t *testing.T, text string) model.AnalysisResult {
	t.Helper()
	var result model.AnalysisResult
	noError(t, json.Unmarshal([]byte(text), &result))
	return result
}

func TestKindsOfProjects(t *testing.T) {
	for name, tt := range map[string]struct {
		files       map[string]string
		wantFiles   int
		diagnostics string
		stderr      string
	}{
		"empty":        {nil, 0, "", ""},
		"other files":  {map[string]string{"README.md": "x"}, 0, "", ""},
		"unsupported":  {map[string]string{"PAYMENT.cbl": "x"}, 1, "UNSUPPORTED_LANGUAGE", ""},
		"valid":        {map[string]string{"APP.rpgle": app, "SHIP.rpgle": ship}, 2, "", ""},
		"syntax error": {map[string]string{"APP.rpgle": "**FREE\ndcl-s x char(1;\n"}, 1, "SYNTAX_ERROR", ""},
		"damaged": {map[string]string{"A.rpgle": "secret\xff", "B/b.rpgle": "secret\x00", "SHIP.rpgle": ship}, 3, "INVALID_ENCODING INVALID_ENCODING",
			"warning: A.rpgle: INVALID_ENCODING: not valid UTF-8 text\nwarning: B/b.rpgle: INVALID_ENCODING: contains a NUL byte\n"},
	} {
		t.Run(name, func(t *testing.T) {
			writeProject(t, tt.files)
			before := tree(t)
			code, stdout, stderr := runReal("analyze", "project")
			if code != 0 || stderr != tt.stderr {
				t.Fatalf("got %d and %q", code, stderr)
			}
			result := decode(t, stdout)
			var codes []string
			for _, d := range result.Diagnostics {
				codes = append(codes, string(d.Code))
			}
			if len(result.Files) != tt.wantFiles || strings.Join(codes, " ") != tt.diagnostics || result.Impact != nil || result.Project.Name != nil {
				t.Errorf("got\n%s", stdout)
			}
			if !maps.Equal(tree(t), before) {
				t.Error("files were changed")
			}

			code, nothing, stderr := runReal("analyze", "project", "--output", "report.json")
			if code != 0 || nothing != "" || stderr != tt.stderr {
				t.Errorf("got %d, %q and %q", code, nothing, stderr)
			}
			before["report.json"] = stdout
			if !maps.Equal(tree(t), before) {
				t.Errorf("got the files %q", tree(t))
			}
		})
	}
}

func TestTargets(t *testing.T) {
	writeProject(t, map[string]string{"APP.rpgle": app, "SHIP.rpgle": ship})
	for _, tt := range []struct {
		target string
		items  int // -1 for an error
	}{
		{"program:SHIP", 1}, {"program:APP", 0}, {"table:CUSTOMERS", 1}, {"column:CUSTOMERS.ID", 1}, {"column:LOG.NEW", 1}, // the code uses all columns of LOG
		{"program:NOPE", -1}, {"variable:APP.ID", -1}, {"column:CUSTOMERS.NEW", -1}, {"column:NOPE.ID", -1}, {"CUSTOMERS", -1}, {"program:ship", -1}, {" ", -1},
	} {
		code, stdout, stderr := runReal("impact", "project", "--target", tt.target)
		if tt.items < 0 {
			if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "legacyscope: cannot analyze the impact: the target \""+tt.target+"\"") || strings.Count(stderr, "\n") != 1 {
				t.Errorf("%q: got %d, %q and %q", tt.target, code, stdout, stderr)
			}
			continue
		}
		if code != 0 || stderr != "" {
			t.Errorf("%q: got %d and %q", tt.target, code, stderr)
			continue
		}
		if impact := decode(t, stdout).Impact; impact == nil || impact.Target != tt.target || len(impact.Items) != tt.items {
			t.Errorf("%q: got %+v", tt.target, impact)
		}
	}
	if code, stdout, _ := runReal("impact", "project", "--target=program:NOPE", "--output=x.json"); code != 1 || stdout != "" || len(tree(t)) != 2 {
		t.Errorf("got %d, %q and the files %q", code, stdout, tree(t))
	}
}

func TestInvalidProjects(t *testing.T) {
	writeProject(t, map[string]string{"APP.rpgle": app})
	for _, project := range []string{"missing", "project/missing", "project/APP.rpgle", "a\nb"} {
		code, stdout, stderr := runReal("analyze", project, "--output", "report.json")
		if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "legacyscope: cannot read the project: ") || strings.Count(stderr, "\n") != 1 {
			t.Errorf("%q: got %d, %q and %q", project, code, stdout, stderr)
		}
	}
	if files := tree(t); len(files) != 1 {
		t.Errorf("got the files %q", files)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("links need special rights:", err)
		}
		t.Fatal(err)
	}
}

func TestOutputFiles(t *testing.T) {
	const hint = "Use --overwrite to replace it.\n"
	old := func(t *testing.T) { noError(t, os.WriteFile("report.json", []byte("previous content\n"), 0o666)) }
	exists := func(name string) string {
		return "legacyscope: report file \"" + name + "\" already exists.\n" + hint
	}
	for name, tt := range map[string]struct {
		prepare   func(t *testing.T)
		output    string
		create    string // error without --overwrite: the beginning of the message
		overwrite string // error with --overwrite
	}{
		"new":              {nil, "report.json", "", ""},
		"new in project":   {nil, "project/report.json", "", ""},
		"Unicode":          {nil, "Отчёт 1.json", "", ""},
		"existing report":  {old, "report.json", exists("report.json"), ""},
		"existing README":  {nil, "project/README.md", exists("project/README.md"), ""},
		"missing parent":   {nil, "missing/report.json", "legacyscope: report file \"missing/report.json\": ", "legacyscope: report file \"missing/report.json\": "},
		"directory":        {nil, "project", "legacyscope: report file \"project\": it is a directory\n", "legacyscope: report file \"project\": it is a directory\n"},
		"source":           {nil, "project/APP.rpgle", "legacyscope: report file \"project/APP.rpgle\": it is an analyzed source file", "legacyscope: report file \"project/APP.rpgle\": it is an analyzed source file"},
		"skipped source":   {nil, "project/PAY.cbl", "legacyscope: report file \"project/PAY.cbl\": it is an analyzed source file", "legacyscope: report file \"project/PAY.cbl\": it is an analyzed source file"},
		"hard link":        {func(t *testing.T) { noError(t, os.Link("project/APP.rpgle", "report.json")) }, "report.json", "legacyscope: report file \"report.json\": it is an analyzed source file", "legacyscope: report file \"report.json\": it is an analyzed source file"},
		"symbolic link":    {func(t *testing.T) { old(t); symlink(t, "report.json", "link.json") }, "link.json", "legacyscope: report file \"link.json\": it is a link or a special file\n", "legacyscope: report file \"link.json\": it is a link or a special file\n"},
		"broken link":      {func(t *testing.T) { symlink(t, "nowhere", "link.json") }, "link.json", "legacyscope: report file \"link.json\": it is a link or a special file\n", "legacyscope: report file \"link.json\": it is a link or a special file\n"},
		"read-only report": {func(t *testing.T) { old(t); noError(t, os.Chmod("report.json", 0o444)) }, "report.json", "legacyscope: report file \"report.json\": it is read-only\n", "legacyscope: report file \"report.json\": it is read-only\n"},
	} {
		for _, overwrite := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				writeProject(t, map[string]string{"APP.rpgle": app, "README.md": "read me", "PAY.cbl": "x"})
				if tt.prepare != nil {
					tt.prepare(t)
					t.Cleanup(func() { os.Chmod("report.json", 0o666) }) // Windows cannot remove it otherwise
				}
				_, want, _ := runReal("analyze", "project")
				before := tree(t)
				args, wantErr := []string{"analyze", "project", "--output", tt.output}, tt.create
				if overwrite {
					args, wantErr = append(args, "--overwrite"), tt.overwrite
				}
				code, stdout, stderr := runReal(args...)
				if stdout != "" {
					t.Errorf("got the output %q", stdout)
				}
				if wantErr != "" {
					if code != 1 || !strings.HasPrefix(stderr, wantErr) || strings.Contains(stderr, hint) != strings.HasSuffix(wantErr, hint) {
						t.Errorf("got %d and %q, want %q", code, stderr, wantErr)
					}
				} else {
					if code != 0 || stderr != "" {
						t.Errorf("got %d and %q", code, stderr)
					}
					before[tt.output] = want
				}
				if after := tree(t); !maps.Equal(after, before) {
					t.Errorf("got the files %q, want %q", after, before)
				}
			})
		}
	}
}

// The report is replaced as often as the user asks for it.
func TestRepeatedOverwrite(t *testing.T) {
	writeProject(t, map[string]string{"APP.rpgle": app, "SHIP.rpgle": ship})
	for _, args := range [][]string{
		{"analyze", "project", "--output", "r.json"},
		{"impact", "project", "--output", "r.json", "--target", "program:SHIP", "--overwrite"},
		{"analyze", "project", "--output", "r.json", "--overwrite"},
		{"analyze", "project", "--output", "r.json", "--overwrite"},
	} {
		if code, stdout, stderr := runReal(args...); code != 0 || stdout+stderr != "" {
			t.Fatalf("%q: got %d, %q and %q", args, code, stdout, stderr)
		}
		got := decode(t, tree(t)["r.json"])
		if (got.Impact != nil) != (args[0] == "impact") || len(got.Files) != 2 {
			t.Errorf("%q: got %+v", args, got)
		}
	}
	// A failed analysis does not touch the report.
	before := tree(t)
	if code, _, _ := runReal("impact", "project", "--target", "program:NOPE", "--output", "r.json", "--overwrite"); code != 1 || !maps.Equal(tree(t), before) {
		t.Errorf("got %d and the files %q", code, tree(t))
	}
}
