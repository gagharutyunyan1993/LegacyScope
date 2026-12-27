package impact

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

const targets = `
	program:A procedure:A.P procedure:A.Q
	procedure:y variable:A.V
	file:c procedure:@c:R
	table:T column:T.C column:T.D
	table:S.T table:S%2ET table:EMPTY column:EMPTY.C
	1 program:A -> table:T
	2 program:A -> table:S.T *
	3 program:A -> table:S%2ET *
	4 program:A -> column:EMPTY.C`

func TestStart(t *testing.T) {
	in := input(targets)
	in.Programs = append(in.Programs, model.Program{ID: "program:X", External: true})
	in.Files = append(in.Files,
		model.SourceFile{ID: "file:failed", Path: "failed", Role: new(model.SourceRoleCopybook), Status: model.SourceStatusFailed},
		model.SourceFile{ID: "file:skipped", Path: "skipped", Role: new(model.SourceRoleCopybook), Status: model.SourceStatusSkipped})
	g := build(t, in)
	for target, want := range map[string]start{
		"program:A":        {entities: []string{"program:A", "procedure:A.P", "procedure:A.Q"}},
		"program:X":        {entities: []string{"program:X"}},
		"procedure:A.P":    {entities: []string{"procedure:A.P"}, owner: "program:A"},
		"procedure:@c:R":   {entities: []string{"procedure:@c:R"}, owner: "file:c"},
		"procedure:y":      {entities: []string{"procedure:y"}},
		"file:c":           {entities: []string{"file:c", "procedure:@c:R"}},
		"file:failed":      {entities: []string{"file:failed"}},
		"file:skipped":     {entities: []string{"file:skipped"}},
		"table:T":          {entities: []string{"table:T", "column:T.C", "column:T.D"}},
		"table:EMPTY":      {entities: []string{"table:EMPTY", "column:EMPTY.C"}},
		"column:T.C":       {entities: []string{"column:T.C"}, table: "table:T"},
		"column:EMPTY.C":   {entities: []string{"column:EMPTY.C"}, table: "table:EMPTY"},
		"column:S.T.NEW":   {entities: []string{"column:S.T.NEW"}, table: "table:S.T"},
		"column:S%2ET.NEW": {entities: []string{"column:S%2ET.NEW"}, table: "table:S%2ET"},
	} {
		got, err := startOf(g, target)
		if err != nil || !slices.Equal(got.entities, want.entities) || got.owner != want.owner || got.table != want.table {
			t.Errorf("%s: got %+v and error %v, want %+v", target, got, err, want)
		}
	}
}

func TestInvalidTargets(t *testing.T) {
	in := input(targets)
	in.Files = append(in.Files, model.SourceFile{ID: "file:none", Path: "none", Status: model.SourceStatusFailed})
	g := build(t, in)
	for target, reason := range map[string]string{
		"":                "empty",
		"program:NONE":    "does not exist",
		"PROGRAM:A":       "does not exist",
		"A":               "does not exist",
		"dep:1":           "does not exist",
		"table:NONE":      "does not exist",
		"variable:A.V":    "variables",
		"file:A.rpgle":    "source of a program",
		"file:none":       "role",
		"column:T.NEW":    "all columns", // the table is used, but every column is named
		"column:EMPTY.X":  "all columns",
		"column:NONE.X":   "neither does its table",
		"column:A.X":      "neither does its table",
		"column:s.t.NEW":  "neither does its table", // the case matters
		"column:S%2et.X":  "not a column",           // not the canonical form
		"column:S.T.":     "not a column",
		"column:T":        "not a column",
		"column:S.T.\xff": "not a column", // not valid UTF-8
	} {
		got, err := startOf(g, target)
		if err == nil || got.entities != nil || !strings.Contains(err.Error(), reason) || !strings.Contains(err.Error(), strconv.Quote(target)) {
			t.Errorf("%q: got %+v and error %v, want the reason %q", target, got, err, reason)
		}
	}
}
