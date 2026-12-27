package pipeline

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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

// program is a source of about 1 KB with declarations, calls and SQL.
func program(i int) string {
	return fmt.Sprintf("**FREE\n/copy copybooks/common.rpgleinc\ndcl-pr next extpgm('PROGRAM%d');\n  id packed(9);\nend-pr;\n", i) +
		strings.Repeat("dcl-proc p;\n  dcl-s id packed(9);\n  exec sql select ID into :id from CUSTOMER where NAME = 'x';\n  if id > 0;\n    next(id);\n  endif;\nend-proc;\n", 5)
}

func manyFiles(b *testing.B, count int, extension, text string) (string, int) {
	files := map[string]string{}
	for i := range count {
		files[fmt.Sprintf("src/%d/PROGRAM%d%s", i/100, i, extension)] = text
	}
	return writeProject(b, files), count * len(text)
}

func BenchmarkCollectSourcesSmall(b *testing.B) {
	benchmark(b, filepath.Join(samplesDir, "11-order-demo"), 0)
}

func BenchmarkCollectSourcesManyFiles(b *testing.B) {
	for _, count := range []int{100, 1000, 5000} {
		b.Run(fmt.Sprintf("files=%d", count), func(b *testing.B) {
			root, size := manyFiles(b, count, ".rpgle", program(1))
			benchmark(b, root, size)
		})
	}
}

func BenchmarkCollectSourcesUnsupported(b *testing.B) {
	root, _ := manyFiles(b, 1000, ".cbl", strings.Repeat("x", 1000))
	benchmark(b, root, 0)
}

func BenchmarkCollectSourcesLargeFile(b *testing.B) {
	text := program(1) + strings.Repeat("next(id);\nexec sql select ID into :id from CUSTOMER where NAME = 'x';\n", 30_000)
	benchmark(b, writeProject(b, map[string]string{"LARGE.rpgle": text}), len(text))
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
