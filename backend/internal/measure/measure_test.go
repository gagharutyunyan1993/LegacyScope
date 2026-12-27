package measure

import "testing"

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
		"in steps":       {allocate(2000, 800), 0},
		"larger objects": {allocate(8192, 800), 1},
		"more objects":   {allocate(16, 6400), 1},
	} {
		r := &recorder{TB: t}
		if MemoryGrowth(r, name, 8, allocate(1024, 100), tt.large); r.errors != tt.wantError {
			t.Errorf("%s: got %d errors", name, r.errors)
		}
	}
}
