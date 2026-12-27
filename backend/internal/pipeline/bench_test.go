package pipeline

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"legacyscope/internal/tempdir"
)

func benchmark(b *testing.B, root string, size int) {
	r := registry(b)
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		_, err := collectSources(root, r, nil)
		noError(b, err)
	}
}

// benchmarkAnalyze measures everything up to the finished result.
func benchmarkAnalyze(b *testing.B, root string, size int, options Options) {
	b.SetBytes(int64(size))
	b.ReportAllocs()
	for b.Loop() {
		_, err := Analyze(root, options)
		noError(b, err)
	}
}

// program is a source of about 1 KB with declarations, calls and SQL. All
// programs together form a tree of calls whose root is the first one.
func program(i int) string {
	text := fmt.Sprintf("**FREE\n/copy copybooks/common.rpgleinc\ndcl-pr callNext extpgm('PROGRAM%d');\n  id packed(9);\nend-pr;\n", i/2)
	for p := range 5 {
		text += fmt.Sprintf("dcl-proc p%d;\n  dcl-s id packed(9);\n  exec sql select ID into :id from CUSTOMER where NAME = 'x';\n  if id > 0;\n    callNext(id);\n  endif;\nend-proc;\n", p)
	}
	return text
}

func manyFiles(b *testing.B, count int, extension string) (root string, size int) {
	files := map[string]string{"copybooks/common.rpgleinc": valid}
	for i := range count {
		text := program(i)
		files[fmt.Sprintf("src/%d/PROGRAM%d%s", i/100, i, extension)] = text
		size += len(text)
	}
	return writeProject(b, files), size
}

func BenchmarkCollectSourcesSmall(b *testing.B) {
	benchmark(b, filepath.Join(samplesDir, "11-order-demo"), 0)
}

func BenchmarkCollectSourcesManyFiles(b *testing.B) {
	for _, count := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("files=%d", count), func(b *testing.B) {
			root, size := manyFiles(b, count, ".rpgle")
			benchmark(b, root, size)
		})
	}
}

func BenchmarkCollectSourcesUnsupported(b *testing.B) {
	root, _ := manyFiles(b, 1000, ".cbl")
	benchmark(b, root, 0)
}

func BenchmarkCollectSourcesLargeFile(b *testing.B) {
	root, size := largeFile(b)
	benchmark(b, root, size)
}

func largeFile(b *testing.B) (root string, size int) {
	text := program(1) + strings.Repeat("callNext(id);\nexec sql select ID into :id from CUSTOMER where NAME = 'x';\n", 30_000)
	return writeProject(b, map[string]string{"LARGE.rpgle": text}), len(text)
}

func BenchmarkAnalyzeEmpty(b *testing.B) { benchmarkAnalyze(b, tempdir.New(b), 0, Options{}) }

func BenchmarkAnalyzeSmall(b *testing.B) {
	benchmarkAnalyze(b, filepath.Join(samplesDir, "11-order-demo"), 0, Options{})
}

func BenchmarkAnalyzeManyFiles(b *testing.B) {
	for _, count := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("files=%d", count), func(b *testing.B) {
			root, size := manyFiles(b, count, ".rpgle")
			benchmarkAnalyze(b, root, size, Options{})
		})
	}
}

func BenchmarkAnalyzeLargeFile(b *testing.B) {
	root, size := largeFile(b)
	benchmarkAnalyze(b, root, size, Options{})
}

// The target affects all programs.
func BenchmarkAnalyzeImpact(b *testing.B) {
	for _, count := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("files=%d", count), func(b *testing.B) {
			root, size := manyFiles(b, count, ".rpgle")
			options := Options{Target: new("program:PROGRAM0")}
			result, err := Analyze(root, options)
			noError(b, err)
			// All programs but the target, with five procedures each. Those
			// of the target are parts of it.
			if want := (count - 1) * 6; len(result.Impact.Items) != want {
				b.Fatalf("got %d affected entities, want %d", len(result.Impact.Items), want)
			}
			benchmarkAnalyze(b, root, size, options)
		})
	}
}

func BenchmarkAnalyzeUnsupported(b *testing.B) {
	root, _ := manyFiles(b, 1000, ".cbl")
	benchmarkAnalyze(b, root, 0, Options{})
}

// The names in the result are parts of the texts, but must not keep them.
func TestTextsAreNotKept(t *testing.T) {
	text := "**FREE\n/copy LIB/SRC,MEMBER\ndcl-s NAME char(1);\nCALLED();\nexec sql select ID into :NAME from CUSTOMER;\ndcl-s x char(1;\n" + strings.Repeat("// comment\n", 100_000)
	files := map[string]string{}
	for i := range 10 {
		files[fmt.Sprintf("%d.rpgle", i)] = text
	}
	root, r := writeProject(t, files), registry(t)
	memory := func() uint64 {
		var stats runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&stats)
		return stats.HeapAlloc
	}
	before := memory()
	sources, err := collectSources(root, r, nil)
	noError(t, err)
	if after := memory(); after > before+uint64(len(text)) {
		t.Errorf("the result keeps %d bytes of %d files with %d bytes each", after-before, len(sources), len(text))
	}
	runtime.KeepAlive(sources)
}
