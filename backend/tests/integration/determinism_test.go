package integration

import (
	"path/filepath"
	"slices"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/tempdir"
)

// TestDeterminism creates the same files in different ways and places. The
// reports must have the same bytes.
func TestDeterminism(t *testing.T) {
	n := massSizes[len(massSizes)-1]
	enterprise := settlement(32, "LIBA", "LIBB").damaged()
	for _, project := range []struct {
		name string
		*expectation
	}{
		{"mass dependency", expectMassDependency(n, massDependency(n))},
		{"settlement", expectSettlement(32, enterprise, true, "LIBA", "LIBB")},
	} {
		t.Run(project.name, func(t *testing.T) {
			const target = "column:ORDERS.AMOUNT"
			reports := func(root string) [2]string {
				return [2]string{succeed(t, project.messages(), "analyze", root), succeed(t, project.messages(), "impact", root, "--target", target)}
			}
			root := create(t, project.files)
			want := reports(root)
			compare(t, "analyze", parse(t, want[0]), project.result)
			compare(t, target, parse(t, want[1]), project.withImpact(target))
			if reports(root) != want {
				t.Error("the reports of the second run are different")
			}

			reversed := project.files.paths()
			slices.Reverse(reversed)
			for _, tt := range []struct {
				name, dir string
				order     []string
			}{
				{"reversed", "", reversed},
				{"shuffled", "", project.files.shuffled(1)},
				{"shuffled again", "other/place", project.files.shuffled(2)},
				{"spaces", "legacy  system (copy)/my project", reversed},
				{"Unicode", "Заказы/注文 é 😀", project.files.shuffled(3)},
				{"name of a source", "APP0000.rpgle", reversed},
			} {
				root := filepath.Join(tempdir.New(t), filepath.FromSlash(tt.dir))
				project.files.write(t, root, tt.order)
				if reports(root) != want {
					t.Errorf("%s: the reports are different", tt.name)
				}
			}
			t.Chdir(root)
			if reports(".") != want {
				t.Error("the reports of the current directory are different")
			}
		})
	}
}

// TestLineEnds compares LF and CRLF: only the hashes of the files differ.
func TestLineEnds(t *testing.T) {
	const n = 10
	mass, enterprise := massDependency(n), settlement(n, "LIBA", "LIBB").damaged()
	for _, tt := range []struct {
		name     string
		lf, crlf *expectation
	}{
		{"mass dependency", expectMassDependency(n, mass), expectMassDependency(n, mass.withCRLF())},
		{"settlement", expectSettlement(n, enterprise, true, "LIBA", "LIBB"), expectSettlement(n, enterprise.withCRLF(), true, "LIBA", "LIBB")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lf, crlf := tt.lf.check(t, create(t, tt.lf.files)), tt.crlf.check(t, create(t, tt.crlf.files))
			for i := range lf {
				one, two := parse(t, lf[i]), parse(t, crlf[i])
				for k := range one.Files {
					if *one.Files[k].SHA256 == *two.Files[k].SHA256 {
						t.Errorf("%s has the same hash", one.Files[k].Path)
					}
				}
				withoutHashes(&one)
				withoutHashes(&two)
				if toJSON(one) != toJSON(two) {
					t.Errorf("report %d: the line ends change more than the hashes", i)
				}
			}
		})
	}
}

func withoutHashes(r *model.AnalysisResult) {
	for i := range r.Files {
		r.Files[i].SHA256 = nil
	}
}
