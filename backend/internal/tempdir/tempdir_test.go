package tempdir

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	var one, two string
	t.Run("directories", func(t *testing.T) {
		one, two = New(t), New(t)
		if err := os.WriteFile(filepath.Join(one, "file"), nil, 0o666); err != nil || one == two {
			t.Errorf("%q, %q: %v", one, two, err)
		}
	})
	for _, dir := range []string{one, two} {
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is still there: %v", dir, err)
		}
	}
}

// recorder is a test whose errors are expected.
type recorder struct {
	testing.TB
	errors []any
}

func (r *recorder) Helper()           {}
func (r *recorder) Error(args ...any) { r.errors = append(r.errors, args...) }
func (r *recorder) Fatal(args ...any) { r.Error(args...); runtime.Goexit() }

func TestNewWithoutPlace(t *testing.T) {
	missing := filepath.Join(New(t), "missing")
	for _, variable := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(variable, missing)
	}
	r := &recorder{TB: t}
	var group sync.WaitGroup
	group.Go(func() { New(r) })
	if group.Wait(); len(r.errors) != 1 {
		t.Errorf("got %v", r.errors)
	}
}

func TestCleanUp(t *testing.T) {
	for name, tt := range map[string]struct {
		failures int
		patience time.Duration
		errors   int
		calls    int
	}{
		"success":            {0, time.Hour, 0, 1},
		"success after some": {3, time.Hour, 0, 4},
		"no patience":        {3, 0, 1, 1},
	} {
		calls := 0
		r := &recorder{TB: t}
		cleanUp(r, func() error {
			calls++
			if calls <= tt.failures {
				return errors.New("not empty")
			}
			return nil
		}, tt.patience)
		if len(r.errors) != tt.errors || calls != tt.calls {
			t.Errorf("%s: got %v after %d calls", name, r.errors, calls)
		}
	}
}
