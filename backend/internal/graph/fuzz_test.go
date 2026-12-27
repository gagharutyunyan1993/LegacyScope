package graph

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// choices turns the data of a fuzz test into decisions. If there is no data
// left, the first possibility is always taken.
type choices struct{ data []byte }

func (c *choices) below(limit int) int {
	if len(c.data) == 0 || limit < 2 {
		return 0
	}
	value := int(c.data[0]) % limit
	c.data = c.data[1:]
	return value
}

func (c *choices) of(list []string) string { return list[c.below(len(list))] }

var statuses = []model.SourceStatus{model.SourceStatusParsed, model.SourceStatusPartial, model.SourceStatusFailed, model.SourceStatusSkipped}

// validInput returns a small project without contradictions.
func validInput(c *choices) Input {
	in := Input{Files: []model.SourceFile{{ID: "file:0", Path: "0", Role: new(model.SourceRoleCopybook), Status: model.SourceStatusPartial}, {ID: "file:1", Path: "1", Role: new(model.SourceRoleProgramSource), Status: model.SourceStatusParsed}}}
	copybooks, code, holders := []string{"file:0"}, []string{"file:0"}, []string{"file:0"}
	for i := range c.below(3) {
		file := model.SourceFile{ID: fmt.Sprintf("file:x%d", i), Path: fmt.Sprintf("x%d", i), Status: statuses[c.below(4)]}
		switch c.below(3) {
		case 0:
			file.Role = new(model.SourceRoleCopybook)
			copybooks = append(copybooks, file.ID)
			if file.Status == model.SourceStatusParsed || file.Status == model.SourceStatusPartial {
				code, holders = append(code, file.ID), append(holders, file.ID)
			}
		case 1:
			file.Role = new(model.SourceRoleProgramSource)
		}
		in.Files = append(in.Files, file)
	}
	callable, data, tables := []string{}, []string{}, []string{}
	for i := range 1 + c.below(4) {
		p := model.Program{ID: fmt.Sprintf("program:%d", i), External: c.below(3) == 1}
		if !p.External {
			p.FileID = new("file:1")
			code, holders = append(code, p.ID), append(holders, p.ID)
		}
		in.Programs, callable = append(in.Programs, p), append(callable, p.ID)
	}
	for i := range c.below(6) {
		p := model.Procedure{ID: fmt.Sprintf("procedure:%d", i), External: c.below(3) == 1}
		if !p.External {
			p.OwnerID = new(c.of(holders))
			code = append(code, p.ID)
		}
		in.Procedures, callable = append(in.Procedures, p), append(callable, p.ID)
	}
	owners := slices.Clone(code)
	for i := range c.below(5) {
		v := model.Variable{ID: fmt.Sprintf("variable:%d", i), OwnerID: c.of(owners)}
		in.Variables, owners = append(in.Variables, v), append(owners, v.ID)
	}
	for i := range 1 + c.below(3) {
		in.Tables = append(in.Tables, model.DatabaseTable{ID: fmt.Sprintf("table:%d", i)})
		tables = append(tables, in.Tables[i].ID)
	}
	data = slices.Clone(tables)
	for i := range c.below(5) {
		in.Columns = append(in.Columns, model.DatabaseColumn{ID: fmt.Sprintf("column:%d", i), TableID: c.of(tables)})
		data = append(data, in.Columns[i].ID)
	}
	number := 0
	for range c.below(40) {
		number += 1 + c.below(4)
		d := model.Dependency{ID: model.DependencyID(number), Source: c.of(code), Resolution: model.ResolutionExact}
		d.Type = []model.DependencyType{"CALLS", "INCLUDES", "READS", "WRITES", "UPDATES", "DELETES", "REFERENCES"}[c.below(7)]
		switch d.Type {
		case "CALLS":
			d.Target = c.of(callable)
		case "INCLUDES":
			d.Target = c.of(copybooks)
		case "DELETES":
			d.Target = c.of(tables)
		default:
			d.Target = c.of(data)
		}
		d.AllColumns = strings.HasPrefix(d.Target, "table:") && c.below(2) == 1
		if c.below(3) == 1 {
			d.Resolution = model.ResolutionAmbiguous
		}
		start := 1 + c.below(3)
		d.Evidence = model.SourceLocation{File: fileOfSource(in, d.Source), StartLine: start, EndLine: start + c.below(2)}
		in.Dependencies = append(in.Dependencies, d)
	}
	return in
}

// damage changes some values, which can lead to a contradiction.
func damage(in *Input, c *choices) {
	entities := append(nodesOf(*in), "", "none", "0", "dep:1")
	for range c.below(4) {
		value := c.of(entities)
		reference := &value
		if c.below(4) == 1 {
			reference = nil
		}
		pick := func(count int) (int, bool) { return c.below(count), count > 0 }
		switch c.below(8) {
		case 0:
			i := c.below(len(in.Files))
			switch c.below(4) {
			case 0:
				in.Files[i].ID = value
			case 1:
				in.Files[i].Path = c.of([]string{"", "0", "new"})
			case 2:
				in.Files[i].Role = []*model.SourceRole{nil, new(model.SourceRoleCopybook), new(model.SourceRoleProgramSource)}[c.below(3)]
			default:
				in.Files[i].Status = statuses[c.below(4)]
			}
		case 1:
			i := c.below(len(in.Programs))
			switch c.below(3) {
			case 0:
				in.Programs[i].ID = value
			case 1:
				in.Programs[i].FileID = reference
			default:
				in.Programs[i].External = !in.Programs[i].External
			}
		case 2:
			if i, ok := pick(len(in.Procedures)); ok {
				switch c.below(3) {
				case 0:
					in.Procedures[i].ID = value
				case 1:
					in.Procedures[i].OwnerID = reference
				default:
					in.Procedures[i].External = !in.Procedures[i].External
				}
			}
		case 3:
			if i, ok := pick(len(in.Variables)); ok {
				if c.below(3) == 0 {
					in.Variables[i].ID = value
				} else {
					in.Variables[i].OwnerID = value
				}
			}
		case 4:
			if i, ok := pick(len(in.Columns)); ok {
				if c.below(2) == 0 {
					in.Columns[i].ID = value
				} else {
					in.Columns[i].TableID = value
				}
			}
		default:
			i, ok := pick(len(in.Dependencies))
			if !ok {
				continue
			}
			d := &in.Dependencies[i]
			switch c.below(8) {
			case 0:
				d.ID = c.of([]string{"", "dep:", "dep:0", "dep:01", "dep:1", "dep:2", "dep:10", "dep:1x", "x"})
			case 1:
				d.Source = value
			case 2:
				d.Target = value
			case 3:
				d.Type = model.DependencyType(c.of([]string{"", "USES", "CALLS", "INCLUDES", "READS", "DELETES"}))
			case 4:
				d.Resolution = model.Resolution(c.of([]string{"", "UNKNOWN", "EXACT"}))
			case 5:
				d.AllColumns = !d.AllColumns
			case 6:
				d.Evidence.File = c.of([]string{"", "file:0", "none", "1", "0"})
			default:
				d.Evidence.StartLine, d.Evidence.EndLine = c.below(4)-1, c.below(4)-1
			}
		}
	}
}

// isValid is a slow and separate implementation of the rules of
// docs/data-model.md: every question is answered by a search in all lists.
func isValid(in Input) bool {
	file := func(id string) *model.SourceFile {
		i := slices.IndexFunc(in.Files, func(f model.SourceFile) bool { return f.ID == id })
		if i < 0 {
			return nil
		}
		return &in.Files[i]
	}
	hasRole := func(id string, role model.SourceRole) bool {
		f := file(id)
		return f != nil && f.Role != nil && *f.Role == role
	}
	isParsed := func(id string) bool {
		f := file(id)
		return f != nil && (f.Status == "PARSED" || f.Status == "PARTIAL")
	}
	isCopybook := func(id string) bool { return hasRole(id, "COPYBOOK") && isParsed(id) }
	isProgram := func(id string, external bool) bool {
		return slices.ContainsFunc(in.Programs, func(p model.Program) bool { return p.ID == id && p.External == external })
	}
	isProcedure := func(id string, external bool) bool {
		return slices.ContainsFunc(in.Procedures, func(p model.Procedure) bool { return p.ID == id && p.External == external })
	}
	isTable := func(id string) bool {
		return slices.ContainsFunc(in.Tables, func(t model.DatabaseTable) bool { return t.ID == id })
	}
	isColumn := func(id string) bool {
		return slices.ContainsFunc(in.Columns, func(c model.DatabaseColumn) bool { return c.ID == id })
	}
	hasCode := func(id string) bool { return isCopybook(id) || isProgram(id, false) || isProcedure(id, false) }

	all := nodesOf(in)
	for i, id := range all {
		if id == "" || slices.Contains(all[:i], id) {
			return false
		}
	}
	for i, f := range in.Files {
		if f.Path == "" || slices.ContainsFunc(in.Files[:i], func(other model.SourceFile) bool { return other.Path == f.Path }) {
			return false
		}
	}
	for _, p := range in.Programs {
		if p.External != (p.FileID == nil) || p.FileID != nil && !(hasRole(*p.FileID, "PROGRAM_SOURCE") && isParsed(*p.FileID)) {
			return false
		}
	}
	for _, p := range in.Procedures {
		if p.External != (p.OwnerID == nil) || p.OwnerID != nil && !isCopybook(*p.OwnerID) && !isProgram(*p.OwnerID, false) {
			return false
		}
	}
	for _, v := range in.Variables {
		owner, steps := v.OwnerID, 0
		for !hasCode(owner) {
			i := slices.IndexFunc(in.Variables, func(other model.Variable) bool { return other.ID == owner })
			if steps++; i < 0 || steps > len(in.Variables) {
				return false
			}
			owner = in.Variables[i].OwnerID
		}
	}
	for _, c := range in.Columns {
		if !isTable(c.TableID) {
			return false
		}
	}
	number := regexp.MustCompile(`^dep:[1-9][0-9]*$`)
	for i, d := range in.Dependencies {
		isPossible := false
		switch d.Type {
		case "CALLS":
			isPossible = isProgram(d.Target, false) || isProgram(d.Target, true) || isProcedure(d.Target, false) || isProcedure(d.Target, true)
		case "INCLUDES":
			isPossible = hasRole(d.Target, "COPYBOOK")
		case "DELETES":
			isPossible = isTable(d.Target)
		case "READS", "WRITES", "UPDATES", "REFERENCES":
			isPossible = isTable(d.Target) || isColumn(d.Target)
		}
		if !isPossible || !hasCode(d.Source) || d.AllColumns && !isTable(d.Target) || d.Resolution != "EXACT" && d.Resolution != "AMBIGUOUS" ||
			!number.MatchString(d.ID) || slices.ContainsFunc(in.Dependencies[:i], func(other model.Dependency) bool { return other.ID == d.ID }) ||
			d.Evidence.File != fileOfSource(in, d.Source) || d.Evidence.StartLine < 1 || d.Evidence.StartLine > d.Evidence.EndLine {
			return false
		}
	}
	return true
}

// fileOfSource returns the path of the file with the code of an entity, or an
// empty text if there is none.
func fileOfSource(in Input, id string) string {
	for _, p := range in.Procedures {
		if p.ID == id && p.OwnerID != nil {
			id = *p.OwnerID
			break
		}
	}
	for _, p := range in.Programs {
		if p.ID == id && p.FileID != nil {
			id = *p.FileID
			break
		}
	}
	for _, f := range in.Files {
		if f.ID == id {
			return f.Path
		}
	}
	return ""
}

// checkGraph compares all answers of the graph with a search in the input,
// whose dependencies must be sorted.
func checkGraph(t *testing.T, g *Graph, in Input) {
	t.Helper()
	all := nodesOf(in)
	if g.NodeCount() != len(all) || g.EdgeCount() != len(in.Dependencies) {
		t.Fatalf("got %d nodes and %d edges, want %d and %d", g.NodeCount(), g.EdgeCount(), len(all), len(in.Dependencies))
	}
	owners := map[string]string{}
	for _, p := range in.Procedures {
		if p.OwnerID != nil {
			owners[p.ID] = *p.OwnerID
		}
	}
	for _, v := range in.Variables {
		owners[v.ID] = v.OwnerID
	}
	for _, c := range in.Columns {
		owners[c.ID] = c.TableID
	}
	incoming, outgoing := 0, 0
	for _, id := range append(slices.Clone(all), "none") {
		wantIn, wantOut, procedures, columns := []model.Dependency{}, []model.Dependency{}, []string{}, []string{}
		for _, d := range in.Dependencies {
			if d.Target == id {
				wantIn = append(wantIn, d)
			}
			if d.Source == id {
				wantOut = append(wantOut, d)
			}
		}
		for _, p := range in.Procedures {
			if owners[p.ID] == id {
				procedures = append(procedures, p.ID)
			}
		}
		for _, c := range in.Columns {
			if c.TableID == id {
				columns = append(columns, c.ID)
			}
		}
		slices.Sort(procedures)
		slices.Sort(columns)
		owner, hasOwner := g.Owner(id)
		if node, ok := g.Node(id); ok != slices.Contains(all, id) || ok && node.ID != id || owner != owners[id] || hasOwner != (owner != "") ||
			!slices.Equal(g.Incoming(id), wantIn) || !slices.Equal(g.Outgoing(id), wantOut) || !slices.Equal(g.Procedures(id), procedures) || !slices.Equal(g.Columns(id), columns) {
			t.Fatalf("wrong answers for %q in %+v", id, in)
		}
		incoming += len(g.Incoming(id))
		outgoing += len(g.Outgoing(id))
	}
	if incoming != g.EdgeCount() || outgoing != g.EdgeCount() {
		t.Fatalf("got %d incoming and %d outgoing dependencies, want %d", incoming, outgoing, g.EdgeCount())
	}
	for _, d := range in.Dependencies {
		if found, ok := g.Dependency(d.ID); !ok || found != d {
			t.Fatalf("got %+v, want %+v", found, d)
		}
	}
}

func shuffled(in Input, random *rand.Rand) Input {
	in = Input{slices.Clone(in.Files), slices.Clone(in.Programs), slices.Clone(in.Procedures), slices.Clone(in.Variables), slices.Clone(in.Tables), slices.Clone(in.Columns), slices.Clone(in.Dependencies)}
	random.Shuffle(len(in.Files), reflect.Swapper(in.Files))
	random.Shuffle(len(in.Programs), reflect.Swapper(in.Programs))
	random.Shuffle(len(in.Procedures), reflect.Swapper(in.Procedures))
	random.Shuffle(len(in.Variables), reflect.Swapper(in.Variables))
	random.Shuffle(len(in.Tables), reflect.Swapper(in.Tables))
	random.Shuffle(len(in.Columns), reflect.Swapper(in.Columns))
	random.Shuffle(len(in.Dependencies), reflect.Swapper(in.Dependencies))
	return in
}

func addSeeds(f *testing.F) {
	f.Add([]byte{})
	random := rand.New(rand.NewPCG(1, 2))
	for range 60 {
		data := make([]byte, 40+random.IntN(300))
		for i := range data {
			data[i] = byte(random.Uint32())
		}
		f.Add(data)
	}
}

// FuzzGraphBuild checks that Build accepts exactly the valid projects.
func FuzzGraphBuild(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		// The damage comes first in the data, so that it is also reached in short data.
		c := &choices{data}
		damages := &choices{data[:min(len(data), 24)]}
		in := validInput(c)
		damage(&in, damages)
		g, err := Build(in)
		if want := isValid(in); (err == nil) != want || (g != nil) != want {
			t.Fatalf("got error %v, but the project is valid: %t\n%+v", err, want, in)
		}
	})
}

// FuzzGraphConsistency compares the graph with a search in all lists.
func FuzzGraphConsistency(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		in := validInput(&choices{data})
		g, err := Build(in)
		if err != nil {
			t.Fatal(err)
		}
		checkGraph(t, g, in)
	})
}

// FuzzGraphDeterminism checks that the order of the lists has no influence on
// the graph or, if the project is not valid, on the error.
func FuzzGraphDeterminism(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		in := validInput(&choices{data})
		if len(data)%2 == 1 {
			damage(&in, &choices{data[:min(len(data), 24)]})
		}
		want, wantErr := Build(in)
		random := rand.New(rand.NewPCG(uint64(len(data)), 7))
		for range 4 {
			got, err := Build(shuffled(in, random))
			if !reflect.DeepEqual(got, want) || fmt.Sprint(err) != fmt.Sprint(wantErr) {
				t.Fatalf("another order gives another result: %v instead of %v\n%+v", err, wantErr, in)
			}
		}
	})
}

func TestGraphsOfSamples(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for _, scenario := range []string{"04-copybooks", "05-embedded-sql", "08-circular-dependencies", "10-ambiguous-references", "11-order-demo"} {
		in := readSample(t, scenario)
		g := build(t, in)
		checkGraph(t, g, in)
		if !isValid(in) {
			t.Errorf("%s is not valid", scenario)
		}
		if !reflect.DeepEqual(g, build(t, shuffled(in, random))) {
			t.Errorf("%s: another order gives another graph", scenario)
		}
	}
}
