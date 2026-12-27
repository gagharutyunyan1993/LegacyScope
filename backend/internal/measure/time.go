package measure

import (
	"runtime"
	"slices"
	"testing"
	"time"
)

const (
	minRuns = 3
	maxRuns = 9

	// shortest is the time that one measurement takes at least. The clock of
	// Windows moves in steps of about half a millisecond, so a shorter time is
	// not exact and can even be zero.
	shortest = 5 * time.Millisecond

	// hopeless is a time after which a clear failure needs no confirmation: a
	// quadratic function would otherwise take several minutes.
	hopeless = 5 * time.Second
)

// TimeGrowth reports an error if the time grows clearly faster than the input,
// which is factor times as large for the second function. The time may grow by
// three times the factor; a factor of 8 gives 24, and quadratic growth 64.
func TimeGrowth(t testing.TB, name string, factor int, small, large func()) {
	t.Helper()
	Time(t, name, small, large, growth(factor))
}

// TimeGrowthWithin is like TimeGrowth, but the time for the larger input also
// has a fixed limit, which must be far above the normal time.
func TimeGrowthWithin(t testing.TB, name string, most time.Duration, factor int, small, large func()) {
	t.Helper()
	Time(t, name, small, large, func(small time.Duration) time.Duration { return min(most, growth(factor)(small)) })
}

func growth(factor int) func(small time.Duration) time.Duration {
	return func(small time.Duration) time.Duration {
		// Sorting and the caches of the processor cost more than in proportion.
		// Short times depend too much on other work of the computer.
		return max(100*time.Millisecond, 3*time.Duration(factor)*small)
	}
}

// TimeLimit reports an error if a function takes longer than the limit, which
// must be far above the normal time.
func TimeLimit(t testing.TB, name string, limit time.Duration, f func()) {
	t.Helper()
	Time(t, name, func() {}, f, func(time.Duration) time.Duration { return limit })
}

// Time reports an error if the second function takes longer than the limit for
// the time of the first one.
func Time(t testing.TB, name string, small, large func(), limit func(small time.Duration) time.Duration) {
	t.Helper()
	smallTime, largeTime, isFast := compare(func() (time.Duration, time.Duration) { return timeOf(small), timeOf(large) }, limit)
	t.Logf("%-30s %12s %12s", name, smallTime, largeTime)
	if !isFast {
		t.Errorf("%s: %s, more than the limit of %s; the smaller input takes %s", name, largeTime, limit(smallTime), smallTime)
	}
}

// compare returns the medians of several runs and whether the second one is
// within the limit. The first run only fills caches. Both inputs take turns, so
// that a change of the speed of the computer concerns both.
//
// If a median is above the limit, more runs follow: work of other processes is
// unlikely to disturb most of them, but a slow function is slow in all. They are
// not necessary if even the shortest time is far above the limit.
func compare(run func() (small, large time.Duration), limit func(small time.Duration) time.Duration) (small, large time.Duration, isFast bool) {
	small, large = run()
	if large > hopeless && large > 2*limit(small) {
		return small, large, false
	}
	var smalls, larges []time.Duration
	for len(larges) < maxRuns {
		s, l := run()
		smalls, larges = append(smalls, s), append(larges, l)
		if len(larges) < minRuns || len(larges)%2 == 0 {
			continue
		}
		small, large = median(smalls), median(larges)
		if large <= limit(small) {
			return small, large, true
		}
		if slices.Min(larges) > 2*limit(small) {
			break
		}
	}
	return small, large, false
}

func median(times []time.Duration) time.Duration {
	return slices.Sorted(slices.Values(times))[len(times)/2]
}

// timeOf returns the time of one call. A fast function is called several times.
func timeOf(f func()) time.Duration {
	runtime.GC() // what earlier runs have left must not be collected now
	start := time.Now()
	for calls := 1; ; calls++ {
		f()
		if took := time.Since(start); took >= shortest {
			return took / time.Duration(calls)
		}
	}
}
