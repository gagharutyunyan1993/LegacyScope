package main

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/version"
)

const changelog = "# Changelog\n\n## [Unreleased]\n\n## [0.2.0] - 2027-03-01\n\nNews.\n\n## [0.1.0] - 2027-01-15\n\n### Added\n\n- All.\n"

func TestCheckVersion(t *testing.T) {
	for name, test := range map[string]struct {
		version, mode, tag, changelog string
		want                          string // the name of the artifact
		problems                      []string
	}{
		"rehearsal":                       {version: "0.1.0-dev", mode: rehearsal, want: "legacyscope-rehearsal-0.1.0-dev"},
		"rehearsal of a stable version":   {version: "0.1.0", mode: rehearsal, want: "legacyscope-rehearsal-0.1.0"},
		"rehearsal on another tag":        {version: "0.1.0-dev", mode: rehearsal, tag: "v7", want: "legacyscope-rehearsal-0.1.0-dev"},
		"candidate without a tag":         {version: "0.1.0", mode: candidate, changelog: changelog, want: "legacyscope-release-0.1.0"},
		"candidate with its tag":          {version: "0.1.0", mode: candidate, tag: "v0.1.0", changelog: changelog, want: "legacyscope-release-0.1.0"},
		"candidate, large numbers":        {version: "10.20.30", mode: candidate, changelog: "## [10.20.30] - 2027-01-15\nNews", want: "legacyscope-release-10.20.30"},
		"candidate, changelog with CR LF": {version: "0.1.0", mode: candidate, changelog: strings.ReplaceAll(changelog, "\n", "\r\n"), want: "legacyscope-release-0.1.0"},

		"development version": {version: "0.1.0-dev", mode: candidate, changelog: changelog, problems: []string{
			`"0.1.0-dev" is a development version`, `no section "## [0.1.0-dev] - `,
		}},
		"another tag":         {version: "0.1.0", mode: candidate, tag: "v0.1.1", changelog: changelog, problems: []string{`the tag is "v0.1.1" instead of "v0.1.0"`}},
		"tag without v":       {version: "0.1.0", mode: candidate, tag: "0.1.0", changelog: changelog, problems: []string{`the tag is "0.1.0"`}},
		"tag with more":       {version: "0.1.0", mode: candidate, tag: "v0.1.0-rc1", changelog: changelog, problems: []string{`the tag is "v0.1.0-rc1"`}},
		"all at once":         {version: "0.3.0-dev", mode: candidate, tag: "v0.3.0", changelog: changelog, problems: []string{"development version", "the tag is", "no section"}},
		"unknown mode":        {version: "0.1.0", mode: "candidate", changelog: changelog, problems: []string{`the mode "candidate" is unknown`}},
		"no mode":             {version: "0.1.0", changelog: changelog, problems: []string{`the mode "" is unknown`}},
		"no section":          {version: "0.1.1", mode: candidate, changelog: changelog, problems: []string{`no section "## [0.1.1] - `}},
		"empty changelog":     {version: "0.1.0", mode: candidate, problems: []string{"no section"}},
		"section in a text":   {version: "0.1.0", mode: candidate, changelog: "See ## [0.1.0] - 2027-01-15\n### [0.1.0] - 2027-01-15\nNews", problems: []string{"no section"}},
		"no date":             {version: "0.1.0", mode: candidate, changelog: "## [0.1.0]\nNews", problems: []string{"no valid date"}},
		"impossible date":     {version: "0.1.0", mode: candidate, changelog: "## [0.1.0] - 2027-02-30\nNews", problems: []string{"no valid date"}},
		"date and more":       {version: "0.1.0", mode: candidate, changelog: "## [0.1.0] - 2027-01-15 planned\nNews", problems: []string{"no valid date"}},
		"date without a dash": {version: "0.1.0", mode: candidate, changelog: "## [0.1.0]2027-01-15\nNews", problems: []string{"no valid date"}},
		"section repeated":    {version: "0.1.0", mode: candidate, changelog: changelog + changelog, problems: []string{"2 sections"}},
		"section is empty":    {version: "0.1.0", mode: candidate, changelog: "## [0.1.0] - 2027-01-15\n\n## [0.0.9] - 2027-01-01\nNews", problems: []string{"is empty"}},
		"empty last section":  {version: "0.1.0", mode: candidate, changelog: "## [0.1.0] - 2027-01-15", problems: []string{"is empty"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := checkVersion(test.version, test.mode, test.tag, test.changelog)
			checkProblems(t, err, test.problems)
			if got != test.want {
				t.Errorf("got %q", got)
			}
		})
	}
}

// TestSectionOfChangelog uses the version 0.1.0. Only headings that a reader
// sees are sections, and only a text that a reader sees is a description.
func TestSectionOfChangelog(t *testing.T) {
	const section = "## [0.1.0] - 2027-01-15\n\nNews.\n"
	const before = "# Changelog\n\n## [Unreleased]\n\n"
	const missing, empty, repeated = "no section", "is empty", "2 sections"
	for name, test := range map[string]struct{ changelog, problem string }{
		"section":                    {before + section, ""},
		"no line after the text":     {before + strings.TrimSpace(section), ""},
		"up to three spaces":         {before + "   " + section, ""},
		"text and an example":        {before + section + "\n```bash\nlegacyscope --version\n```\n", ""},
		"text after an example":      {before + "## [0.1.0] - 2027-01-15\n```\n## [0.0.9]\n```\nNews\n", ""},
		"example of the section":     {before + section + "\n```markdown\n" + section + "```\n", ""},
		"example before the section": {before + "~~~\n" + section + "~~~\n" + section, ""},
		"comment before the section": {before + "<!--\n" + section + "-->\n" + section, ""},
		"comment in the text":        {before + "## [0.1.0] - 2027-01-15\nNews <!-- hidden --> and more\n", ""},
		"text after a comment":       {before + "## [0.1.0] - 2027-01-15\n<!-- one --><!-- two --> News\n", ""},
		"comment in code":            {before + "The text `<!--` begins a comment.\n" + section, ""},
		"comment in an example":      {before + "```html\n<!--\n```\n" + section, ""},
		"fence in a comment":         {before + "<!--\n```\n-->\n" + section, ""},
		"short comment":              {before + "<!-->\n" + section, ""},
		"other short comment":        {before + "<!--->\n" + section, ""},
		"comment in indented code":   {before + "    <!--\n" + section, ""},
		"code in a line":             {before + "```not a block```\n" + section, ""},
		"example in a list":          {before + "- One\n\n  ```\n  ## [0.1.0]\n  ```\n\n" + section, ""},

		"in backquotes":                {before + "```markdown\n" + section + "```\n", missing},
		"in backquotes, indented":      {before + "  ```\n" + section + "   ```\n", missing},
		"in tildes":                    {before + "~~~\n" + section + "~~~\n", missing},
		"in tildes with backquotes":    {before + "~~~ a`b\n```\n" + section + "```\n~~~\n", missing},
		"in tildes with a name":        {before + "~~~ a`b\n" + section + "~~~\n", missing},
		"in a comment after a heading": {before + "## Later <!--\n" + section + "-->\n", missing},
		"in backquotes with tildes":    {before + "```\n~~~\n" + section + "```\n", missing},
		"in a longer fence":            {before + "`````\n```\n" + section + "```\n`````\n", missing},
		"fence with a text at its end": {before + "```\n``` not the end\n" + section + "```\n", missing},
		"fence with an indented end":   {before + "```\n    ```\n" + section + "```\n", missing},
		"fence without an end":         {before + "```\n" + section, missing},
		"in a comment":                 {before + "<!-- ## [0.1.0] - 2027-01-15 -->\nNews\n", missing},
		"in a comment of many lines":   {before + "<!--\n" + section + "-->\n", missing},
		"in a comment after a text":    {before + "Later: <!--\n" + section + "-->\n", missing},
		"in a comment without an end":  {before + "<!--\n" + section, missing},
		"in the second comment":        {before + "<!-- a --> <!--\n" + section + "-->\n", missing},
		"behind a comment":             {before + "<!-- a --> " + section, missing},
		"behind the end of a comment":  {before + "<!--\na --> " + section, missing},
		"four spaces":                  {before + "    ## [0.1.0] - 2027-01-15\n    News\n", missing},
		"tab":                          {before + "\t## [0.1.0] - 2027-01-15\n\tNews\n", missing},
		"space and tab":                {before + "  \t## [0.1.0] - 2027-01-15\nNews\n", missing},
		"quotation":                    {before + "> ## [0.1.0] - 2027-01-15\nNews\n", missing},
		"other levels":                 {before + "# [0.1.0] - 2027-01-15\nNews\n### [0.1.0] - 2027-01-15\nNews\n", missing},
		"no space":                     {before + "##[0.1.0] - 2027-01-15\nNews\n", missing},

		"only a comment":            {before + "## [0.1.0] - 2027-01-15\n<!-- News -->\n", empty},
		"only a long comment":       {before + "## [0.1.0] - 2027-01-15\n<!--\nNews\n\n-->\n", empty},
		"only empty lines":          {before + "## [0.1.0] - 2027-01-15\n\n  \n\t\n", empty},
		"only headings":             {before + "## [0.1.0] - 2027-01-15\n\n### Added\n\n### Fixed\n", empty},
		"only an empty example":     {before + "## [0.1.0] - 2027-01-15\n```\n\n```\n", empty},
		"text belongs to the next":  {before + "## [0.1.0] - 2027-01-15\n## [0.0.9] - 2027-01-01\nNews\n", empty},
		"text belongs to a chapter": {before + "## [0.1.0] - 2027-01-15\n# Older versions\nNews\n", empty},

		"two sections":              {before + section + section, repeated},
		"second one is indented":    {before + section + "  " + section, repeated},
		"second one after examples": {before + section + "```\n" + section + "```\n" + section, repeated},
		"comment behind the date":   {before + "## [0.1.0] - 2027-01-15 <!-- planned -->\nNews\n", "no valid date"},
	} {
		for _, newline := range []string{"\n", "\r\n"} {
			var problems []string
			if test.problem != "" {
				problems = []string{test.problem}
			}
			if _, err := checkVersion("0.1.0", candidate, "v0.1.0", strings.ReplaceAll(test.changelog, "\n", newline)); (err != nil) != (problems != nil) {
				t.Errorf("%s, %q: got %v", name, newline, err)
			} else {
				checkProblems(t, err, problems)
			}
		}
	}
}

// TestExamplesInLists tries blocks of code that begin directly behind the mark
// of a list item.
func TestExamplesInLists(t *testing.T) {
	const section = "## [0.1.0] - 2027-01-15\n\nNews\n"
	const missing, repeated = "no section", "2 sections"
	for _, marker := range []string{"- ", "+ ", "* ", "1. ", "1) ", "12. ", "-   ", "-    ", " - ", "- - ", "1. * ", "-\t"} {
		for _, fence := range []string{"```", "~~~", "`````", "~~~~"} {
			// The block belongs to the item as long as the lines are indented so far.
			indent := strings.Repeat(" ", len(marker))
			if marker == "-\t" {
				indent = "\t"
			}
			inside := func(text string) string {
				return indent + strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\n", "\n"+indent) + "\n"
			}
			begin := "# Changelog\n\n" + marker + fence + "markdown\n"
			example := begin + inside(section+fence)
			command := begin + inside("legacyscope --version\n"+fence)
			for name, test := range map[string]struct{ changelog, problem string }{
				"only the example":                {example, missing},
				"section after another example":   {command + "\n" + section, ""},
				"section after the example":       {example + "\n" + section, ""},
				"section directly after it":       {example + section, ""},
				"section before the example":      {section + "\n" + example, ""},
				"no end":                          {begin + inside(section), missing},
				"no end, another version follows": {begin + inside(section) + "\n## [0.0.9] - 2027-01-01\nNews\n", missing},
				"no end, the item ends":           {begin + inside("a\n\nb") + section, ""},
				"end of another block":            {begin + inside("a\n"+fence[1:]+"\n"+section), missing},
				"end is indented too far":         {begin + inside("a\n    "+fence+"\n"+section), missing},
				"end outside of the item":         {begin + inside("a") + fence + "\n" + section, missing}, // it begins a new block
				"two examples":                    {command + marker + fence + "\n" + inside(section+fence), missing},
				"two sections":                    {section + example + section, repeated},
				"only an empty example":           {"## [0.1.0] - 2027-01-15\n" + marker + fence + "\n\n" + inside(fence), "is empty"},
				"empty lines in the block":        {begin + "\n" + inside(section) + "\n\n" + inside(section+fence), missing},
			} {
				for _, newline := range []string{"\n", "\r\n"} {
					changelog := strings.ReplaceAll(test.changelog, "\n", newline)
					_, err := checkVersion("0.1.0", candidate, "v0.1.0", changelog)
					if test.problem == "" && err != nil || test.problem != "" && (err == nil || !strings.Contains(err.Error(), test.problem)) {
						t.Errorf("%s: got %v for\n%q", name, err, changelog)
					}
				}
			}
		}
	}
	for text, problem := range map[string]string{
		// The text begins before the block, so it ends the item.
		"-   ```\n  " + section: "",
		// What a reader sees is a description, also if it looks almost like a block.
		"## [0.1.0] - 2027-01-15\n-     ```\n":       "",
		"## [0.1.0] - 2027-01-15\n-```\n":            "",
		"## [0.1.0] - 2027-01-15\n1234567890. ```\n": "",
		"-     ```\n" + section:                      "", // code because of its spaces
		"-```\n" + section:                           "", // no item
		"- ```not a block```\n" + section:            "",
		"1234567890. ```\n" + section:                "",
		"    - ```\n" + section:                      "",
		"- Text ```\n" + section:                     "",
		"<!--\n- ```\n-->\n" + section:               "",
		"- ~~~ a`b\n  " + section:                    missing,
	} {
		if _, err := checkVersion("0.1.0", candidate, "", text); (err == nil) != (problem == "") {
			t.Errorf("%q: got %v", text, err)
		}
	}
}

func checkProblems(t *testing.T, err error, want []string) {
	t.Helper()
	if err == nil && want != nil || err != nil && want == nil {
		t.Errorf("got the error %v", err)
	}
	for _, problem := range want {
		if err != nil && !strings.Contains(err.Error(), problem) {
			t.Errorf("%q is missing in the error:\n%v", problem, err)
		}
	}
}

func TestFormatOfVersions(t *testing.T) {
	for _, version := range []string{"", "0.1", "0.1.0.0", "v0.1.0", "0.1.0-rc1", "0.1.0-dev1", "0.1.0-DEV", "0.1.0+1", "01.1.0", "0.1.00", "0.1.0 ", "0.1.0\n", "0.1.x", "0,1,0", "../0.1.0"} {
		for _, mode := range []string{rehearsal, candidate} {
			name, err := checkVersion(version, mode, "", "## ["+version+"] - 2027-01-15\nNews")
			if name != "" || err == nil || !strings.Contains(err.Error(), "does not have the form X.Y.Z") {
				t.Errorf("%s %q: got %q, %v", mode, version, name, err)
			}
		}
	}
}

// builds creates the same release twice, in two directories.
func builds(t *testing.T) (r release, first, second string) {
	r, _ = newRelease(t)
	first, second = filepath.Join(r.root, "linux"), filepath.Join(r.root, "windows")
	for _, dir := range []string{first, second} {
		if err := r.run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(r.destination(), dir); err != nil {
			t.Fatal(err)
		}
	}
	return r, first, second
}

// refresh writes the checksums.txt that belongs to the archives.
func refresh(t *testing.T, dir string) {
	t.Helper()
	write(t, filepath.Join(dir, checksumsFile), checksumsOf(readTree(t, dir)))
}

func hex(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

// repack writes the same archive without compression. Everything that a user
// gets out of it is the same.
func repack(t *testing.T, name string, entries []entry) string {
	t.Helper()
	text := pack(t, name, entries)
	var out bytes.Buffer
	if strings.HasSuffix(name, ".zip") {
		from, err := zip.NewReader(strings.NewReader(text), int64(len(text)))
		to := zip.NewWriter(&out)
		to.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.NoCompression) })
		for i, e := range entries {
			header := from.File[i].FileHeader
			content, createErr := to.CreateHeader(&header)
			if err = errors.Join(err, createErr); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(content, e.data); err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(err, to.Close()); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	from, err := gzip.NewReader(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	to, err := gzip.NewWriterLevel(&out, gzip.NoCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(to, from); err != nil {
		t.Fatal(err)
	}
	if err := to.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestCompare(t *testing.T) {
	linux, windows := wantNames[2], wantNames[4]
	remove := func(t *testing.T, path string) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	for name, test := range map[string]struct {
		change   func(t *testing.T, r release, dir string)
		problems []string
	}{
		"equal": {func(*testing.T, release, string) {}, nil},
		"archive is missing": {func(t *testing.T, _ release, dir string) { remove(t, filepath.Join(dir, linux)) }, []string{
			`"` + linux + `" is missing`,
		}},
		"archive is missing, right checksums": {func(t *testing.T, _ release, dir string) {
			remove(t, filepath.Join(dir, linux))
			refresh(t, dir)
		}, []string{`"` + linux + `" is missing`}},
		"no checksums": {func(t *testing.T, _ release, dir string) { remove(t, filepath.Join(dir, checksumsFile)) }, []string{`"checksums.txt" is missing`}},
		"another file": {func(t *testing.T, _ release, dir string) { write(t, filepath.Join(dir, "notes.txt"), "") }, []string{`"notes.txt"`}},
		"directory":    {func(t *testing.T, _ release, dir string) { write(t, filepath.Join(dir, "more", "a"), "") }, []string{`"more"`}},
		"damaged archive": {func(t *testing.T, _ release, dir string) { write(t, filepath.Join(dir, windows), "damaged") }, []string{
			"checksums.txt does not match",
		}},
		"other archive, right checksums": {func(t *testing.T, _ release, dir string) {
			write(t, filepath.Join(dir, windows), "other")
			refresh(t, dir)
		}, []string{windows + " is different", "checksums.txt is different"}},
		"same content, other bytes": {func(t *testing.T, _ release, dir string) {
			for _, name := range []string{linux, windows} {
				before, err := readArchive(name, readTree(t, dir)[name])
				if err != nil {
					t.Fatal(err)
				}
				text := repack(t, name, before)
				write(t, filepath.Join(dir, name), text)
				if after, _ := readArchive(name, text); !slices.Equal(before, after) {
					t.Fatal("the content is different")
				}
			}
			refresh(t, dir)
		}, []string{linux + " is different", windows + " is different", "checksums.txt is different"}},
		"another version": {func(t *testing.T, r release, dir string) {
			r.version = "0.1.1"
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
			if err := r.run(t.Context()); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(r.destination(), dir); err != nil {
				t.Fatal(err)
			}
		}, []string{"no file of version 0.1.0"}},
		"empty directory": {func(t *testing.T, r release, dir string) {
			for name := range readTree(t, dir) {
				remove(t, filepath.Join(dir, name))
			}
		}, []string{"it contains no release"}},
		"no directory": {func(t *testing.T, r release, dir string) {
			if err := os.RemoveAll(dir); err != nil {
				t.Fatal(err)
			}
		}, []string{"it contains no release"}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, changesFirst := range []bool{true, false} {
				r, first, second := builds(t)
				changed := second
				if changesFirst {
					changed = first
				}
				test.change(t, r, changed)
				files, err := r.compare(first, second)
				checkProblems(t, err, test.problems)
				if test.problems == nil && (len(files) != 7 || fmt.Sprintf("%x", files[linux]) != hex(readTree(t, first)[linux])) {
					t.Errorf("got %x", files)
				} else if test.problems != nil && files != nil {
					t.Error("got files and an error")
				}
			}
		})
	}
}

// TestCompareWithItself makes sure that one build is never taken for two.
func TestCompareWithItself(t *testing.T) {
	r, first, second := builds(t)
	const same = "are the same directory"
	parent, name := filepath.Split(first)
	t.Chdir(parent)
	paths := map[string]string{
		"the same path":         first,
		"with dots":             parent + "windows" + string(filepath.Separator) + ".." + string(filepath.Separator) + name,
		"with a separator":      first + string(filepath.Separator),
		"with a dot at the end": first + string(filepath.Separator) + ".",
		"relative":              name,
	}
	if other := filepath.Join(parent, strings.ToUpper(name)); isSame(first, other) {
		paths["in capital letters"] = other
	}
	for name, path := range paths {
		for _, pair := range [][2]string{{first, path}, {path, first}} {
			files, err := r.compare(pair[0], pair[1])
			if files != nil || err == nil || !strings.Contains(err.Error(), same) {
				t.Errorf("%s: got %x, %v", name, files, err)
			}
		}
	}

	// A copy in another directory is a second build, also with the same times.
	if files, err := r.compare(first, second); err != nil || len(files) != 7 {
		t.Errorf("got %x, %v", files, err)
	}
	if err := errors.Join(os.RemoveAll(second), os.CopyFS(second, os.DirFS(first))); err != nil {
		t.Fatal(err)
	}
	if files, err := r.compare(first, second); err != nil || len(files) != 7 {
		t.Errorf("copy: got %x, %v", files, err)
	}

	other, in := runs(t, rehearsal)
	in.second = in.first
	if text, err := other.summary(in); text != "" || err == nil || !strings.Contains(err.Error(), same) {
		t.Errorf("summary: got %q, %v", text, err)
	}

	link := filepath.Join(parent, "link")
	if err := os.Symlink(first, link); err != nil {
		t.Skipf("no links: %v", err)
	}
	for path, want := range map[string]string{link: "it is not a directory", filepath.Join(link, "..", name): same} {
		if files, err := r.compare(first, path); files != nil || err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %x, %v", path, files, err)
		}
	}
	inside := filepath.Join(parent, "parent link")
	if err := os.Symlink(parent, inside); err != nil {
		t.Fatal(err)
	}
	if files, err := r.compare(first, filepath.Join(inside, name)); files != nil || err == nil || !strings.Contains(err.Error(), same) {
		t.Errorf("link in the path: got %x, %v", files, err)
	}
}

func isSame(a, b string) bool {
	first, err := os.Stat(a)
	second, secondErr := os.Stat(b)
	return err == nil && secondErr == nil && os.SameFile(first, second)
}

// The jobs of both workflows. They are written out here, so that a job cannot
// disappear from the tool without a failing test.
var (
	wantCI       = []string{"backend-linux", "backend-windows", "backend-32-bit", "explorer", "browser"}
	wantExtended = []string{"race", "integration-linux", "integration-windows", "integration-explorer", "fuzz", "performance"}
)

// results describes jobs that have all passed.
func results(jobs []string) string { return strings.Join(jobs, "=success ") + "=success" }

// runs returns the description of a complete run of the workflow with this
// release. All programs were started except the one for Windows on arm64.
func runs(t *testing.T, mode string) (release, run) {
	r, first, second := builds(t)
	write(t, filepath.Join(r.root, "CHANGELOG.md"), changelog)
	in := run{
		mode: mode, commit: strings.Repeat("0123456789", 4), proofs: filepath.Join(r.root, "proofs"), first: first, second: second,
		ci: results(wantCI), extended: results(wantExtended),
	}
	files := readTree(t, first)
	for _, p := range platforms {
		if p != (platform{"windows", "arm64"}) {
			writeProof(t, in.proofs, p, proof{Platform: p.String(), SHA256: hex(files[r.archiveName(p)]), Go: "go1.27.5"})
		}
	}
	return r, in
}

func writeProof(t *testing.T, dir string, p platform, content proof) {
	t.Helper()
	text, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, p.proofFile()), string(text))
}

func TestSummary(t *testing.T) {
	r, in := runs(t, candidate)
	in.tag = "v0.1.0"
	got, err := r.summary(in)
	if err != nil {
		t.Fatal(err)
	}
	list := readTree(t, in.first)["checksums.txt"]
	want := `# LegacyScope 0.1.0: release candidate

Nothing was published. The files are in the artifact ` + "`legacyscope-release-0.1.0`" + `; ` + "`docs/release.md`" + ` describes the next steps.

| | |
|---|---|
| Version | 0.1.0 |
| Tag | v0.1.0 |
| Commit | 0123456789012345678901234567890123456789 |
| Go | go1.27.5 |
| Builds on Linux and Windows | The same bytes in all 7 files |
| CI | 5 jobs passed: backend-linux, backend-windows, backend-32-bit, explorer, browser |
| Extended CI | 6 jobs passed: race, integration-linux, integration-windows, integration-explorer, fuzz, performance |

## Platforms

| Archive for | Program |
|---|---|
| windows/amd64 | Started |
| windows/arm64 | **Inspected only** |
| linux/amd64 | Started |
| linux/arm64 | Started |
| darwin/amd64 | Started |
| darwin/arm64 | Started |

## SHA-256

` + "```text\n" + list + hex(list) + "  checksums.txt\n```\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}

	r, in = runs(t, rehearsal)
	if got, err = r.summary(in); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"# LegacyScope 0.1.0: rehearsal\n\n**This is no release.** Do not publish these files.", "`legacyscope-rehearsal-0.1.0`", "| Tag | Not checked |"} {
		if !strings.Contains(got, part) {
			t.Errorf("%q is missing in\n%s", part, got)
		}
	}
}

func TestSummaryFails(t *testing.T) {
	arm, amd := platform{"linux", "arm64"}, platform{"linux", "amd64"}
	for name, test := range map[string]struct {
		change   func(t *testing.T, r *release, in *run)
		problems []string
	}{
		"development version": {func(_ *testing.T, r *release, _ *run) { r.version = "0.1.0-dev" }, []string{"development version"}},
		"another tag":         {func(_ *testing.T, _ *release, in *run) { in.tag = "v0.1.1" }, []string{"the tag is"}},
		"no commit":           {func(_ *testing.T, _ *release, in *run) { in.commit = "" }, []string{"commit"}},
		"no changelog": {func(t *testing.T, r *release, _ *run) {
			if err := os.Remove(filepath.Join(r.root, "CHANGELOG.md")); err != nil {
				t.Fatal(err)
			}
		}, []string{"CHANGELOG.md"}},
		"different builds": {func(t *testing.T, _ *release, in *run) {
			write(t, filepath.Join(in.second, wantNames[0]), "other")
			refresh(t, in.second)
		}, []string{wantNames[0] + " is different"}},

		"not started": {func(t *testing.T, _ *release, in *run) {
			if err := os.Remove(filepath.Join(in.proofs, amd.proofFile())); err != nil {
				t.Fatal(err)
			}
		}, []string{"linux/amd64 was not started"}},
		"nothing started": {func(t *testing.T, _ *release, in *run) {
			if err := os.RemoveAll(in.proofs); err != nil {
				t.Fatal(err)
			}
		}, []string{"proofs"}},
		"proof for other bytes": {func(t *testing.T, _ *release, in *run) {
			writeProof(t, in.proofs, arm, proof{Platform: arm.String(), SHA256: hex("other"), Go: "go1.27.5"})
		}, []string{"linux_arm64.json: another archive was started"}},
		"proof of another platform": {func(t *testing.T, _ *release, in *run) {
			writeProof(t, in.proofs, arm, proof{Platform: amd.String(), SHA256: hex(readTree(t, in.first)[wantNames[2]]), Go: "go1.27.5"})
		}, []string{`linux_arm64.json: it belongs to "linux/amd64"`}},
		"proof of an unknown platform": {func(t *testing.T, _ *release, in *run) { write(t, filepath.Join(in.proofs, "linux_386.json"), "{}") }, []string{`"linux_386.json"`}},
		"damaged proof":                {func(t *testing.T, _ *release, in *run) { write(t, filepath.Join(in.proofs, arm.proofFile()), "{") }, []string{"linux_arm64.json"}},
		"another Go": {func(t *testing.T, r *release, in *run) {
			writeProof(t, in.proofs, arm, proof{Platform: arm.String(), SHA256: hex(readTree(t, in.first)[r.archiveName(arm)]), Go: "go1.27.4"})
		}, []string{"different versions of Go"}},
		"unknown Go": {func(t *testing.T, r *release, in *run) {
			writeProof(t, in.proofs, arm, proof{Platform: arm.String(), SHA256: hex(readTree(t, in.first)[r.archiveName(arm)])})
		}, []string{"different versions of Go"}},
		"unknown Go everywhere": {func(t *testing.T, r *release, in *run) {
			for _, p := range platforms {
				writeProof(t, in.proofs, p, proof{Platform: p.String(), SHA256: hex(readTree(t, in.first)[r.archiveName(p)])})
			}
		}, []string{"different versions of Go"}},
	} {
		t.Run(name, func(t *testing.T) {
			r, in := runs(t, candidate)
			test.change(t, &r, &in)
			text, err := r.summary(in)
			checkProblems(t, err, test.problems)
			if text != "" {
				t.Errorf("got a summary:\n%s", text)
			}
		})
	}
}

// TestResultsOfJobs makes sure that a summary needs every job of both workflows
// exactly once, and that all of them have passed.
func TestResultsOfJobs(t *testing.T) {
	r, in := runs(t, candidate)
	want, err := r.summary(in)
	if err != nil {
		t.Fatal(err)
	}
	fails := func(in run, problems ...string) {
		t.Helper()
		text, err := r.summary(in)
		if text != "" || err == nil {
			t.Errorf("%q and %q were accepted", in.ci, in.extended)
			return
		}
		checkProblems(t, err, problems)
	}
	for _, w := range []struct {
		name string
		jobs []string
		set  func(in run, results string) run
	}{
		{"CI", wantCI, func(in run, results string) run { in.ci = results; return in }},
		{"Extended CI", wantExtended, func(in run, results string) run { in.extended = results; return in }},
	} {
		// The order and the kind of space do not matter, also not for the summary.
		for i := range w.jobs {
			turned := slices.Concat(w.jobs[i:], w.jobs[:i])
			reversed := slices.Clone(turned)
			slices.Reverse(reversed)
			for _, text := range []string{results(turned), results(reversed), "\n" + strings.ReplaceAll(results(turned), " ", "\n\t ")} {
				if got, err := r.summary(w.set(in, text)); err != nil || got != want {
					t.Errorf("%s %q: got %v and\n%s", w.name, text, err, got)
				}
			}
		}
		for i, job := range w.jobs {
			others := results(slices.Delete(slices.Clone(w.jobs), i, i+1))
			missing := w.name + ": " + job + " is missing"
			fails(w.set(in, others), missing)
			fails(w.set(in, others+" "+strings.Fields(others)[0]), missing, "is repeated") // the right number
			fails(w.set(in, others+" other=success"), missing, `"other=success" belongs to no job`)
			fails(w.set(in, others+" "+strings.ToUpper(job)+"=success"), missing)
			fails(w.set(in, results(w.jobs)+" "+job+"=success"), w.name+": "+job+" is repeated")
			fails(w.set(in, others+" "+job+"=failure "+job+"=success"), w.name+": "+job+"=failure", job+" is repeated")
			for _, status := range []string{"failure", "cancelled", "skipped", "", "Success", "success=", "=success", "failure=success", "success=success"} {
				fails(w.set(in, others+" "+job+"="+status), w.name+": "+job+"="+status)
			}
			fails(w.set(in, others+" "+job), job)
		}
		fails(w.set(in, results(w.jobs)+" =success"), w.name+`: "=success" belongs to no job`)
		fails(w.set(in, results(w.jobs)+" other=failure"), w.name+`: "other=failure" belongs to no job`)
		fails(w.set(in, results(w.jobs)+" ="), `"=" belongs to no job`)
		fails(w.set(in, strings.Repeat("x=success ", len(w.jobs))), "belongs to no job", w.jobs[0]+" is missing")
		for _, empty := range []string{"", " \n"} {
			fails(w.set(in, empty), w.name+": "+w.jobs[0]+" is missing", w.name+": "+w.jobs[len(w.jobs)-1]+" is missing")
		}
	}
	in.ci, in.extended = results(wantExtended), results(wantCI)
	fails(in, "CI: browser is missing", "Extended CI: race is missing")
	in.ci = "backend-linux=failure explorer=success explorer=success browser=skipped x=success"
	in.extended = strings.Replace(results(wantExtended), "fuzz=success", "fuzz=cancelled", 1)
	fails(in, "CI: backend-linux=failure", "CI: explorer is repeated", "CI: browser=skipped", `CI: "x=success"`,
		"CI: backend-windows is missing", "CI: backend-32-bit is missing", "Extended CI: fuzz=cancelled")
}

// TestCommands calls the commands as the workflow does.
func TestCommands(t *testing.T) {
	r, in := runs(t, rehearsal)
	call := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := r.command(args, &out)
		return out.String(), err
	}
	expect := func(want string, args ...string) {
		t.Helper()
		if got, err := call(args...); err != nil || got != want {
			t.Errorf("%q: got\n%s%v", args, got, err)
		}
	}
	expect("version=0.1.0\nname=legacyscope-release-0.1.0\n", "check", "-mode", candidate, "-tag", "v0.1.0")
	expect("version=0.1.0\nname=legacyscope-rehearsal-0.1.0\n", "check", "-mode", rehearsal, "-tag", "")
	expect("Two builds: 101 and 102\n", "builds", "101", "102")
	expect("Two builds: 9 and 12345678901234567890123\n", "builds", "9", "12345678901234567890123")
	for _, ids := range [][]string{
		{"101", "101"}, {"", "102"}, {"101", ""}, {"", ""}, {"101", " 102"}, {"101", "0102"}, {"0", "102"}, {"101", "+102"}, {"101", "-102"},
		{"101", "1e2"}, {"101", "102,103"}, {"101", "build-Windows"}, {"101", "102\n"}, {"101", "١٠٢"}, {"101"}, {"101", "102", "103"}, {},
	} {
		if got, err := call(append([]string{"builds"}, ids...)...); err == nil || got != "" || !strings.HasPrefix(err.Error(), "builds: ") {
			t.Errorf("builds %q: got %q, %v", ids, got, err)
		}
	}
	files := readTree(t, in.first)
	expect(files["checksums.txt"]+"The same bytes in all 7 files\n", "compare", in.first, in.second)
	summary, err := r.summary(in)
	if err != nil {
		t.Fatal(err)
	}
	expect(summary, "summary", "-mode", in.mode, "-commit", in.commit, "-ci", in.ci, "-extended", in.extended, "-proofs", in.proofs, in.first, in.second)

	for want, args := range map[string][]string{
		"unknown command":        {"publish"},
		"flag provided":          {"check", "-force"},
		"the mode":               {"check"},
		"unexpected argument":    {"check", "-mode", rehearsal, "more"},
		"two directories":        {"compare", in.first},
		"two directories ":       {"summary", in.first, in.second, "more"},
		"it contains no":         {"compare", in.first, filepath.Join(r.root, "missing")},
		"the tag is":             {"check", "-mode", candidate, "-tag", "v0.1.1"},
		"CI: browser is missing": {"summary", "-mode", rehearsal, "-commit", in.commit, "-proofs", in.proofs, in.first, in.second},
	} {
		if got, err := call(args...); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) || got != "" {
			t.Errorf("%q: got %q, %v", args, got, err)
		}
	}
	if !maps.Equal(files, readTree(t, in.first)) {
		t.Error("the files were changed")
	}
	if _, err := os.Stat(r.destination()); err == nil {
		t.Error("a release was built")
	}
}

// TestVersionOfRepository makes sure that a rehearsal is always possible.
func TestVersionOfRepository(t *testing.T) {
	if _, err := checkVersion(version.Application, rehearsal, "", ""); err != nil {
		t.Error(err)
	}
}
