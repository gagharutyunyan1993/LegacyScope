package pipeline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"legacyscope/internal/model"
	"legacyscope/internal/parser/rpgle"
	"legacyscope/internal/resolver"
)

// FuzzCollectSources checks the rules of the table in the document
// analysis-pipeline.md for one file of any kind and content between two others.
func FuzzCollectSources(f *testing.F) {
	extensions := []string{".rpgle", ".SQLRPGLE", ".rpgleinc", ".rpg", ".cbl", ".clle", ".dspf", ".sql", ".txt", ""}
	for i, content := range []string{valid, "**FREE\nexec sql select a into :b from c;\n", "      /copy a\n     C\n", "x", "\xff", "a\x00b", "\ufeff**FREE\r\ndcl-s x char(1;\r", "** panic", "**FREE\n/copy a.rpgle\n// panic\n", ""} {
		f.Add([]byte(content), uint8(i%3))
		f.Add([]byte(content), uint8(i))
	}
	files := registry(f)
	unstable := testRegistry(f, func(file model.SourceFile, text string) model.ParsedUnit {
		unit := rpgle.Parse(file, text)
		if strings.Contains(text, "panic") {
			panic(text)
		}
		return unit
	})
	root := f.TempDir()
	noError(f, os.WriteFile(filepath.Join(root, "a.rpgle"), []byte(valid), 0o666))
	noError(f, os.WriteFile(filepath.Join(root, "z.rpgle"), []byte(valid), 0o666))
	f.Fuzz(func(t *testing.T, content []byte, kind uint8) {
		extension := extensions[int(kind)%len(extensions)]
		name := "m" + extension
		noError(t, os.WriteFile(filepath.Join(root, name), content, 0o666))
		defer func() { noError(t, os.Remove(filepath.Join(root, name))) }()

		registry, isParsed := files, int(kind)%len(extensions) < 3
		if kind >= 128 {
			registry, isParsed = unstable, extension == ".rpgle"
		}
		language, _ := registry.Lookup(name)
		sources, err := collectSources(root, registry, nil)
		noError(t, err)
		again, err := collectSources(root, registry, nil)
		noError(t, err)
		if !reflect.DeepEqual(sources, again) {
			t.Error("the result is different every time")
		}
		count := 3
		if language == "" {
			count = 2
		}
		if len(sources) != count || sources[0].File.Path != "a.rpgle" || sources[count-1].File.Path != "z.rpgle" || sources[0].Unit == nil || sources[count-1].Unit == nil {
			t.Fatalf("got %+v", sources)
		}
		if _, err := resolver.Resolve(sources, resolver.DefaultConfig()); err != nil {
			t.Errorf("the resolver does not accept the sources: %v", err)
		}
		if count == 2 {
			return
		}
		want := "PARSED"
		switch {
		case !isParsed:
			want = "SKIPPED UNSUPPORTED_LANGUAGE"
		case !utf8.Valid(content) || bytes.IndexByte(content, 0) >= 0:
			want = "FAILED INVALID_ENCODING"
		case kind >= 128 && bytes.Contains(content, []byte("panic")):
			want = "FAILED PARSER_FAILURE"
		}
		s := sources[1]
		got := string(s.File.Status)
		for _, d := range s.Diagnostics {
			got += " " + string(d.Code)
		}
		if got != want || (s.Unit != nil) != (want == "PARSED") {
			t.Errorf("got %s, want %s", got, want)
		}
		hash := sha256.Sum256(content)
		if (s.File.SHA256 != nil) != isParsed || isParsed && *s.File.SHA256 != hex.EncodeToString(hash[:]) {
			t.Errorf("wrong hash %v", s.File.SHA256)
		}
	})
}
