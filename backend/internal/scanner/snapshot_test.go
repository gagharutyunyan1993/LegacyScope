package scanner

import (
	"bytes"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"legacyscope/internal/tempdir"
)

// snapshotEntry describes a file or directory of a project.
type snapshotEntry struct {
	Mode    fs.FileMode // type and permissions
	ModTime int64       // files only, see snapshot
	Content []byte      // files only
}

// snapshot describes everything below root. The keys are relative paths.
//
// The modification time of directories is left out: Windows can report an old
// value until the directory is opened, so it can change without any write.
// Adding and removing entries is still noticed, because each has its own key.
func snapshot(t *testing.T, root string) map[string]snapshotEntry {
	t.Helper()
	result := map[string]snapshotEntry{}
	err := filepath.WalkDir(root, func(name string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		path, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		// The information in the directory listing can be outdated too.
		info, err := os.Lstat(name)
		if err != nil {
			return err
		}
		entry := snapshotEntry{Mode: info.Mode()}
		if !info.IsDir() {
			entry.ModTime = info.ModTime().UnixNano()
			if entry.Content, err = os.ReadFile(name); err != nil {
				return err
			}
		}
		result[filepath.ToSlash(path)] = entry
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// snapshotChanges names every changed path and property, sorted by path.
func snapshotChanges(before, after map[string]snapshotEntry) []string {
	paths := maps.Clone(before)
	maps.Copy(paths, after)
	var changes []string
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		old, existed := before[path]
		current, exists := after[path]
		if !existed {
			changes = append(changes, path+": created")
			continue
		}
		if !exists {
			changes = append(changes, path+": removed")
			continue
		}
		if old.Mode != current.Mode {
			changes = append(changes, path+": mode")
		}
		if old.ModTime != current.ModTime {
			changes = append(changes, path+": modification time")
		}
		if !bytes.Equal(old.Content, current.Content) {
			changes = append(changes, path+": content")
		}
	}
	return changes
}

func TestSnapshotChanges(t *testing.T) {
	past := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	tests := []struct {
		name   string
		change func(root *os.Root) error
		want   []string
	}{
		{"nothing", func(*os.Root) error { return nil }, nil},
		{"time of a directory", func(r *os.Root) error { return r.Chtimes("src", past, past) }, nil},
		{"time of the root", func(r *os.Root) error { return r.Chtimes(".", past, past) }, nil},
		{
			"content of a file, with the same size and time",
			func(r *os.Root) error {
				info, err := r.Stat("src/ORDER.rpgle")
				if err != nil {
					return err
				}
				if err := r.WriteFile("src/ORDER.rpgle", []byte("bbb"), 0o666); err != nil {
					return err
				}
				return r.Chtimes("src/ORDER.rpgle", info.ModTime(), info.ModTime())
			},
			[]string{"src/ORDER.rpgle: content"},
		},
		{"time of a file", func(r *os.Root) error { return r.Chtimes("src/ORDER.rpgle", past, past) }, []string{"src/ORDER.rpgle: modification time"}},
		{"permissions of a file", func(r *os.Root) error { return r.Chmod("src/ORDER.rpgle", 0o444) }, []string{"src/ORDER.rpgle: mode"}},
		{"new file", func(r *os.Root) error { return r.WriteFile("src/NEW.rpgle", nil, 0o666) }, []string{"src/NEW.rpgle: created"}},
		{"removed file", func(r *os.Root) error { return r.Remove("src/ORDER.rpgle") }, []string{"src/ORDER.rpgle: removed"}},
		{"new empty directory", func(r *os.Root) error { return r.Mkdir("src/new", 0o777) }, []string{"src/new: created"}},
		{"removed empty directory", func(r *os.Root) error { return r.Remove("empty") }, []string{"empty: removed"}},
		{
			"several changes",
			func(r *os.Root) error {
				if err := r.Rename("src/ORDER.rpgle", "ORDER.rpgle"); err != nil {
					return err
				}
				return r.Remove("empty")
			},
			[]string{"ORDER.rpgle: created", "empty: removed", "src/ORDER.rpgle: removed"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := tempdir.New(t)
			writeFiles(t, dir, map[string]string{"src/ORDER.rpgle": "aaa", "README.md": "x"})
			if err := os.Mkdir(filepath.Join(dir, "empty"), 0o777); err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, dir)
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			if err := tt.change(root); err != nil {
				t.Fatal(err)
			}
			if got := snapshotChanges(before, snapshot(t, dir)); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
