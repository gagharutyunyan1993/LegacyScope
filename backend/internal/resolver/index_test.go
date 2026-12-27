package resolver

import (
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// matches is a simple version of the index for one file and one pattern.
func matches(file model.SourceFile, language model.Language, pattern string) bool {
	rest, anyDirectory := strings.CutPrefix(pattern, "**/")
	name, isMember := strings.CutSuffix(rest, ".*")
	want, have := strings.Split(name, "/"), strings.Split(file.Path, "/")
	if len(have) < len(want) || len(have) > len(want) && !anyDirectory {
		return false
	}
	have = have[len(have)-len(want):]
	last := len(want) - 1
	for i := range last {
		if !strings.EqualFold(want[i], have[i]) {
			return false
		}
	}
	if !isMember {
		return strings.EqualFold(want[last], have[last])
	}
	for i := range len(have[last]) {
		if have[last][i] == '.' && strings.EqualFold(want[last], have[last][:i]) {
			return file.Language == language
		}
	}
	return false
}

func checkIndex(t *testing.T, paths []string, patterns []string) {
	t.Helper()
	slices.Sort(paths)
	var files []model.SourceFile
	for _, path := range slices.Compact(paths) {
		language := model.LanguageRPGLE
		if strings.HasSuffix(path, "g") {
			language = model.LanguageRPG
		}
		files = append(files, model.SourceFile{Path: path, Language: language})
	}
	index := newFileIndex(files)
	for _, language := range []model.Language{model.LanguageRPGLE, model.LanguageRPG, model.LanguageRPGLE} {
		var first []int
		for _, pattern := range patterns {
			var want []int
			for i, file := range files {
				if matches(file, language, pattern) {
					want = append(want, i)
				}
			}
			if got := index.match(language, pattern); !slices.Equal(got, want) {
				t.Fatalf("%s: pattern %q in %q: got %v, want %v", language, pattern, paths, got, want)
			}
			if len(first) == 0 {
				first = want
			}
		}
		if got := index.find(language, patterns); !slices.Equal(got, first) {
			t.Fatalf("%s: patterns %q in %q: got %v, want %v", language, patterns, paths, got, first)
		}
	}
}

func TestFoldCase(t *testing.T) {
	for _, texts := range [][]string{{"abc_1", "ABC_1", "aBc_1"}, {"straße", "STRAẞE"}, {"ФАЙЛ", "файл"}, {"k", "K", "\u212A"}, {"σ", "Σ", "ς"}, {"ı"}, {"İ"}, {"strasse"}, {""}} {
		for _, text := range texts {
			if foldCase(text) != foldCase(texts[0]) {
				t.Errorf("%q and %q are different", text, texts[0])
			}
		}
	}
	if foldCase("ı") == foldCase("i") || foldCase("ß") == foldCase("ss") {
		t.Error("different letters are the same")
	}
}

// FuzzPatterns uses any text as paths and patterns.
func FuzzPatterns(f *testing.F) {
	f.Add("a.rpgle\nsrc/A.rpgleinc\nSRC/a.b.rpg\nx/src/a.rpgle", "**/SRC/a.*\nsrc/a.*\nA.rpgle\n**/a.*")
	f.Add("ö/ß.rpgle\nÖ/ẞ.x.rpgle\n%/@[a].rpg", "**/ö/ß.*\n%/@[A].*\n**/@[a].rpg")
	f.Add("a\n/\n\n.a\na.\n..\n//a.b", ".*\n**/\n**/.*\n/\n\n*\n**/**/a\n..*")
	f.Fuzz(func(t *testing.T, paths, patterns string) {
		if len(paths)+len(patterns) < 2000 {
			checkIndex(t, strings.Split(paths, "\n"), strings.Split(patterns, "\n"))
		}
	})
}

// FuzzSimilarPaths builds paths and patterns from a few parts, so that most of
// them match something.
func FuzzSimilarPaths(f *testing.F) {
	f.Add([]byte{7, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30})
	f.Add([]byte{3, 0, 0, 0, 1, 0, 0, 2, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0})
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) > 200 {
			return
		}
		take := func(count int) int {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return int(b) % count
		}
		parts := []string{"a", "A", "b", "a.b", "A.B", "ab", "ö", "Ö", "k", "\u212A", "[a]", "100%", "a b", "**"}
		path := func() string {
			text := ""
			for range take(4) {
				text += parts[take(len(parts))] + "/"
			}
			return text + parts[take(len(parts))]
		}
		var paths, patterns []string
		for range 1 + take(12) {
			paths = append(paths, path()+[]string{".rpgle", ".RPGLE", ".rpg", ".b.rpgle", ".rpgleinc", ""}[take(6)])
		}
		for len(program) > 0 {
			patterns = append(patterns, []string{"", "**/"}[take(2)]+path()+[]string{".*", ".rpgle", ".rpg", ".b.*"}[take(4)])
		}
		checkIndex(t, paths, patterns)
	})
}
