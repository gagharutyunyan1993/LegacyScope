package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// checkAny checks any result: valid texts survive, others are an error.
func checkAny(t *testing.T, result model.AnalysisResult) {
	t.Helper()
	before := deepCopy(result, true)
	if isValid(reflect.ValueOf(result)) {
		if got := check(t, result); !json.Valid([]byte(got)) || write(t, normalized(result)) != got {
			t.Fatalf("not valid or not deterministic:\n%s", got)
		}
	} else if err := Write(io.Discard, &result); err == nil {
		t.Fatalf("invalid UTF-8 was accepted: %+v", result)
	}
	if !reflect.DeepEqual(result, before) {
		t.Fatal("the result was changed")
	}
}

func FuzzReportStrings(f *testing.F) {
	for _, s := range []string{"", "text", "\u2028", `\u2028`, `\\u2028`, "\\\u2028", "\\\\\u2029\\u2029", "\x00\b\t\n\f\r\x1b\"\\", "</script>&", "Հայաստան 日本語 😀", "\ufffd", "\xff", "a\xe2\x80", "\xed\xa0\x80", "\\ud800"} {
		f.Add(s, uint8(3))
	}
	f.Fuzz(func(t *testing.T, s string, backslashes uint8) {
		escaped := strings.Repeat(`\`, int(backslashes))
		for _, text := range []string{s, escaped + s, s + escaped, escaped + "\u2028" + s, escaped + "u2029" + s} {
			checkAny(t, nameOf(text))
		}
		checkAny(t, complete(func() string { return s }))
	})
}

// pieces are the texts of random results.
var pieces = []string{"", "a", "dep:1", `\`, `"`, "\u2028", `\u2028`, "u2029", "\u2029", "\n", "\x00", "<&>", "Ж", "😀", "\ufffd", "\xff", "\xe2\x80"}

// randomResult makes a result out of the bytes: nil, empty and long lists,
// missing values and all kinds of texts, on request only valid ones.
func randomResult(data []byte, valid bool) model.AnalysisResult {
	next := func(n int) int {
		if len(data) == 0 {
			return 0
		}
		b := data[0]
		data = data[1:]
		return int(b) % n
	}
	var result model.AnalysisResult
	fill(reflect.ValueOf(&result).Elem(),
		func() int { return next(5) - 1 },
		func() bool { return next(3) > 0 },
		func() string {
			var s strings.Builder
			for range next(4) {
				// Invalid pieces are rare, so that most results can be written.
				if piece := next(256); piece < 4 && !valid {
					s.WriteString(pieces[len(pieces)-1-piece%2])
				} else {
					s.WriteString(pieces[piece%(len(pieces)-2)])
				}
			}
			return s.String()
		})
	return result
}

func addResults(f *testing.F, add func(data []byte)) {
	add(nil)
	add([]byte("legacy"))
	for _, step := range []int{1, 7, 58, 101} {
		data := make([]byte, 600)
		for i := range data {
			data[i] = byte(i*step + i/7)
		}
		add(data)
	}
}

func FuzzReportRoundTrip(f *testing.F) {
	addResults(f, func(data []byte) { f.Add(data) })
	f.Fuzz(func(t *testing.T, data []byte) { checkAny(t, randomResult(data, false)) })
}

func FuzzReportWriter(f *testing.F) {
	addResults(f, func(data []byte) {
		for mode := range uint8(16) {
			f.Add(data, uint32(len(data)*20), mode)
		}
	})
	f.Add([]byte{}, uint32(math.MaxUint32), uint8(0)) // does not fit into an int of 32 bits
	counts := []func(int) int{honest, nothing, tooMuch, negative}
	f.Fuzz(func(t *testing.T, data []byte, limit uint32, mode uint8) {
		result := randomResult(data, true)
		if mode&8 > 0 { // larger than the buffer
			result.Impact = &model.ImpactResult{Target: strings.Repeat("x", bufferSize), Items: make([]model.ImpactItem, 1000)}
		}
		want := referenceReport(result)
		w := &faultyWriter{limit: int(uint64(limit) % uint64(len(want)+10)), count: counts[mode%4], err: errDiskFull}
		wantErr := errDiskFull
		if mode&4 > 0 {
			w.err, wantErr = nil, io.ErrShortWrite
		}
		err := Write(w, &result)
		if w.limit >= len(want) {
			if err != nil || w.accepted.String() != want {
				t.Fatalf("got %v and %d of %d bytes", err, w.accepted.Len(), len(want))
			}
		} else if !errors.Is(err, wantErr) || w.failures != 1 || !bytes.HasPrefix([]byte(want), w.accepted.Bytes()) {
			t.Fatalf("got %v, want %v; %d failures", err, wantErr, w.failures)
		}
		if w.closed {
			t.Fatal("the writer was closed")
		}
	})
}
