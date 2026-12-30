package pipeline

import (
	"os"
	"path/filepath"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/resolver"
)

const samplesDir = "../../../samples/rpgle"

// The numbers were counted without this package.
func TestSamples(t *testing.T) {
	type counts struct{ files, units, declarations, references, diagnostics int }
	want := map[string]counts{
		"01-basic": {1, 1, 19, 4, 0}, "02-procedures": {2, 2, 18, 6, 0}, "03-program-calls": {4, 3, 15, 6, 0}, "04-copybooks": {13, 12, 15, 14, 4},
		"05-embedded-sql": {2, 2, 10, 34, 0}, "06-native-files": {3, 3, 15, 14, 8}, "07-dynamic-references": {3, 3, 11, 6, 3}, "08-circular-dependencies": {5, 5, 15, 8, 2},
		"09-unsupported-syntax": {6, 3, 6, 6, 7}, "10-ambiguous-references": {8, 8, 16, 13, 0}, "11-order-demo": {2, 2, 5, 6, 0},
	}
	entries, err := os.ReadDir(samplesDir)
	noError(t, err)
	var sum counts
	total := map[string]int{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		root := filepath.Join(samplesDir, entry.Name())
		files := &fakeProject{project: open(t, root), onListed: func(paths []string) { total["files of all kinds"] += len(paths) }}
		sources, err := collect(files, registry(t), nil)
		noError(t, err)
		total["reads"] += len(files.reads)
		var got counts
		for _, s := range sources {
			got.files++
			total[string(s.File.Status)]++
			if s.File.SHA256 != nil {
				total["hashes"]++
			}
			for _, d := range s.Diagnostics {
				total[string(d.Code)]++
				total["diagnostics"]++
			}
			if s.Unit != nil {
				got.units++
				got.declarations += len(s.Unit.Declarations)
				got.references += len(s.Unit.References)
				got.diagnostics += len(s.Unit.Diagnostics)
				total["diagnostics"] += len(s.Unit.Diagnostics)
				if s.Unit.CopybookOnly {
					total["only copybooks"]++
				}
			}
		}
		if got != want[entry.Name()] {
			t.Errorf("%s: got %+v, want %+v", entry.Name(), got, want[entry.Name()])
		}
		sum = counts{sum.files + got.files, sum.units + got.units, sum.declarations + got.declarations, sum.references + got.references, sum.diagnostics + got.diagnostics}
		p, err := resolver.Resolve(sources, resolver.DefaultConfig())
		noError(t, err)
		total["resolved dependencies"] += len(p.Dependencies)
		total["resolved diagnostics"] += len(p.Diagnostics)
		total["scenarios"]++
	}
	if want := (counts{49, 44, 145, 117, 24}); sum != want {
		t.Errorf("got %+v, want %+v", sum, want)
	}
	for name, want := range map[string]int{
		"scenarios": len(want), "files of all kinds": 50, "reads": 45, "hashes": 45, "only copybooks": 6, "diagnostics": 29,
		string(model.SourceStatusParsed): 44, string(model.SourceStatusSkipped): 4, string(model.SourceStatusFailed): 1,
		string(model.DiagnosticUnsupportedLanguage): 4, string(model.DiagnosticInvalidEncoding): 1,
		"resolved dependencies": 110, "resolved diagnostics": 50,
	} {
		if total[name] != want {
			t.Errorf("%s: got %d, want %d", name, total[name], want)
		}
	}
}
