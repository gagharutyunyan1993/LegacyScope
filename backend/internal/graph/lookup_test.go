package graph

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"legacyscope/internal/model"
)

func ids(dependencies []model.Dependency) string {
	var b strings.Builder
	for _, d := range dependencies {
		b.WriteString(" " + strings.TrimPrefix(d.ID, "dep:"))
	}
	return strings.TrimSpace(b.String())
}

// The order is that of the numbers, not of the texts: 9 comes before 10.
func TestNeighbors(t *testing.T) {
	g := build(t, example())
	for id, want := range map[string][2]string{ // incoming and outgoing
		"program:A": {"", "1 2 12 13 14 15 16 17 18 19 20"}, "procedure:A.P": {"1 11", "9 10 11"}, "program:X": {"9 10", ""}, "procedure:y": {"100 101", ""}, "procedure:@b.rpgleinc:Q": {"", "101"},
		"file:b.rpgleinc": {"2", "100"}, "file:A.rpgle": {"", ""}, "variable:A.V": {"", ""}, "table:T": {"12 14 16 18 19", ""}, "column:T.C": {"13 15 17", ""}, "column:T.D": {"20", ""},
		"": {"", ""}, "program:NONE": {"", ""}, "dep:1": {"", ""},
	} {
		incoming, outgoing := g.Incoming(id), g.Outgoing(id)
		if got := [2]string{ids(incoming), ids(outgoing)}; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
		if incoming == nil || outgoing == nil {
			t.Errorf("%s: got nil instead of an empty list", id)
		}
		for _, d := range slices.Concat(incoming, outgoing) {
			if whole, ok := g.Dependency(d.ID); !ok || d != whole {
				t.Errorf("%s: got %+v, want %+v", id, d, whole)
			}
		}
	}
}

func TestOwnership(t *testing.T) {
	in := example()
	in.Procedures = append(in.Procedures, model.Procedure{ID: "procedure:A.B", OwnerID: new("program:A")})
	g := build(t, in)
	for id, want := range map[string]string{
		"procedure:A.P": "program:A", "procedure:@b.rpgleinc:Q": "file:b.rpgleinc", "column:T.C": "table:T",
		"variable:A.V": "program:A", "variable:A.V.F": "variable:A.V", "variable:A.P.L": "procedure:A.P", "variable:@b.rpgleinc:W": "file:b.rpgleinc",
		"procedure:y": "", "program:A": "", "program:X": "", "file:A.rpgle": "", "table:T": "", "": "", "procedure:NONE": "",
	} {
		if got, ok := g.Owner(id); got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %t, want %q", id, got, ok, want)
		}
	}
	for id, want := range map[string][2]string{ // procedures and columns
		"program:A": {"procedure:A.B procedure:A.P", ""}, "file:b.rpgleinc": {"procedure:@b.rpgleinc:Q", ""}, "table:T": {"", "column:T.C column:T.D"},
		"program:X": {"", ""}, "file:A.rpgle": {"", ""}, "procedure:A.P": {"", ""}, "variable:A.V": {"", ""}, "column:T.C": {"", ""}, "": {"", ""}, "table:NONE": {"", ""},
	} {
		procedures, columns := g.Procedures(id), g.Columns(id)
		if got := [2]string{strings.Join(procedures, " "), strings.Join(columns, " ")}; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
		if procedures == nil || columns == nil {
			t.Errorf("%s: got nil instead of an empty list", id)
		}
	}
}

// Belonging to another entity is no dependency.
func TestOwnershipIsNoEdge(t *testing.T) {
	in := example()
	in.Dependencies = nil
	g := build(t, in)
	if g.EdgeCount() != 0 {
		t.Errorf("got %d edges", g.EdgeCount())
	}
	for _, id := range nodesOf(in) {
		if len(g.Incoming(id))+len(g.Outgoing(id)) != 0 {
			t.Errorf("%s has dependencies", id)
		}
	}
}

// nodesOf returns the identifiers of all entities.
func nodesOf(in Input) []string {
	var all []string
	for _, f := range in.Files {
		all = append(all, f.ID)
	}
	for _, p := range in.Programs {
		all = append(all, p.ID)
	}
	for _, p := range in.Procedures {
		all = append(all, p.ID)
	}
	for _, v := range in.Variables {
		all = append(all, v.ID)
	}
	for _, t := range in.Tables {
		all = append(all, t.ID)
	}
	for _, c := range in.Columns {
		all = append(all, c.ID)
	}
	return all
}

// describe returns everything that can be asked about the entities of in.
func describe(g *Graph, in Input) string {
	var b strings.Builder
	fmt.Fprintln(&b, g.NodeCount(), g.EdgeCount())
	for _, id := range slices.Sorted(slices.Values(nodesOf(in))) {
		node, ok := g.Node(id)
		owner, hasOwner := g.Owner(id)
		fmt.Fprintln(&b, id, node, ok, g.Incoming(id), g.Outgoing(id), owner, hasOwner, g.Procedures(id), g.Columns(id))
	}
	for _, d := range sortDependencies(in.Dependencies) {
		found, ok := g.Dependency(d.ID)
		fmt.Fprintln(&b, found, ok)
	}
	return b.String()
}

// Neither the input nor the results give access to the data of the graph.
func TestGraphCannotBeChanged(t *testing.T) {
	in, unchanged := example(), example()
	g := build(t, in)
	want := describe(g, unchanged)

	*in.Files[1].Role, *in.Programs[0].FileID, *in.Procedures[0].OwnerID = "", "", ""
	clear(in.Files)
	clear(in.Programs)
	clear(in.Procedures)
	clear(in.Variables)
	clear(in.Tables)
	clear(in.Columns)
	clear(in.Dependencies)
	if got := describe(g, unchanged); got != want {
		t.Errorf("a change of the input changes the graph:\n%s\nwant\n%s", got, want)
	}

	for _, id := range nodesOf(unchanged) {
		for _, list := range [][]model.Dependency{g.Incoming(id), g.Outgoing(id)} {
			_ = append(list, model.Dependency{ID: "dep:7"})
			clear(list)
		}
		for _, list := range [][]string{g.Procedures(id), g.Columns(id)} {
			_ = append(list, "x")
			clear(list)
		}
	}
	if got := describe(g, unchanged); got != want {
		t.Errorf("a change of the results changes the graph:\n%s\nwant\n%s", got, want)
	}
}

func TestInputIsNotChanged(t *testing.T) {
	in, want := example(), example()
	slices.Reverse(in.Dependencies)
	slices.Reverse(want.Dependencies)
	build(t, in)
	if got, want := fmt.Sprint(in.Dependencies, nodesOf(in)), fmt.Sprint(want.Dependencies, nodesOf(want)); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// The race detector finds out whether reading changes anything.
func TestConcurrentReading(t *testing.T) {
	in := example()
	g := build(t, in)
	want := describe(g, in)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			for range 20 {
				if got := describe(g, in); got != want {
					t.Error("concurrent reading gives another result")
				}
			}
		})
	}
	group.Wait()
}
