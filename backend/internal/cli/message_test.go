package cli

import (
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

func TestPrintable(t *testing.T) {
	for text, want := range map[string]string{
		"":                    "",
		"src/ORDER.rpgle: ok": "src/ORDER.rpgle: ok",
		"Заказ 注文 é e\u0301 👩\u200d💻":     "Заказ 注文 é e\u0301 👩\u200d💻",
		"no\u00a0break\u3000\ufffd\ufeff": "no\u00a0break\u3000\ufffd\ufeff",
		`C:\new\x "quoted" 'x'`:           `C:\new\x "quoted" 'x'`,
		"a\nb\r\n\tc\x00\x7f":             `a\nb\r\n\tc\x00\x7f`,
		"\x1b[31mred\u0085\u009b":         `\x1b[31mred\u0085\u009b`,
		"\u2028\u2029":                    `\u2028\u2029`,
		"\u202egpj.rpgle\u2066\u200f":     `\u202egpj.rpgle\u2066\u200f`,
		"a\xffb\xed\xa0\x80":              `a\xffb\xed\xa0\x80`,
	} {
		if got := printable(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func FuzzPrintable(f *testing.F) {
	for _, text := range []string{"src/ORDER.rpgle", "a\nb", "\xff\x1b[0m", "\u2028\u202e", `\"`} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		got := printable(text)
		if !utf8.ValidString(got) || strings.ContainsFunc(got, unicode.IsControl) || strings.ContainsAny(got, "\u2028\u2029\u202e") {
			t.Errorf("%q: got %q", text, got)
		}
		if strings.ContainsAny(text, `\"`) {
			return // cannot be converted back
		}
		if back, err := strconv.Unquote(`"` + got + `"`); err != nil || back != text {
			t.Errorf("%q: got %q, which is %q, %v", text, got, back, err)
		}
	})
}
