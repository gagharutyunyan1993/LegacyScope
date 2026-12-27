//go:build performance

package lexer

import (
	"fmt"
	"testing"
	"time"

	"legacyscope/internal/measure"
)

func TestPerformanceDamagedCode(t *testing.T) {
	const factor, size = 8, 1 << 19
	for _, code := range damagedCodes {
		small, large := repeatedCode(code, size/factor), repeatedCode(code, size)
		name := fmt.Sprintf("%q", code)
		measure.TimeGrowthWithin(t, name, 2*time.Second, factor, func() { Tokenize(small) }, func() { Tokenize(large) })
	}
}

// Copying the name for every part takes seconds, and normal are milliseconds.
func TestPerformanceLongNames(t *testing.T) {
	const factor, parts = 8, 200_000
	small, large := longName(parts/factor), longName(parts)
	measure.TimeGrowthWithin(t, "long name", time.Second, factor, func() { Tokenize(small) }, func() { Tokenize(large) })
}
