package demo

import (
	"bytes"
	"strings"
	"testing"

	"legacyscope/internal/cli"
)

func TestDecode(t *testing.T) {
	var out, messages bytes.Buffer
	if code := cli.Run([]string{"impact", sources, "--target", "program:EDIIMPORT"}, &out, &messages); code != 0 {
		t.Fatalf("exit code %d, %s", code, &messages)
	}
	report := out.String()
	document, ok := strings.CutSuffix(report, "\n")
	if !ok || !strings.HasSuffix(document, "}") {
		t.Fatalf("got the report\n%s", report)
	}
	for _, tt := range []struct {
		name, text string
		isValid    bool
	}{
		{"report", document, true},
		{"LF", document + "\n", true},
		{"CRLF", document + "\r\n", true},
		{"spaces and tabs", document + " \t  \t", true},
		{"line of text", report + "debug: done\n", false},
		{"empty object", report + "{}", false},
		{"second report", report + report, false},
		{"null", report + "null", false},
		{"number", report + "123", false},
		{"true", report + "true", false},
		{"start of a list", report + "[", false},
		{"NUL", report + "\x00", false},
		{"nothing", "", false},
		{"unfinished", strings.TrimSuffix(document, "}"), false},
		{"unknown field", `{"unknown": 1,` + strings.TrimPrefix(document, "{"), false},
	} {
		result, err := decode(tt.text)
		if (err == nil) != tt.isValid {
			t.Errorf("%s: got the error %v", tt.name, err)
		}
		if err == nil && tt.isValid && len(result.Dependencies) != 78 {
			t.Errorf("%s: got %d dependencies", tt.name, len(result.Dependencies))
		}
	}
}
