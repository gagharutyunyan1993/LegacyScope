package measure

import (
	"testing"
	"time"
)

// recorder is a test whose errors are expected.
type recorder struct {
	testing.TB
	errors int
}

func (r *recorder) Helper()               {}
func (r *recorder) Logf(string, ...any)   {}
func (r *recorder) Errorf(string, ...any) { r.errors++ }

var kept []byte

func allocate(size, count int) func() {
	return func() {
		for range count {
			kept = make([]byte, size)
		}
	}
}

func TestAllocated(t *testing.T) {
	for _, tt := range []struct{ size, count int }{{1024, 100}, {1 << 20, 3}, {64, 10_000}} {
		bytes, objects := Allocated(allocate(tt.size, tt.count))
		// The runtime can allocate a little itself.
		if want := uint64(tt.size * tt.count); bytes < want || bytes > want+want/10 {
			t.Errorf("%+v: got %d bytes", tt, bytes)
		}
		if want := uint64(tt.count); objects < want || objects > want+want/10+20 {
			t.Errorf("%+v: got %d objects", tt, objects)
		}
	}
}

func TestMemoryGrowth(t *testing.T) {
	for name, tt := range map[string]struct {
		large     func()
		wantError int
	}{
		"in proportion":  {allocate(1024, 800), 0},
		"in steps":       {allocate(1500, 800), 0}, // 12 times the memory; the limit is 16
		"larger objects": {allocate(8192, 800), 1},
		"more objects":   {allocate(16, 6400), 1},
	} {
		r := &recorder{TB: t}
		if MemoryGrowth(r, name, 8, allocate(1024, 100), tt.large); r.errors != tt.wantError {
			t.Errorf("%s: got %d errors", name, r.errors)
		}
	}
}

func TestCompare(t *testing.T) {
	const ms = time.Millisecond
	limit := func(small time.Duration) time.Duration { return max(100*ms, 24*small) }
	for name, tt := range map[string]struct {
		small, large []time.Duration // the last value is repeated
		runs         int
		isFast       bool
	}{
		"in proportion":           {[]time.Duration{20 * ms}, []time.Duration{160 * ms}, 4, true},
		"quadratic":               {[]time.Duration{20 * ms}, []time.Duration{1280 * ms}, 4, false},
		"short":                   {[]time.Duration{0}, []time.Duration{99 * ms}, 4, true},
		"at the limit":            {[]time.Duration{10 * ms}, []time.Duration{240 * ms}, 4, true},
		"above the limit":         {[]time.Duration{10 * ms}, []time.Duration{241 * ms}, 10, false},
		"slow first run":          {[]time.Duration{20 * ms}, []time.Duration{5000 * ms, 160 * ms}, 4, true},
		"one disturbed run":       {[]time.Duration{20 * ms}, []time.Duration{160 * ms, 5000 * ms, 160 * ms}, 4, true},
		"two disturbed runs":      {[]time.Duration{20 * ms}, []time.Duration{160 * ms, 5000 * ms, 5000 * ms, 160 * ms}, 6, true},
		"small run disturbed":     {[]time.Duration{20 * ms, 20 * ms, 300 * ms, 20 * ms}, []time.Duration{1280 * ms}, 4, false},
		"hopeless":                {[]time.Duration{20 * ms}, []time.Duration{5001 * ms}, 1, false},
		"long and near the limit": {[]time.Duration{200 * ms}, []time.Duration{5001 * ms}, 10, false},
		"long, but in proportion": {[]time.Duration{2000 * ms}, []time.Duration{16_000 * ms}, 4, true},
	} {
		runs := 0
		small, large, isFast := compare(func() (time.Duration, time.Duration) {
			runs++
			return tt.small[min(runs, len(tt.small))-1], tt.large[min(runs, len(tt.large))-1]
		}, limit)
		if runs != tt.runs || isFast != tt.isFast || isFast != (large <= limit(small)) {
			t.Errorf("%s: got %s and %s after %d runs, %t", name, small, large, runs, isFast)
		}
	}
}

// The limits are far away from the times, so the speed does not matter.
func TestTimes(t *testing.T) {
	wait := func() { time.Sleep(time.Millisecond) }
	r := &recorder{TB: t}
	TimeGrowth(r, "growth", 1_000_000, wait, wait)
	TimeGrowthWithin(r, "growth", time.Hour, 1_000_000, wait, wait)
	TimeLimit(r, "limit", time.Hour, wait)
	if r.errors != 0 {
		t.Errorf("got %d errors", r.errors)
	}
	TimeLimit(r, "limit", 0, wait)
	if r.errors != 1 {
		t.Errorf("got %d errors for a function that is too slow", r.errors)
	}
	TimeGrowthWithin(r, "growth", 0, 1_000_000, wait, wait)
	if r.errors != 2 {
		t.Errorf("got %d errors for a function above the fixed limit", r.errors)
	}
}

// A function that is faster than the clock is called until all calls together
// take long enough. How many are necessary depends on the computer.
func TestShortestTime(t *testing.T) {
	calls := 0
	if got := timeOf(func() { calls++ }); (got+1)*time.Duration(calls) < shortest {
		t.Errorf("got %s after %d calls", got, calls)
	}
	calls = 0
	if got := timeOf(func() { calls++; time.Sleep(2 * shortest) }); calls != 1 || got < shortest {
		t.Errorf("got %s after %d calls of a slow function", got, calls)
	}
}

func TestMedian(t *testing.T) {
	times := []time.Duration{5, 1, 4, 2, 3}
	if got := median(times); got != 3 || times[0] != 5 {
		t.Errorf("got %d from %d", got, times)
	}
}
