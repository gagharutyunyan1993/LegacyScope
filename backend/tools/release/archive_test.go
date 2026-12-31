package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// entry is a file in an archive, exactly as the archive describes it.
type entry struct {
	name string
	mode fs.FileMode
	data string
}

var wantTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// readArchive returns all entries of an archive in their order, also repeated
// ones. The error names every entry that is no regular file, and everything
// that depends on the computer.
func readArchive(name, text string) (entries []entry, err error) {
	var problems []error
	complain := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: %s", name, fmt.Sprintf(format, args...)))
	}
	if strings.HasSuffix(name, ".zip") {
		archive, err := zip.NewReader(strings.NewReader(text), int64(len(text)))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, f := range archive.File {
			const unix, regular = 3, 0o100000
			if !f.Modified.Equal(wantTime) || f.CreatorVersion>>8 != unix || f.Method != zip.Deflate || f.Comment != "" {
				complain("the entry %s has the header %+v", f.Name, f.FileHeader)
			}
			// Nothing but the type and the permissions is allowed, not even DOS attributes.
			if f.ExternalAttrs != (regular|uint32(f.Mode().Perm()))<<16 {
				complain("the entry %s is no regular file, or has the attributes %#o", f.Name, f.ExternalAttrs>>16)
			}
			content, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			data, err := io.ReadAll(content) // also compares the CRC-32
			if err := errors.Join(err, content.Close()); err != nil {
				return nil, fmt.Errorf("%s: %s: %w", name, f.Name, err)
			}
			entries = append(entries, entry{f.Name, f.Mode(), string(data)})
		}
		return entries, errors.Join(problems...)
	}

	compressed, err := gzip.NewReader(strings.NewReader(text))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if h := compressed.Header; !h.ModTime.IsZero() || h.Name != "" || h.Comment != "" || h.Extra != nil || h.OS != 255 {
		complain("it has the header %+v", h)
	}
	data, err := io.ReadAll(compressed)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if !bytes.HasSuffix(data, make([]byte, 1024)) {
		complain("the two empty blocks at the end are missing")
	}
	archive := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := archive.Next()
		if err == io.EOF {
			return entries, errors.Join(problems...)
		} else if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if !h.ModTime.Equal(wantTime) || h.Uid != 0 || h.Gid != 0 || h.Uname != "" || h.Gname != "" || h.Format != tar.FormatUSTAR || h.PAXRecords != nil {
			complain("the entry %s has the header %+v", h.Name, *h)
		}
		mode := h.FileInfo().Mode()
		if h.Typeflag != tar.TypeReg || h.Linkname != "" || h.Mode != int64(mode.Perm()) {
			complain("the entry %s is no regular file, or has the attributes %#o", h.Name, h.Mode)
		}
		data, err := io.ReadAll(archive)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", name, h.Name, err)
		}
		entries = append(entries, entry{h.Name, mode, string(data)})
	}
}

// checkArchive makes sure that an archive contains exactly the program and the
// documents: each of them once, in this order, with these permissions and the
// complete text. Only the content of the program is not known.
func checkArchive(p platform, name, text string, documents []entry) ([]entry, error) {
	entries, err := readArchive(name, text)
	problems := []error{err}
	want := append([]entry{{p.program(), 0o755, ""}}, documents...)
	list := func(entries []entry) (list []string) {
		for _, e := range entries {
			list = append(list, e.name+" "+e.mode.String())
		}
		return list
	}
	if got, want := list(entries), list(want); !slices.Equal(got, want) {
		problems = append(problems, fmt.Errorf("%s: got the entries %q instead of %q", name, got, want))
	} else {
		if entries[0].data == "" {
			problems = append(problems, fmt.Errorf("%s: %s is empty", name, entries[0].name))
		}
		for i, e := range entries[1:] {
			if e.data != documents[i].data {
				problems = append(problems, fmt.Errorf("%s: %s has another text", name, e.name))
			}
		}
	}
	return entries, errors.Join(problems...)
}

// checkFiles checks all files of a release without starting a program: their
// names, the checksums and the archives. It returns the entries by platform.
func checkFiles(files map[string]string, version string, documents []entry) (map[platform][]entry, error) {
	r := release{version: version}
	want := r.fileNames()
	slices.Sort(want)
	if got := names(files); !slices.Equal(got, want) {
		return nil, fmt.Errorf("got the files %q instead of %q", got, want)
	}
	var problems []error
	if want := checksumsOf(files); files[checksumsFile] != want {
		problems = append(problems, fmt.Errorf("got the checksums\n%sinstead of\n%s", files[checksumsFile], want))
	}
	archives := map[platform][]entry{}
	for _, p := range platforms {
		name := r.archiveName(p)
		entries, err := checkArchive(p, name, files[name], documents)
		archives[p] = entries
		problems = append(problems, err)
	}
	return archives, errors.Join(problems...)
}

// checksumsOf returns the checksums.txt that belongs to the archives.
func checksumsOf(files map[string]string) string {
	var list strings.Builder
	for _, name := range names(files) {
		if name != "checksums.txt" {
			fmt.Fprintf(&list, "%x  %s\n", sha256.Sum256([]byte(files[name])), name)
		}
	}
	return list.String()
}

// goLicense returns the license of Go from a copy in this repository, so that
// finished archives can be checked on a computer without Go.
func goLicense(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join("testdata", "go-license.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// wantDocuments returns the documents that the archives of a version must
// contain. They come from the repository and not from the tool.
func wantDocuments(t *testing.T, version string) []entry {
	t.Helper()
	notice, err := os.ReadFile(filepath.Join("..", "..", "..", "NOTICE"))
	if err != nil {
		t.Fatal(err)
	}
	license, err := os.ReadFile(filepath.Join("..", "..", "..", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	guide, err := os.ReadFile(filepath.Join("archive", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	source := "The source code of this version is available at <https://github.com/gagharutyunyan1993/LegacyScope/tree/v" + version + ">."
	if strings.HasSuffix(version, "-dev") {
		source = "This is a development build and not a release. To obtain the corresponding source code, contact the person or organization that provided this build. " +
			"The project repository is <https://github.com/gagharutyunyan1993/LegacyScope>."
	}
	return []entry{
		{"LICENSE", 0o644, string(notice) + "\n" + string(license)},
		{"LICENSE-Go", 0o644, goLicense(t)},
		{"README.md", 0o644, strings.NewReplacer("{{version}}", version, "{{source}}", source).Replace(string(guide))},
	}
}
