//go:build performance

package rpgle

import (
	"fmt"
	"testing"
	"time"

	"legacyscope/internal/lexer"
	"legacyscope/internal/measure"
)

func TestPerformanceDamagedCode(t *testing.T) {
	const factor, size = 8, 1 << 19
	for _, code := range damagedCodes {
		small, large := lexer.Tokenize(repeatedCode(code, size/factor)), lexer.Tokenize(repeatedCode(code, size))
		name := fmt.Sprintf("%q", code)
		measure.TimeGrowthWithin(t, name, 2*time.Second, factor, func() { split("a.rpgle", small) }, func() { split("a.rpgle", large) })
	}
}

func TestPerformanceDamagedBlocks(t *testing.T) {
	for _, text := range damagedBlocks {
		parse := func(count int) func() {
			source := text.build(count)
			return func() { Parse(sourceFile("a.rpgle"), source) }
		}
		first := damagedBlockCounts[0]
		for _, count := range damagedBlockCounts[1:] {
			measure.TimeGrowth(t, fmt.Sprintf("%s/%d", text.name, count), count/first, parse(first), parse(count))
		}
	}
}

// A quadratic parser would need minutes.
func TestPerformanceLongNames(t *testing.T) {
	const factor, parts = 8, 200_000
	small, large := longName(parts/factor), longName(parts)
	parse := func(text string) func() {
		return func() {
			if unit := Parse(sourceFile("a.rpgle"), text); len(unit.Diagnostics) != 1 {
				t.Fatalf("got %d diagnostics", len(unit.Diagnostics))
			}
		}
	}
	measure.TimeGrowthWithin(t, "long name", 10*time.Second, factor, parse(small), parse(large))
}
