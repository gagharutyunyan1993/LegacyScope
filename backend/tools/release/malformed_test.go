package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// pack writes an archive as the tool does, but accepts every entry: repeated
// names, other permissions and links, whose target is the data.
func pack(t *testing.T, name string, entries []entry) string {
	t.Helper()
	var out bytes.Buffer
	var problems []error
	if strings.HasSuffix(name, ".zip") {
		archive := zip.NewWriter(&out)
		for _, e := range entries {
			header := &zip.FileHeader{Name: e.name, Method: zip.Deflate, Modified: wantTime}
			header.SetMode(e.mode)
			content, err := archive.CreateHeader(header)
			if err != nil {
				t.Fatal(err)
			}
			_, err = content.Write([]byte(e.data))
			problems = append(problems, err)
		}
		problems = append(problems, archive.Close())
	} else {
		compressed, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
		if err != nil {
			t.Fatal(err)
		}
		archive := tar.NewWriter(compressed)
		for _, e := range entries {
			header := &tar.Header{Typeflag: tar.TypeReg, Name: e.name, Size: int64(len(e.data)), Mode: int64(e.mode.Perm()), ModTime: wantTime, Format: tar.FormatUSTAR}
			if e.mode&fs.ModeSymlink != 0 {
				header.Typeflag, header.Linkname, header.Size, e.data = tar.TypeSymlink, e.data, 0, ""
			}
			problems = append(problems, archive.WriteHeader(header))
			_, err := archive.Write([]byte(e.data))
			problems = append(problems, err)
		}
		problems = append(problems, archive.Close(), compressed.Close())
	}
	if err := errors.Join(problems...); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// Every damaged archive is rejected, although checksums.txt matches it, and
// although only one of the six archives is damaged.
func TestMalformedArchives(t *testing.T) {
	const program, license, goLicense, guide = 0, 1, 2, 3 // places of the entries
	documents := []entry{{"LICENSE", 0o644, "the notice\n\nthe license\n"}, {"LICENSE-Go", 0o644, "the license of Go\n"}, {"README.md", 0o644, "# LegacyScope 0.1.0\n"}}
	r, _ := newRelease(t)
	if err := r.run(t.Context()); err != nil {
		t.Fatal(err)
	}
	files := readTree(t, filepath.Join(r.root, "dist"))
	if _, err := checkFiles(files, "0.1.0", documents); err != nil {
		t.Fatalf("the correct release is rejected: %v", err)
	}

	remove := func(i int) func([]entry) []entry {
		return func(entries []entry) []entry { return slices.Delete(entries, i, i+1) }
	}
	repeat := func(i int) func([]entry) []entry {
		return func(entries []entry) []entry { return append(entries, entries[i]) }
	}
	text := func(i int, data string) func([]entry) []entry {
		return func(entries []entry) []entry { entries[i].data = data; return entries }
	}
	mode := func(i int, mode fs.FileMode) func([]entry) []entry {
		return func(entries []entry) []entry { entries[i].mode = mode; return entries }
	}
	const list = "got the entries"
	for name, tt := range map[string]struct {
		change func([]entry) []entry
		want   string // in the error
	}{
		"no LICENSE":               {remove(license), list},
		"no LICENSE-Go":            {remove(goLicense), list},
		"empty LICENSE":            {text(license, ""), "LICENSE has another text"},
		"empty LICENSE-Go":         {text(goLicense, ""), "LICENSE-Go has another text"},
		"no notice":                {text(license, "the license\n"), "LICENSE has another text"},
		"repeated notice":          {text(license, "the notice\n\nthe notice\n\nthe license\n"), "LICENSE has another text"},
		"notice at the end":        {text(license, "the license\n\nthe notice\n"), "LICENSE has another text"},
		"part of the MPL":          {text(license, "the notice\n\nthe\n"), "LICENSE has another text"},
		"one byte of LICENSE":      {text(license, "the notice\n\nthe licence\n"), "LICENSE has another text"},
		"one byte of LICENSE-Go":   {text(goLicense, "the licence of Go\n"), "LICENSE-Go has another text"},
		"licenses are exchanged":   {func(e []entry) []entry { e[1].data, e[2].data = e[2].data, e[1].data; return e }, "LICENSE has another text"},
		"repeated LICENSE":         {repeat(license), list},
		"repeated LICENSE-Go":      {repeat(goLicense), list},
		"repeated program":         {repeat(program), list},
		"additional file":          {func(e []entry) []entry { return append(e, entry{"NOTICE", 0o644, "the notice\n"}) }, list},
		"document for all writers": {mode(license, 0o666), list},
		"document for one reader":  {mode(goLicense, 0o600), list},
		"program for all writers":  {mode(program, 0o777), list},
		"other order":              {func(e []entry) []entry { e[1], e[2] = e[2], e[1]; return e }, list},
		"link as document":         {func(e []entry) []entry { e[1] = entry{"LICENSE", 0o777 | fs.ModeSymlink, "README.md"}; return e }, "LICENSE is no regular file"},

		"README of another version": {text(guide, "# LegacyScope 0.0.9\n"), "README.md has another text"},
		"empty program":             {text(program, ""), "is empty"},
	} {
		for _, archive := range []string{"legacyscope_0.1.0_windows_arm64.zip", "legacyscope_0.1.0_linux_arm64.tar.gz"} {
			t.Run(name+" "+filepath.Ext(archive), func(t *testing.T) {
				entries, err := readArchive(archive, files[archive])
				if err != nil {
					t.Fatal(err)
				}
				if pack(t, archive, entries) != files[archive] {
					t.Fatal("the archive is different without any damage")
				}
				damaged := maps.Clone(files)
				damaged[archive] = pack(t, archive, tt.change(entries))
				damaged["checksums.txt"] = checksumsOf(damaged)
				if damaged["checksums.txt"] == files["checksums.txt"] {
					t.Fatal("nothing was damaged")
				}
				_, err = checkFiles(damaged, "0.1.0", documents)
				if err == nil || !strings.Contains(err.Error(), archive+": ") || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "checksums") {
					t.Errorf("got %v", err)
				}
			})
		}
	}
}
