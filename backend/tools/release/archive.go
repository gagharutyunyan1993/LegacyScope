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
	"maps"
	"path/filepath"
	"slices"
	"time"
)

// file is a file in an archive.
type file struct {
	name       string
	data       []byte
	executable bool
}

func (f file) mode() fs.FileMode {
	if f.executable {
		return 0o755
	}
	return 0o644
}

// timestamp is the time of all files in the archives. It is the first one that
// a ZIP file can contain; the real times would make every build different.
var timestamp = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

// archiveName returns the name of the archive for a platform.
func (r release) archiveName(p platform) string {
	extension := ".tar.gz"
	if p.os == "windows" {
		extension = ".zip"
	}
	return fmt.Sprintf("legacyscope_%s_%s_%s%s", r.version, p.os, p.arch, extension)
}

// pack writes an archive in the usual format of the platform. It contains
// nothing that depends on the computer: no owners, no times and no paths.
func (p platform) pack(w io.Writer, files []file) error {
	if p.os == "windows" {
		return writeZip(w, files)
	}
	return writeTar(w, files)
}

func writeZip(w io.Writer, files []file) error {
	archive := zip.NewWriter(w)
	for _, f := range files {
		header := &zip.FileHeader{Name: f.name, Method: zip.Deflate, Modified: timestamp}
		header.SetMode(f.mode())
		content, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		if _, err := content.Write(f.data); err != nil {
			return err
		}
	}
	return archive.Close()
}

func writeTar(w io.Writer, files []file) error {
	compressed, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	archive := tar.NewWriter(compressed)
	for _, f := range files {
		header := &tar.Header{
			Typeflag: tar.TypeReg, Name: f.name, Size: int64(len(f.data)), Mode: int64(f.mode()), ModTime: timestamp, Format: tar.FormatUSTAR,
		}
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		if _, err := archive.Write(f.data); err != nil {
			return err
		}
	}
	return errors.Join(archive.Close(), compressed.Close())
}

type checksum [sha256.Size]byte

// bundle contains the SHA-256 of files of a release by their names.
type bundle map[string]checksum

// checksums returns the content of checksums.txt, sorted by name.
func (b bundle) checksums() []byte {
	var list bytes.Buffer
	for _, name := range slices.Sorted(maps.Keys(b)) {
		if name != checksumsFile {
			fmt.Fprintf(&list, "%x  %s\n", b[name], name)
		}
	}
	return list.Bytes()
}

// write creates a file and returns the SHA-256 of its content.
func (r release) write(path string, content func(io.Writer) error) (sum checksum, err error) {
	name := filepath.Base(path)
	out, err := r.create(path)
	if err != nil {
		return sum, fmt.Errorf("%s: %w", name, err)
	}
	hash := sha256.New()
	if err := errors.Join(content(io.MultiWriter(out, hash)), out.Close()); err != nil {
		return sum, fmt.Errorf("%s: %w", name, err)
	}
	return checksum(hash.Sum(nil)), nil
}
