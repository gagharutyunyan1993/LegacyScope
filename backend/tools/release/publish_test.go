package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeBundle creates a correct release with the given text in its archives.
func writeBundle(t *testing.T, dist, text string) {
	t.Helper()
	checksums := ""
	for _, name := range wantNames {
		write(t, filepath.Join(dist, name), text+" "+name)
		checksums += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(text+" "+name)), name)
	}
	write(t, filepath.Join(dist, "checksums.txt"), checksums)
}

// edit replaces a part of a file.
func edit(t *testing.T, path, old, new string) {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(text), old) {
		t.Fatalf("%s does not contain %q: %v", path, old, err)
	}
	write(t, path, strings.Replace(string(text), old, new, 1))
}

// Only a missing or empty directory and a complete, unchanged release of the
// same version are replaced. Everything else stays as it is, byte for byte.
func TestExistingFiles(t *testing.T) {
	const archive = "legacyscope_0.1.0_linux_amd64.tar.gz"
	const other = "legacyscope_0.1.0_windows_amd64.zip"
	var subtest *testing.T // the one that is running
	line := func(text, name string) string {
		return fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte(text+" "+name)), name)
	}
	bundle := func(change func(dist string)) func(string) {
		return func(dist string) {
			writeBundle(t, dist, "previous")
			if change != nil {
				change(dist)
			}
		}
	}
	remove := func(name string) func(string) {
		return func(dist string) {
			if err := os.Remove(filepath.Join(dist, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	add := func(name, text string) func(string) {
		return func(dist string) { write(t, filepath.Join(dist, name), text) }
	}
	checksums := func(old, new string) func(string) {
		return bundle(func(dist string) { edit(t, filepath.Join(dist, "checksums.txt"), old, new) })
	}
	link := func(name string) func(string) {
		return bundle(func(dist string) {
			outside := filepath.Join(filepath.Dir(dist), "outside")
			if err := errors.Join(os.Rename(filepath.Join(dist, name), outside), os.Symlink(outside, filepath.Join(dist, name))); err != nil {
				subtest.Skip(err)
			}
		})
	}
	const changed = "changed while the release was built"

	for name, tt := range map[string]struct {
		before func(dist string)
		during func(dist string) // while the last program is built
		want   string            // in the error; empty if the files are replaced
	}{
		"missing":         {nil, nil, ""},
		"empty":           {func(dist string) { os.MkdirAll(dist, 0o777) }, nil, ""},
		"correct release": {bundle(nil), nil, ""},

		"only checksums":        {add("checksums.txt", "my own text"), nil, "is missing"},
		"only an archive":       {add(archive, "mine"), nil, "is missing"},
		"archive is missing":    {bundle(remove(archive)), nil, `"` + archive + `" is missing`},
		"checksums are missing": {bundle(remove("checksums.txt")), nil, `"checksums.txt" is missing`},
		"archive is damaged":    {bundle(add(archive, "previous "+archive+"!")), nil, "checksums.txt does not match"},
		"archive is empty":      {bundle(add(archive, "")), nil, "checksums.txt does not match"},

		"checksum is damaged":         {checksums(line("previous", archive)[:8], "00000000"), nil, "checksums.txt does not match"},
		"checksum is too short":       {checksums(line("previous", archive)[:8], ""), nil, "checksums.txt does not match"},
		"checksum is no number":       {checksums(line("previous", archive)[:8], "zzzzzzzz"), nil, "checksums.txt does not match"},
		"checksums are empty":         {bundle(add("checksums.txt", "")), nil, "checksums.txt does not match"},
		"repeated line":               {checksums(line("previous", archive), line("previous", archive)+line("previous", archive)), nil, "checksums.txt does not match"},
		"line is replaced by another": {checksums(line("previous", archive), line("previous", other)), nil, "checksums.txt does not match"},
		"line is missing":             {checksums(line("previous", archive), ""), nil, "checksums.txt does not match"},
		"unknown name":                {checksums(archive, "notes.txt"), nil, "checksums.txt does not match"},
		"path as a name":              {checksums(archive, "../LICENSE"), nil, "checksums.txt does not match"},
		"additional text":             {checksums(line("previous", other), line("previous", other)+"my own text\n"), nil, "checksums.txt does not match"},

		"other version": {func(dist string) {
			writeBundle(t, dist, "previous")
			for _, name := range wantNames {
				if err := os.Rename(filepath.Join(dist, name), filepath.Join(dist, strings.Replace(name, "0.1.0", "0.0.9", 1))); err != nil {
					t.Fatal(err)
				}
			}
		}, nil, "0.0.9"},
		"additional archive":   {bundle(add("legacyscope_0.0.9_linux_amd64.tar.gz", "old")), nil, `"legacyscope_0.0.9_linux_amd64.tar.gz"`},
		"additional file":      {bundle(add("notes.txt", "mine")), nil, `"notes.txt"`},
		"additional directory": {bundle(add("old/notes.txt", "mine")), nil, `"old"`},
		"directory as archive": {bundle(func(dist string) { remove(archive)(dist); add(archive+"/notes.txt", "mine")(dist) }), nil, `"` + archive + `"`},
		"link as archive":      {link(archive), nil, `"` + archive + `"`},
		"link as checksums":    {link("checksums.txt"), nil, `"checksums.txt"`},

		"archive changes":                {bundle(nil), add(archive, "mine"), "checksums.txt does not match"},
		"checksums change":               {bundle(nil), add("checksums.txt", "mine"), "checksums.txt does not match"},
		"another correct release":        {bundle(nil), func(dist string) { writeBundle(t, dist, "other") }, changed},
		"release appears":                {nil, func(dist string) { writeBundle(t, dist, "other") }, changed},
		"release appears in a directory": {func(dist string) { os.MkdirAll(dist, 0o777) }, func(dist string) { writeBundle(t, dist, "other") }, changed},
		"file appears":                   {nil, add("checksums.txt", "mine"), "is missing"},
		"release disappears": {bundle(nil), func(dist string) {
			for _, name := range append([]string{"checksums.txt"}, wantNames...) {
				remove(name)(dist)
			}
		}, changed},
	} {
		t.Run(name, func(t *testing.T) {
			subtest = t
			r, output := newRelease(t)
			dist := filepath.Join(r.root, "dist")
			if tt.before != nil {
				tt.before(dist)
			}
			compiled, compile := 0, r.compile
			r.compile = func(ctx context.Context, p platform, path string) error {
				if compiled++; compiled == len(platforms) && tt.during != nil {
					tt.during(dist)
				}
				return compile(ctx, p, path)
			}
			before := readTree(t, r.root)
			rename := r.rename
			r.rename = func(from, to string) error {
				if tt.want != "" {
					t.Errorf("%s was moved", from) // the change was visible before
				}
				return rename(from, to)
			}
			err := r.run(t.Context())
			if tt.want == "" {
				if files := readTree(t, dist); err != nil || len(files) != 7 || strings.Contains(files["checksums.txt"], line("previous", archive)) || strings.Contains(output.String(), "warning") {
					t.Errorf("got %v and %q", err, names(files))
				}
				checkNothingLeft(t, r)
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) || !strings.Contains(err.Error(), dist) || (tt.during != nil) != strings.Contains(err.Error(), changed) {
				t.Errorf("got the error %v", err)
			}
			if tt.during != nil { // the expected files are the ones after the change
				expected := filepath.Join(filepath.Dir(r.root), "expected", "dist")
				if tt.before != nil {
					tt.before(expected)
				}
				tt.during(expected)
				before = map[string]string{"dist/": "", "LICENSE": before["LICENSE"], "NOTICE": before["NOTICE"]}
				for name, text := range readTree(t, r.root) {
					if strings.HasPrefix(name, "backend/") {
						before[name] = text
					}
				}
				for name, text := range readTree(t, expected) {
					before["dist/"+name] = text
				}
			} else if compiled != 0 {
				t.Errorf("%d programs were built in vain", compiled)
			}
			if after := readTree(t, r.root); !equal(before, after) {
				t.Errorf("the files were changed: %q, %q", names(before), names(after))
			}
			checkNothingLeft(t, r)
		})
	}
}

func TestRepeatedRelease(t *testing.T) {
	r, output := newRelease(t)
	for range 3 {
		if err := r.run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if files := readTree(t, filepath.Join(r.root, "dist")); len(files) != 7 || strings.Contains(output.String(), "warning") {
		t.Errorf("got %q\n%s", names(files), output)
	}
	checkNothingLeft(t, r)
}

// Something can still change after the last check of dist. The files are
// compared again after they were moved away, and return.
func TestChangeAtTheLastMoment(t *testing.T) {
	for name, change := range map[string]func(dist string){
		"additional file": func(dist string) { write(t, filepath.Join(dist, "notes.txt"), "mine") },
		"changed archive": func(dist string) { write(t, filepath.Join(dist, wantNames[0]), "mine") },
		"other release":   func(dist string) { writeBundle(t, dist, "other") },
	} {
		for _, isThere := range []bool{true, false} {
			r, _ := newRelease(t)
			dist := filepath.Join(r.root, "dist")
			if isThere {
				writeBundle(t, dist, "previous")
			}
			var want map[string]string
			rename := r.rename
			r.rename = func(from, to string) error {
				if from == dist {
					change(dist)
					want = readTree(t, dist)
				}
				return rename(from, to)
			}
			// The files are back, so the message must not name the other directory.
			if err := r.run(t.Context()); err == nil || !strings.HasPrefix(err.Error(), dist+" has changed while the release was built") || strings.Contains(err.Error(), "release-") {
				t.Errorf("%s: got the error %v", name, err)
			}
			if got := readTree(t, dist); !equal(got, want) {
				t.Errorf("%s: got %q", name, names(got))
			}
			checkNothingLeft(t, r)
		}
	}
}

// Previous files that change after the new ones are in place are not deleted.
func TestChangeBeforeDeletion(t *testing.T) {
	r, output := newRelease(t)
	dist := filepath.Join(r.root, "dist")
	writeBundle(t, dist, "previous")
	want := readTree(t, dist)
	want[wantNames[0]] = "mine"
	previous := ""
	rename := r.rename
	r.rename = func(from, to string) error {
		if from == dist {
			previous = to
		} else {
			write(t, filepath.Join(previous, wantNames[0]), "mine")
		}
		return rename(from, to)
	}
	if err := r.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	if files := readTree(t, dist); len(files) != 7 || files[wantNames[0]] == "mine" {
		t.Errorf("got %q", names(files))
	}
	if got := readTree(t, previous); !equal(got, want) || !strings.Contains(output.String(), "warning: the previous files are still in "+previous+": ") {
		t.Errorf("got %q\n%s", names(got), output)
	}
}

// Not even a file that appears after the last comparison is deleted.
func TestRemovePrevious(t *testing.T) {
	r, _ := newRelease(t)
	dir := filepath.Join(r.root, "previous")
	writeBundle(t, dir, "previous")
	files, err := r.inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "notes.txt"), "mine")
	if err := r.removePrevious(dir, files); err == nil {
		t.Error("no error")
	}
	if got := readTree(t, dir); !equal(got, map[string]string{"notes.txt": "mine"}) {
		t.Errorf("got %q", names(got))
	}
}

// If not even the way back works, the message says where the files are.
func TestPreviousFilesCannotReturn(t *testing.T) {
	for _, isChanged := range []bool{false, true} {
		r, _ := newRelease(t)
		dist := filepath.Join(r.root, "dist")
		writeBundle(t, dist, "previous")
		rename := r.rename
		r.rename = func(from, to string) error {
			if to == dist {
				return errBroken
			}
			if isChanged {
				write(t, filepath.Join(dist, "notes.txt"), "mine")
			}
			return rename(from, to)
		}
		want := readTree(t, dist)
		if isChanged {
			want["notes.txt"] = "mine"
		}
		err := r.run(t.Context())
		if err == nil {
			t.Fatal("no error")
		}
		_, place, _ := strings.Cut(err.Error(), "the previous files are in ")
		place, _, _ = strings.Cut(place, ": ")
		if got := readTree(t, place); !equal(got, want) {
			t.Errorf("%v: got %q", err, names(got))
		}
	}
}
