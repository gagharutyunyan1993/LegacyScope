package graph

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"legacyscope/internal/model"
)

// sameError builds the project in many orders and returns the only error.
func sameError(t *testing.T, in Input) string {
	t.Helper()
	_, first := Build(in)
	random := rand.New(rand.NewPCG(5, 6))
	for range 40 {
		if _, err := Build(shuffled(in, random)); fmt.Sprint(err) != fmt.Sprint(first) {
			t.Fatalf("the order decides between the errors %v and %v", first, err)
		}
	}
	if first == nil {
		t.Fatal("got no error")
	}
	return first.Error()
}

// This is the project of the input 382323b684085d68 of FuzzGraphDeterminism.
// It is kept here as well, because the meaning of such an input depends on the
// functions that turn it into a project.
func TestTwoEmptyIdentifiers(t *testing.T) {
	sameError(t, Input{
		Files: []model.SourceFile{
			{ID: "file:0", Path: "0", Role: new(model.SourceRoleCopybook), Status: model.SourceStatusParsed}, {ID: "file:1", Path: "1", Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusParsed},
		},
		Programs: []model.Program{{FileID: new("file:1")}},
		Procedures: []model.Procedure{
			{ID: "procedure:0", OwnerID: new("file:0")}, {ID: "procedure:1", OwnerID: new("program:0")}, {ID: "procedure:2", OwnerID: new("file:0")}, {ID: "procedure:3", External: true},
		},
		Variables: []model.Variable{{ID: "variable:0", OwnerID: "procedure:1"}, {ID: "variable:1", OwnerID: "file:0"}, {ID: "variable:2", OwnerID: "variable:1"}},
		Tables:    []model.DatabaseTable{{ID: "table:0"}, {ID: "table:1"}},
		Columns:   []model.DatabaseColumn{{TableID: "table:0"}},
	})
}

func TestEmptyIdentifierAtEveryPosition(t *testing.T) {
	errors := map[string]bool{}
	for position := range 12 {
		in := Input{Columns: []model.DatabaseColumn{{TableID: "table:T00"}}}
		for i := range 11 {
			in.Tables = append(in.Tables, model.DatabaseTable{ID: fmt.Sprintf("table:T%02d", i)})
		}
		in.Tables = slices.Insert(in.Tables, position, model.DatabaseTable{})
		_, err := Build(in)
		errors[fmt.Sprint(err)] = true
	}
	if len(errors) != 1 {
		t.Errorf("the position decides between %v", errors)
	}
}

// Every combination of kinds gets the same identifier, which is empty or not.
func TestSameIdentifierForSeveralKinds(t *testing.T) {
	for _, id := range []string{"", "same"} {
		for kinds := 1; kinds < 1<<6; kinds++ {
			if id != "" && kinds&(kinds-1) == 0 {
				continue // only one kind, so the identifier is unique
			}
			in := example()
			for kind, change := range []func(){
				func() { in.Files[3].ID = id }, func() { in.Programs[1].ID = id }, func() { in.Procedures[2].ID = id },
				func() { in.Variables[3].ID = id }, func() { in.Tables[0].ID = id }, func() { in.Columns[0].ID = id },
			} {
				if kinds&(1<<kind) != 0 {
					change()
				}
			}
			sameError(t, in)
		}
	}
}
