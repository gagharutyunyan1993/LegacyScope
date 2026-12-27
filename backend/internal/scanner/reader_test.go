package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"legacyscope/internal/model"
	"legacyscope/internal/tempdir"
)

func checkReadError(t *testing.T, err error, code model.DiagnosticCode) {
	t.Helper()
	var readError *ReadError
	if !errors.As(err, &readError) {
		t.Errorf("got error %v, want a ReadError", err)
	} else if readError.Code != code {
		t.Errorf("got %s (%v), want %s", readError.Code, err, code)
	}
}

func checkUnreadable(t *testing.T, s *Scanner, path string) {
	t.Helper()
	data, err := s.Read(path)
	checkReadError(t, err, model.DiagnosticUnreadableFile)
	if data != (SourceData{Path: path}) {
		t.Errorf("%s: got %+v, want only the path", path, data)
	}
}

func TestRead(t *testing.T) {
	// The hashes were computed with sha256sum.
	tests := []struct{ name, raw, text, sha256 string }{
		{"empty file", "", "", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		{"LF", "a\nb\n", "a\nb\n", "911169ddaaf146aff539f58c26c489af3b892dff0fe283c1c264c65ae5aa59a2"},
		{"CRLF", "a\r\nb\r\n", "a\nb\n", "58055bdcc73787eb88c78d36f0b4939e9c5dc1c3ad17e25cc85a6833cf1a0cab"},
		{"CR", "a\rb\r", "a\nb\n", "95214dcabd7c592744f2ed461262a22b05fc1b2fd6f332bc83d0acf23193f15b"},
		{"mixed line endings", "a\r\nb\rc\nd\n\re\r\r\nf", "a\nb\nc\nd\n\ne\n\nf", "8dee117b1250c4a54d4f521250fa8a9143d3db46b498e57cb6bdc123b6513073"},
		{"byte order mark", "\ufeff**FREE\r\n", "**FREE\n", "6a5cc75a750aeea57c0b4c0a2cbfc3254b4d11c59dca5655bc4f5d566e3d0475"},
		{"only a byte order mark", "\ufeff", "", "f1945cd6c19e56b3c1c78943ef5ec18116907a4ca1efc40a57d48ab1db7adfc5"},
		{"only the first byte order mark is removed", "\ufeff\ufeffa\ufeff", "\ufeffa\ufeff", "846c410bf4527db95a28c93c3221a16d5c965feaf558bc62b702c03bfb8f1c92"},
		{"Unicode", "// Größe, заказ, 注文, 😀\n", "// Größe, заказ, 注文, 😀\n", "d31a8434431dbdcd59128f941df0aaed308c4fa3e354883ef647e0ffafaec9b4"},
		{"other control characters and separators are kept", "a\t\v\f\x1a\x7f\u0085\u2028\u2029b", "a\t\v\f\x1a\x7f\u0085\u2028\u2029b", "fe46cea1caef537bdbac27e2cfd2f9e30a5f15b30a1a8ea47a7a29fd0532255a"},
		{"no line break at the end, trailing spaces", "  a  ", "  a  ", "b8d5c0722246fdae7cd5d8c5069364dd702ea6be1d02ab76abe742d64e4172ed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempdir.New(t)
			writeFiles(t, root, map[string]string{"src/ORDER.rpgle": tt.raw})
			s := open(t, root)
			want := SourceData{Path: "src/ORDER.rpgle", Text: tt.text, SHA256: tt.sha256}
			for range 2 {
				got, err := s.Read("src/ORDER.rpgle")
				if err != nil || got != want {
					t.Errorf("got %+v, %v\nwant %+v", got, err, want)
				}
			}
			raw, err := os.ReadFile(filepath.Join(root, "src", "ORDER.rpgle"))
			if err != nil || string(raw) != tt.raw {
				t.Errorf("the file now contains %q, %v", raw, err)
			}
		})
	}
}

// The hash is known although the text is not.
func TestReadInvalidEncoding(t *testing.T) {
	tests := []struct{ name, raw, sha256 string }{
		{"ISO 8859-1", "// Gr\xf6\xdfe\n", "35c1c6ff1b8e08900ee1e6848750af1c15e105a7152b012ac1b72fa78c7f66d1"},
		{"truncated character", "a\xe2\x82", "e4115755b1fbfccd2501725d68fd7fdf75e1acde4e7f10fad048fa149774e975"},
		{"overlong encoding", "\xc0\xaf", "caf573f0daa6960ecb26f8eddbc4e2059277ad5afc6f72ffd59a0ecead602a22"},
		{"surrogate", "\xed\xa0\x80", "91a681b998555fb475479817b126c94e57e52011fa1842c5d188795a4a05226b"},
		{"NUL byte", "a\x00b\n", "3a100994c4e38751871e6e8eef9adad2b20177fdeaf650daacdcd74f4c9421e3"},
		{"NUL byte at the end", "a\n\x00", "0f9a9eb9a11480d0b5889454a296d6383372c7608dc5663447e19d0452e35b60"},
		{"UTF-16", "\xff\xfea\x00", "ee499f138af4e8a0fb3117115b4536c32a3bef4d0ad15b9922a71eb90d3e7493"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := tempdir.New(t)
			writeFiles(t, root, map[string]string{"ORDER.rpgle": tt.raw})
			got, err := open(t, root).Read("ORDER.rpgle")
			checkReadError(t, err, model.DiagnosticInvalidEncoding)
			if want := (SourceData{Path: "ORDER.rpgle", SHA256: tt.sha256}); got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestReadUnreadableFile(t *testing.T) {
	root := tempdir.New(t)
	writeFiles(t, root, map[string]string{"src/ORDER.rpgle": "x", "GONE.rpgle": "x"})
	s := open(t, root)
	if got := discoverPaths(t, s); len(got) != 2 {
		t.Fatalf("got %q, want 2 files", got)
	}
	if err := os.Remove(filepath.Join(root, "GONE.rpgle")); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{
		"file removed after discovery": "GONE.rpgle",
		"missing directory":            "missing/ORDER.rpgle",
		"directory":                    "src",
		"file used as a directory":     "src/ORDER.rpgle/x",
		"name with a NUL byte":         "a\x00b",
	} {
		t.Run(name, func(t *testing.T) { checkUnreadable(t, s, path) })
	}
}

func TestReadWithoutPermission(t *testing.T) {
	root := tempdir.New(t)
	writeFiles(t, root, map[string]string{"ORDER.rpgle": "x"})
	name := filepath.Join(root, "ORDER.rpgle")
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(name, 0o666) })
	if _, err := os.ReadFile(name); err == nil {
		t.Skip("permissions do not apply to this user or platform")
	}
	checkUnreadable(t, open(t, root), "ORDER.rpgle")
}

func TestReadRejectsInvalidPaths(t *testing.T) {
	parent := tempdir.New(t)
	root := filepath.Join(parent, "project")
	writeFiles(t, parent, map[string]string{
		"SECRET.rpgle":          "secret",
		"project/a/ORDER.rpgle": "x",
		"project/.hidden.rpgle": "x",
		"project/.git/A.rpgle":  "x",
	})
	secret := filepath.Join(parent, "SECRET.rpgle")
	paths := []string{
		"", ".", "..", "../SECRET.rpgle", "a/../../SECRET.rpgle", "a/../a/ORDER.rpgle", "./a/ORDER.rpgle",
		"a//ORDER.rpgle", "a/ORDER.rpgle/", "/a/ORDER.rpgle", "//server/share/ORDER.rpgle",
		secret, filepath.ToSlash(secret), filepath.Join(root, "a", "ORDER.rpgle"),
		".hidden.rpgle", ".git/A.rpgle", ".rpgle", "a/.rpgle", "GR\xd6SSE.rpgle",
	}
	if filepath.Separator == '\\' {
		paths = append(paths, `..\SECRET.rpgle`, `a\ORDER.rpgle`, `a\..\..\SECRET.rpgle`, `\a\ORDER.rpgle`,
			"C:SECRET.rpgle", "C:/SECRET.rpgle", "a/ORDER.rpgle:stream", `\\?\`+secret, `\\server\share\ORDER.rpgle`)
	}
	s := open(t, root)
	for _, path := range paths {
		data, err := s.Read(path)
		if !errors.Is(err, ErrInvalidPath) {
			t.Errorf("%q: got error %v, want ErrInvalidPath", path, err)
		}
		if data != (SourceData{}) {
			t.Errorf("%q: got %+v, want no data", path, data)
		}
	}
}

func TestReadErrorMessage(t *testing.T) {
	cause := errors.New("cause")
	err := error(&ReadError{Path: "src/A.rpgle", Code: model.DiagnosticUnreadableFile, Err: cause})
	if got, want := err.Error(), "cannot read src/A.rpgle: cause"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if !errors.Is(err, cause) {
		t.Error("the cause is lost")
	}
}

func BenchmarkRead(b *testing.B) {
	const line = "dcl-s customerName varchar(50); // Größe\r\n"
	root := tempdir.New(b)
	content := strings.Repeat(line, 1<<20/len(line)+1)
	writeFiles(b, root, map[string]string{"BIG.rpgle": content})
	s := open(b, root)
	b.SetBytes(int64(len(content)))
	for b.Loop() {
		if _, err := s.Read("BIG.rpgle"); err != nil {
			b.Fatal(err)
		}
	}
}
