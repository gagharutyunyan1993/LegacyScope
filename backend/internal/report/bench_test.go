package report

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"legacyscope/internal/measure"
	"legacyscope/internal/model"
)

func dependencies(size int) model.AnalysisResult {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	for i := range size {
		n := strconv.Itoa(i)
		result.Dependencies = append(result.Dependencies, model.Dependency{
			ID: "dep:" + n, Source: "program:PROGRAM" + n, Target: "table:LIBRARY.TABLE" + n, Type: model.DependencyReads, Resolution: model.ResolutionExact,
			Evidence: model.SourceLocation{File: "sources/PROGRAM" + n + ".sqlrpgle", StartLine: i, EndLine: i + 3},
		})
	}
	return result
}

func diagnostics(size int) model.AnalysisResult {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	for i := range size {
		n := strconv.Itoa(i)
		result.Diagnostics = append(result.Diagnostics, model.Diagnostic{
			ID: "diag:" + n, Severity: model.SeverityWarning, Code: model.DiagnosticUnknownProgram, MayHideDependencies: true, FileID: "file:PROGRAM" + n + ".rpgle",
			Message:  "Program INVOICE" + n + " is called, but its source is not in the project.",
			Location: &model.SourceLocation{File: "PROGRAM" + n + ".rpgle", StartLine: i, EndLine: i},
		})
	}
	return result
}

// large contains all kinds of entities.
func large(size int) model.AnalysisResult {
	result := dependencies(5 * size)
	result.Diagnostics = diagnostics(size).Diagnostics
	for i := range size {
		n := strconv.Itoa(i)
		file, program, table := "file:PROGRAM"+n+".rpgle", "program:PROGRAM"+n, "table:TABLE"+n
		location := model.SourceLocation{File: "PROGRAM" + n + ".rpgle", StartLine: 1, EndLine: 9}
		result.Files = append(result.Files, model.SourceFile{ID: file, Path: location.File, Language: model.LanguageRPGLE, Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusParsed, SHA256: new(strings.Repeat("a", 64))})
		result.Programs = append(result.Programs, model.Program{ID: program, Name: "PROGRAM" + n, FileID: &file})
		result.Procedures = append(result.Procedures, model.Procedure{ID: "procedure:PROGRAM" + n + ".RUN", Name: "RUN", OwnerID: &program, Location: &location})
		result.Variables = append(result.Variables, model.Variable{ID: "variable:PROGRAM" + n + ".X", Name: "X", Kind: model.VariableKindVariable, DataType: new("char(10)"), OwnerID: program, Location: location})
		result.Tables = append(result.Tables, model.DatabaseTable{ID: table, Name: "TABLE" + n})
		result.Columns = append(result.Columns, model.DatabaseColumn{ID: "column:TABLE" + n + ".ID", Name: "ID", TableID: table})
	}
	return result
}

// text contains size bytes in texts of about 1 KB.
func text(piece string, size int) model.AnalysisResult {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	message := strings.Repeat(piece, 1024/len(piece))
	for range size / len(message) {
		result.Diagnostics = append(result.Diagnostics, model.Diagnostic{Message: message})
	}
	return result
}

// deepImpact is the impact of a chain in which every program calls the next.
func deepImpact(size int) model.AnalysisResult {
	result := model.NewAnalysisResult("1.0", "0.1.0")
	path := make([]string, size)
	items := make([]model.ImpactItem, size)
	for i := range size {
		path[i] = "dep:" + strconv.Itoa(i+1)
		items[i] = model.NewImpactItem("program:PROGRAM"+strconv.Itoa(i), path[:i+1])
	}
	result.Impact = new(model.NewImpactResult("program:LAST", true, items))
	return result
}

type counter int

func (c *counter) Write(p []byte) (int, error) {
	*c += counter(len(p))
	return len(p), nil
}

func benchmarkReport(b *testing.B, result model.AnalysisResult) {
	var size counter
	if err := Write(&size, &result); err != nil {
		b.Fatal(err)
	}
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		if err := Write(io.Discard, &result); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(size), "JSON-bytes")
}

func BenchmarkReportEmpty(b *testing.B) {
	benchmarkReport(b, model.NewAnalysisResult("1.0", "0.1.0"))
}
func BenchmarkReportSmall(b *testing.B)            { benchmarkReport(b, read(b, golden(b, "impact.json"))) }
func BenchmarkReportLarge(b *testing.B)            { benchmarkReport(b, large(20_000)) }
func BenchmarkReportManyDependencies(b *testing.B) { benchmarkReport(b, dependencies(100_000)) }
func BenchmarkReportManyDiagnostics(b *testing.B)  { benchmarkReport(b, diagnostics(100_000)) }
func BenchmarkReportUnicode(b *testing.B) {
	benchmarkReport(b, text("Привет Հայաստան 日本語 😀 \u2028", 1<<20))
}
func BenchmarkReportEscaping(b *testing.B)   { benchmarkReport(b, text("\"\\\n\t\x00\x1b", 1<<20)) }
func BenchmarkReportDeepImpact(b *testing.B) { benchmarkReport(b, deepImpact(2000)) }

func benchmarkFile(b *testing.B, result model.AnalysisResult, mode WriteMode) {
	newProject(b)
	var size counter
	noError(b, Write(&size, &result))
	noError(b, WriteFile("report.json", "project", &result, CreateOnly))
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		if mode == CreateOnly {
			noError(b, os.Remove("report.json"))
		}
		noError(b, WriteFile("report.json", "project", &result, mode))
	}
}

func BenchmarkWriteFileSmall(b *testing.B) {
	benchmarkFile(b, read(b, golden(b, "impact.json")), CreateOnly)
}
func BenchmarkWriteFileOverwrite(b *testing.B) {
	benchmarkFile(b, read(b, golden(b, "impact.json")), Overwrite)
}
func BenchmarkWriteFileUnicode(b *testing.B) {
	benchmarkFile(b, text("Привет Հայաստան 日本語 😀 \u2028", 1<<20), CreateOnly)
}

// The files of the large report are not on the disk, so this measures the
// writing.
func BenchmarkWriteFileLarge(b *testing.B) { benchmarkFile(b, large(20_000), CreateOnly) }

func BenchmarkWriteFileManySources(b *testing.B) {
	for _, count := range []int{100, 1000, 10_000} {
		newProject(b)
		result := model.NewAnalysisResult("1.0", "0.1.0")
		for i := range count {
			dir := "src/" + strconv.Itoa(i/100)
			path := dir + "/PROGRAM" + strconv.Itoa(i) + ".rpgle"
			noError(b, os.MkdirAll("project/"+dir, 0o777))
			noError(b, os.WriteFile("project/"+path, nil, 0o666))
			result.Files = append(result.Files, model.SourceFile{ID: model.FileID(path), Path: path, Language: model.LanguageRPGLE, Status: model.SourceStatusParsed})
		}
		for _, output := range []string{"new.json", "project/reports/analysis.json"} {
			name, mode := "new", CreateOnly
			if output != "new.json" {
				name, mode = "overwrite", Overwrite
			}
			b.Run(fmt.Sprintf("files=%d/%s/check", count, name), func(b *testing.B) {
				d := destination{mode: mode, files: osFiles{}, path: output, root: "project", sources: result.Files}
				for b.Loop() {
					_, err := d.check()
					noError(b, err)
				}
			})
			b.Run(fmt.Sprintf("files=%d/%s/file", count, name), func(b *testing.B) {
				for b.Loop() {
					noError(b, WriteFile(output, "project", &result, mode))
					if output == "new.json" {
						noError(b, os.Remove(output))
					}
				}
			})
		}
		b.Run(fmt.Sprintf("files=%d/serialize", count), func(b *testing.B) {
			for b.Loop() {
				noError(b, Write(io.Discard, &result))
			}
		})
	}
}

// Eight times as much data must not take much more than eight times as long,
// and the memory must not depend on the size of the report.
func TestTimeOfReport(t *testing.T) {
	for name, create := range map[string]func(int) model.AnalysisResult{
		"dependencies": dependencies, "diagnostics": diagnostics,
		"one long text": func(size int) model.AnalysisResult { return nameOf(strings.Repeat("\\\u2028\x00", 20*size)) },
	} {
		measure := func(size int) time.Duration {
			result, best := create(size), time.Hour
			for range 5 {
				start := time.Now()
				if err := Write(io.Discard, &result); err != nil {
					t.Fatal(err)
				}
				best = min(best, time.Since(start))
			}
			return best
		}
		if small, big := measure(5000), measure(40_000); big > 30*small+time.Millisecond {
			t.Errorf("%s: %v for 8 times as much data, %v before", name, big, small)
		}
	}
	result := dependencies(40_000)
	if allocations := testing.AllocsPerRun(3, func() { Write(io.Discard, &result) }); allocations > 100 {
		t.Errorf("%.0f allocations for one report", allocations)
	}
}

// The memory must not depend on the size of the report.
func TestAllocationsOfReport(t *testing.T) {
	result := dependencies(40_000)
	bytes, objects := measure.Allocated(func() {
		if err := Write(io.Discard, &result); err != nil {
			t.Fatal(err)
		}
	})
	if objects > 100 || bytes > 1<<20 {
		t.Errorf("%d bytes in %d objects for one report", bytes, objects)
	}
}
