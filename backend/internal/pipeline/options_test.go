package pipeline

import (
	"strings"
	"testing"
)

// invalidInputs are rejected before anything is done.
var invalidInputs = map[string]struct {
	root    string
	options Options
	want    string
}{
	"no root":                {"", Options{}, "the project directory is empty"},
	"root without UTF-8":     {"dir-\xff", Options{}, "the project directory is not valid UTF-8"},
	"empty name":             {".", Options{ProjectName: new("")}, "the project name is empty"},
	"name without UTF-8":     {".", Options{ProjectName: new("a\xc3")}, "the project name is not valid UTF-8"},
	"empty target":           {".", Options{Target: new("")}, "the impact target is empty"},
	"target without UTF-8":   {".", Options{Target: new("program:\xed\xa0\x80")}, "the impact target is not valid UTF-8"},
	"version without UTF-8":  {".", Options{AnalyzerVersion: "1\x80"}, "the analyzer version is not valid UTF-8"},
	"root before everything": {"", Options{ProjectName: new("\xff"), Target: new("")}, "the project directory is empty"},
}

func TestCheckInput(t *testing.T) {
	for name, tt := range invalidInputs {
		if err := checkInput(tt.root, tt.options); err == nil || err.Error() != tt.want {
			t.Errorf("%s: got %v, want %s", name, err, tt.want)
		}
	}
	for _, text := range []string{" ", "\n", "x", " x ", "\x00", "\uFFFD", "Заказ 日本", strings.Repeat("x", 100_000)} {
		if err := checkInput(text, Options{ProjectName: &text, Target: &text, AnalyzerVersion: text}); err != nil {
			t.Errorf("%.20q: got %v", text, err)
		}
	}
	if err := checkInput(".", Options{}); err != nil {
		t.Error(err)
	}
}
