package parser

import (
	"strings"
	"testing"

	"legacyscope/internal/model"
)

func parserOf(name string) Func {
	return func(model.SourceFile, string) model.ParsedUnit { return model.ParsedUnit{Path: name} }
}

// registrations are languages of which two have a parser.
func registrations() []Registration {
	return []Registration{
		{Language: model.LanguageRPGLE, Extensions: []string{".rpgle", ".sqlrpgle", ".rpgleinc"}, Parse: parserOf("RPGLE")},
		{Language: model.LanguageCOBOL, Extensions: []string{".cbl", ".SQLCBLLE"}, Parse: parserOf("COBOL")},
		{Language: model.LanguageDDS, Extensions: []string{".pf", ".lf"}},
		{Language: model.LanguageSQL, Extensions: []string{".sql"}},
	}
}

func newRegistry(t testing.TB, registrations ...Registration) *Registry {
	t.Helper()
	r, err := NewRegistry(registrations...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// checkLookup compares the language and whether the parser is the right one.
func checkLookup(t testing.TB, r *Registry, path string, language model.Language, hasParser bool) {
	t.Helper()
	got, parse := r.Lookup(path)
	if got != language || (parse != nil) != hasParser {
		t.Errorf("%q: got language %q and parser %t, want %q and %t", path, got, parse != nil, language, hasParser)
	} else if hasParser && parse(model.SourceFile{}, "").Path != string(language) {
		t.Errorf("%q: got the parser of another language", path)
	}
}

func TestLookup(t *testing.T) {
	r := newRegistry(t, registrations()...)
	for _, tt := range []struct {
		path      string
		language  model.Language
		hasParser bool
	}{
		{"ORDER.RPGLE", model.LanguageRPGLE, true},
		{"order.PGM.RpGlE", model.LanguageRPGLE, true},
		{"src.v2/ORDER.sqlrpgle", model.LanguageRPGLE, true},
		{"common.RPGLEINC", model.LanguageRPGLE, true},
		{"PAYMENT.SQLCBLLE", model.LanguageCOBOL, true},
		{"payment.sqlcblle", model.LanguageCOBOL, true},
		{"CUSTOMER.PF", model.LanguageDDS, false},
		{"dir/orders.sql", model.LanguageSQL, false},
		{"Заказ 日本.rpgle", model.LanguageRPGLE, true},
		{"a..rpgle", model.LanguageRPGLE, true},

		{"ORDER.rpgle.bak", "", false},
		{"README.md", "", false},
		{"report.json", "", false},
		{"ORDER", "", false},
		{"ORDER.", "", false},
		{"", "", false},
		{"rpgle", "", false},
		{"dir.rpgle/ORDER", "", false},
		{"dir.rpgle/", "", false},
		{"ORDER.rpgle ", "", false},
		{"ORDER.rpgl", "", false},
		{"ORDER.rpglex", "", false},
		{`ORDER.rpgle\x`, "", false},
		// These letters become ASCII letters in Unicode case rules.
		{"ORDER.rpgleİnc", "", false},
		{"ORDER.ſql", "", false},
		{"ORDER.rpgle\xff", "", false},
	} {
		checkLookup(t, r, tt.path, tt.language, tt.hasParser)
	}
	checkLookup(t, newRegistry(t), "ORDER.rpgle", "", false)
	all := newRegistry(t, Registration{Language: "ALL", Extensions: []string{".abcdefghijklmnopqrstuvwxyz0123456789"}, Parse: parserOf("ALL")})
	checkLookup(t, all, "x.ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", "ALL", true)
}

func TestInvalidRegistrations(t *testing.T) {
	for name, tt := range map[string]struct {
		more Registration
		want string
	}{
		"language twice":             {Registration{Language: model.LanguageRPGLE, Extensions: []string{".new"}}, "language RPGLE is registered twice"},
		"language without parser":    {Registration{Language: model.LanguageSQL, Extensions: []string{".ddl"}, Parse: parserOf("SQL")}, "language SQL is registered twice"},
		"extension of another":       {Registration{Language: model.LanguageCL, Extensions: []string{".clle", ".rpgle"}}, `extension ".rpgle" is registered for RPGLE and CL`},
		"extension in another case":  {Registration{Language: model.LanguageCL, Extensions: []string{".RpgLe"}}, `extension ".rpgle" is registered for RPGLE and CL`},
		"extension in another case ": {Registration{Language: model.LanguageCL, Extensions: []string{".sqlcblle"}}, `extension ".sqlcblle" is registered for COBOL and CL`},
		"extension twice":            {Registration{Language: model.LanguageCL, Extensions: []string{".clle", ".CLLE"}}, `extension ".clle" is registered for CL and CL`},
		"no language":                {Registration{Extensions: []string{".clle"}}, "has no name"},
		"no extensions":              {Registration{Language: model.LanguageCL}, "CL has no extensions"},
		"no dot":                     {Registration{Language: model.LanguageCL, Extensions: []string{"clle"}}, `invalid extension "clle"`},
		"empty extension":            {Registration{Language: model.LanguageCL, Extensions: []string{""}}, `invalid extension ""`},
		"only a dot":                 {Registration{Language: model.LanguageCL, Extensions: []string{"."}}, `invalid extension "."`},
		"two dots":                   {Registration{Language: model.LanguageCL, Extensions: []string{".pgm.clle"}}, `invalid extension ".pgm.clle"`},
		"separator":                  {Registration{Language: model.LanguageCL, Extensions: []string{".cl/le"}}, `invalid extension ".cl/le"`},
		"no ASCII":                   {Registration{Language: model.LanguageCL, Extensions: []string{".clİ"}}, `invalid extension ".clİ"`},
	} {
		for _, all := range [][]Registration{append(registrations(), tt.more), append([]Registration{tt.more}, registrations()...)} {
			r, err := NewRegistry(all...)
			if err == nil || r != nil {
				t.Errorf("%s: no error", name)
			} else if all[0].Language == model.LanguageRPGLE && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("%s: got %q, want %q", name, err, tt.want)
			}
		}
	}
}

// ISSUE-054: the case of the name makes no other language.
func TestLanguageInAnotherCase(t *testing.T) {
	conflicts := 0
	for _, language := range []model.Language{model.LanguageRPGLE, model.LanguageRPG, model.LanguageCOBOL, model.LanguageCL, model.LanguageDDS, model.LanguageSQL} {
		for lowered := 1; lowered < 1<<len(language); lowered++ { // a bit for each letter
			name := []byte(language)
			for i := range name {
				if lowered>>i&1 == 1 {
					name[i] += 'a' - 'A'
				}
			}
			one, two := Registration{Language: language, Extensions: []string{".one"}}, Registration{Language: model.Language(name), Extensions: []string{".two"}, Parse: parserOf("x")}
			for _, both := range [][]Registration{{one, two}, {two, one}} {
				conflicts++
				if r, err := NewRegistry(both...); r != nil || err == nil || !strings.Contains(err.Error(), "language "+string(both[1].Language)+" is registered twice") {
					t.Errorf("%s and %s: got %v", both[0].Language, both[1].Language, err)
				}
			}
		}
	}
	if conflicts != 172 {
		t.Errorf("compared %d pairs, want 172", conflicts)
	}
}

// The name is used in reports, so it stays as it was registered.
func TestSimilarLanguages(t *testing.T) {
	r := newRegistry(t, Registration{Language: model.LanguageRPG, Extensions: []string{".rpg"}}, Registration{Language: model.LanguageRPGLE, Extensions: []string{".rpgle"}},
		Registration{Language: "TESTLANG", Extensions: []string{".test"}}, Registration{Language: "MixedCase", Extensions: []string{".mixed"}, Parse: parserOf("MixedCase")})
	checkLookup(t, r, "a.rpg", model.LanguageRPG, false)
	checkLookup(t, r, "a.rpgle", model.LanguageRPGLE, false)
	checkLookup(t, r, "a.test", "TESTLANG", false)
	checkLookup(t, r, "a.mixed", "MixedCase", true)
}

func TestRegistryNeverChanges(t *testing.T) {
	all := registrations()
	r := newRegistry(t, all...)
	all[0].Extensions[0] = ".pf"
	all[0].Language = model.LanguageSQL
	all[2].Parse = parserOf("DDS")
	checkLookup(t, r, "A.rpgle", model.LanguageRPGLE, true)
	checkLookup(t, r, "A.pf", model.LanguageDDS, false)
}

func FuzzLookup(f *testing.F) {
	for _, path := range []string{"ORDER.RPGLE", "src.v2/ORDER.sqlrpgle", "ORDER.rpgle.bak", "ORDER.", "a.SQL/b", ".pf", "\xff.rpgle", "x.ſql", "", "/.sql", `a\b.lf`} {
		f.Add(path)
	}
	r, err := NewRegistry(registrations()...)
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, path string) {
		// The slow definition: the name ends with a registered extension,
		// apart from the case of ASCII letters.
		var want model.Language
		hasParser := false
		for _, registration := range registrations() {
			for _, extension := range registration.Extensions {
				if start := len(path) - len(extension); start >= 0 && equalASCII(path[start:], extension) {
					want, hasParser = registration.Language, registration.Parse != nil
				}
			}
		}
		checkLookup(t, r, path, want, hasParser)
		checkLookup(t, r, "dir.sql/"+path, want, hasParser)
		for _, registration := range registrations() {
			checkLookup(t, r, path+registration.Extensions[0], registration.Language, registration.Parse != nil)
		}
		checkLookup(t, r, path+".sql/", "", false)
		checkLookup(t, r, path+".sql~", "", false)
	})
}

func equalASCII(a, b string) bool {
	for i := range len(a) {
		if a[i] != b[i] && (a[i]^b[i] != 0x20 || a[i]|0x20 < 'a' || a[i]|0x20 > 'z') {
			return false
		}
	}
	return len(a) == len(b)
}

func BenchmarkRegistryLookup(b *testing.B) {
	r := newRegistry(b, registrations()...)
	for name, path := range map[string]string{"lower": "src/orders/ORDER.sqlrpgle", "upper": "SRC/ORDERS/ORDER.SQLRPGLE", "unknown": "docs/orders/README.md", "long": strings.Repeat("directory/", 400) + "ORDER.rpgle"} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r.Lookup(path)
			}
		})
	}
}
