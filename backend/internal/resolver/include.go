package resolver

import (
	"fmt"
	"iter"
	"math/bits"
	"slices"
	"strings"

	"legacyscope/internal/model"
)

const (
	unsupportedProgram = "The program source is not fully free-form. Only copybooks are supported in this format."
	circularInclude    = "The file includes itself, directly or through other files."
)

// includeResolver holds the state of one run. All lists have one element for
// each file.
type includeResolver struct {
	sources    []Source // sorted by path
	index      *fileIndex
	isActive   []bool // the file counts: it is a starting point or included
	isIncluded []bool
	targets    [][][]int // files that each directive leads to
	included   [][]int
	groups     []int                // files with the same number include each other
	places     [][]textPlace        // where the text of each file stands, in the order of allPlaces
	problems   [][]model.Diagnostic // found here
	misplaced  map[problemAt]bool   // problems of checkPlace. A file with several places repeats them
}

// ResolveIncludes finds the files that include directives refer to, and
// decides the final roles of all files. Their status takes only the problems
// into account that the parsers found; Resolve decides the final one. The
// order of the sources has no influence on the result.
//
// Problems in the analyzed code become diagnostics. An error means that the
// sources contradict each other, which is a mistake of the caller.
func ResolveIncludes(sources []Source) (*Result, error) {
	sources = slices.Clone(sources)
	slices.SortFunc(sources, func(a, b Source) int { return strings.Compare(a.File.Path, b.File.Path) })
	if err := checkSources(sources); err != nil {
		return nil, err
	}
	files := make([]model.SourceFile, len(sources))
	for i, source := range sources {
		files[i] = source.File
	}
	r := &includeResolver{
		sources:    sources,
		index:      newFileIndex(files),
		isActive:   make([]bool, len(sources)),
		isIncluded: make([]bool, len(sources)),
		targets:    make([][][]int, len(sources)),
		included:   make([][]int, len(sources)),
		places:     make([][]textPlace, len(sources)),
		problems:   make([][]model.Diagnostic, len(sources)),
		misplaced:  map[problemAt]bool{},
	}
	r.followIncludes()
	r.groups = components(r.included)
	r.findCycles()
	r.findPlaces()
	return r.result(), nil
}

// checkSources looks for contradictions in the sorted sources.
func checkSources(sources []Source) error {
	for i, source := range sources {
		path := source.File.Path
		isParsed := source.File.Status != model.SourceStatusFailed && source.File.Status != model.SourceStatusSkipped
		switch {
		case i > 0 && sources[i-1].File.Path == path:
			return fmt.Errorf("file %q is given twice", path)
		case isParsed != (source.Unit != nil):
			return fmt.Errorf("file %q has the status %s, but this does not fit the result of the parser", path, source.File.Status)
		case source.Unit != nil && source.Unit.Path != path:
			return fmt.Errorf("file %q has the result of %q", path, source.Unit.Path)
		case source.File.ID != model.FileID(path):
			return fmt.Errorf("file %q has the identifier %q", path, source.File.ID)
		}
		if err := checkDiagnostics(source.File, source.Diagnostics); err != nil {
			return err
		}
		if source.Unit != nil {
			for _, unit := range meanings(source.Unit) {
				if err := checkDiagnostics(source.File, unit.Diagnostics); err != nil {
					return err
				}
				if unit.Path != path || !haveSameIncludes(source.Unit, unit) || !isOptionalPlaceIn(path, unit.Outside) || !isOptionalPlaceIn(path, unit.Nested) || !haveValidDepths(unit) {
					return fmt.Errorf("file %q has results of the parser that contradict each other", path)
				}
			}
		}
	}
	return nil
}

// meanings returns everything that the text of a file can mean.
func meanings(unit *model.ParsedUnit) []*model.ParsedUnit {
	units := []*model.ParsedUnit{unit}
	for _, inside := range []*model.ParsedUnit{unit.AsSubfields, unit.AsParameters, unit.AsConstants} {
		if inside != nil {
			units = append(units, inside)
		}
	}
	return units
}

// haveSameIncludes reports whether two results for the same file contain the
// same directives. Their targets are searched only once.
func haveSameIncludes(a, b *model.ParsedUnit) bool {
	if a == b {
		return true
	}
	next, stop := iter.Pull(directives(b))
	defer stop()
	for r := range directives(a) {
		other, ok := next()
		if !ok || r.Location != other.Location || !slices.Equal(r.PathPatterns, other.PathPatterns) {
			return false
		}
	}
	_, ok := next()
	return !ok
}

// directives returns the include directives of a file.
func directives(unit *model.ParsedUnit) iter.Seq[*model.Reference] {
	return func(yield func(*model.Reference) bool) {
		for i := range unit.References {
			if r := &unit.References[i]; r.Type == model.DependencyIncludes && !yield(r) {
				return
			}
		}
	}
}

// checkDiagnostics looks for diagnostics that do not belong to the file, or
// that contradict the catalog of codes.
func checkDiagnostics(file model.SourceFile, diagnostics []model.Diagnostic) error {
	for _, d := range diagnostics {
		severity, mayHide, isKnown := model.DiagnosticMetadata(d.Code)
		switch {
		case d.FileID != file.ID || d.Location != nil && !isPlaceIn(file.Path, *d.Location):
			return fmt.Errorf("file %q has a diagnostic (%s) for a place that is not in it", file.Path, d.Code)
		case !isKnown:
			return fmt.Errorf("file %q has a diagnostic with the unknown code %q", file.Path, d.Code)
		case d.Severity != severity || d.MayHideDependencies != mayHide:
			return fmt.Errorf("file %q has a diagnostic whose severity %q or influence %t does not fit its code %s", file.Path, d.Severity, d.MayHideDependencies, d.Code)
		case strings.TrimSpace(d.Message) == "":
			return fmt.Errorf("file %q has a diagnostic (%s) without a message", file.Path, d.Code)
		}
	}
	return nil
}

// isPlaceIn reports whether a location is a range of lines in a file. Without
// this, a dependency could have evidence that does not exist.
func isPlaceIn(path string, l model.SourceLocation) bool {
	return l.File == path && 1 <= l.StartLine && l.StartLine <= l.EndLine
}

func isOptionalPlaceIn(path string, l *model.SourceLocation) bool {
	return l == nil || isPlaceIn(path, *l)
}

// haveValidDepths checks the depths that findPlaces and result need.
func haveValidDepths(unit *model.ParsedUnit) bool {
	for r := range directives(unit) {
		if r.Depth < 0 || r.Depth > skippedDepth {
			return false
		}
	}
	return !slices.ContainsFunc(unit.Structures, func(s model.Structure) bool {
		return s.Depth < 1 || s.Depth > skippedDepth || !isPlaceIn(unit.Path, s.Location)
	})
}

// followIncludes starts with all files that count in any case and follows
// their directives. A file in a format for copybooks only counts as soon as
// another one includes it; until then it can be a program that is not
// supported, and its directives must not have an effect.
func (r *includeResolver) followIncludes() {
	var next []int
	activate := func(file int) {
		if !r.isActive[file] {
			r.isActive[file] = true
			next = append(next, file)
		}
	}
	for i, source := range r.sources {
		if source.Unit != nil && !source.Unit.CopybookOnly || hasCopybookExtension(source.File.Path) {
			activate(i)
		}
	}
	for len(next) > 0 {
		file := next[len(next)-1]
		next = next[:len(next)-1]
		r.resolveFile(file)
		for _, target := range r.included[file] {
			r.isIncluded[target] = true
			activate(target)
		}
	}
}

// resolveFile finds the targets of all directives in a file.
func (r *includeResolver) resolveFile(file int) {
	source := r.sources[file]
	if source.Unit == nil {
		return
	}
	seen := map[int]bool{}
	for reference := range directives(source.Unit) {
		targets := r.index.find(source.File.Language, reference.PathPatterns)
		r.targets[file] = append(r.targets[file], targets)
		switch {
		case len(targets) == 0:
			r.report(file, model.DiagnosticUnresolvedInclude, &reference.Location, fmt.Sprintf("No recognized file matches the include directive for \"%s\".", reference.Name.Text))
		case len(targets) > 1:
			r.report(file, model.DiagnosticAmbiguousReference, &reference.Location, fmt.Sprintf("The include directive for \"%s\" matches %d files. All of them are taken as included.", reference.Name.Text, len(targets)))
		}
		for _, target := range targets {
			if !seen[target] {
				seen[target] = true
				r.included[file] = append(r.included[file], target)
			}
		}
	}
}

// links returns the directives of a file with the files that each of them leads
// to. The unit is any of the meanings of the file.
func (r *includeResolver) links(file int, unit *model.ParsedUnit) iter.Seq2[*model.Reference, []int] {
	return func(yield func(*model.Reference, []int) bool) {
		i := 0
		for reference := range directives(unit) {
			if !yield(reference, r.targets[file][i]) {
				return
			}
			i++
		}
	}
}

// findCycles reports each group of files that include each other once: at the
// first directive in its first file that leads into the group.
func (r *includeResolver) findCycles() {
	isKnown := make([]bool, len(r.groups))
	for file, group := range r.groups {
		if isKnown[group] {
			continue
		}
		isKnown[group] = true
		isInGroup := func(target int) bool { return r.groups[target] == group }
		if !slices.ContainsFunc(r.included[file], isInGroup) {
			continue
		}
		for reference, targets := range r.links(file, r.sources[file].Unit) {
			if slices.ContainsFunc(targets, isInGroup) {
				r.report(file, model.DiagnosticCircularInclude, &reference.Location, circularInclude)
				break
			}
		}
	}
}

// allPlaces are all places in the order of the readings.
var allPlaces = []model.Place{
	model.PlaceCode, model.PlaceStructure, model.PlaceQualified, model.PlaceInterface, model.PlacePrototype, model.PlaceEnumeration,
}

// textPlace is a place of the text of a file.
type textPlace struct {
	model.Place
	depths    depthSet
	isWaiting bool // to be visited, because something was added
}

// depthSet contains how many data structures are around a text, one bit for each
// number. The last one is skippedDepth: the text is inside of a structure that is
// nested too deep, and what is deeper than that makes no difference. A set
// replaces the list of all paths that lead to a file, which can be endless.
type depthSet uint32

const (
	skippedDepth          = model.MaxNesting + 1
	noStructure  depthSet = 1 // only the number 0
)

// inside returns the set for a text with count more data structures around it.
func (s depthSet) inside(count int) depthSet {
	moved := uint64(s) << count
	last := uint64(1) << skippedDepth
	if moved >= last {
		moved = moved&(last-1) | last
	}
	return depthSet(moved)
}

func (s depthSet) contains(depth int) bool { return s>>depth&1 == 1 }

func (s depthSet) smallest() int { return bits.TrailingZeros32(uint32(s)) }

// findPlaces finds out where the text of each file stands. A directive outside
// of all declarations leads to the place of its own file, so a copybook can
// pass the place on to what it includes. Each file is visited once for each
// place, however many files include it, and again only if the text has another
// number of data structures around it. There are at most MaxNesting+1 of these
// numbers, so this ends for cycles, too.
//
// The search starts with the files that no other one includes. In a group of
// files that include each other and are not included from outside, nothing says
// where to start, so all of them are read as code.
//
// A directive is reported if it brings a statement into a declaration that
// cannot stand there. The included file can be right at other places.
func (r *includeResolver) findPlaces() {
	type visit struct {
		file  int
		place model.Place
	}
	var next []visit
	find := func(file int, place model.Place) int {
		return slices.IndexFunc(r.places[file], func(p textPlace) bool { return p.Place == place })
	}
	reach := func(file int, place model.Place, depths depthSet) {
		i := find(file, place)
		if i < 0 {
			i = len(r.places[file])
			r.places[file] = append(r.places[file], textPlace{Place: place})
		}
		p := &r.places[file][i]
		if depths&^p.depths == 0 {
			return
		}
		p.depths |= depths
		if !p.isWaiting {
			p.isWaiting = true
			next = append(next, visit{file, place})
		}
	}
	isEntered := make([]bool, len(r.groups))
	for file, targets := range r.included {
		for _, target := range targets {
			if r.groups[target] != r.groups[file] {
				isEntered[r.groups[target]] = true
			}
		}
	}
	for file, group := range r.groups {
		if !isEntered[group] {
			reach(file, model.PlaceCode, noStructure)
		}
	}
	for len(next) > 0 {
		v := next[len(next)-1]
		next = next[:len(next)-1]
		current := &r.places[v.file][find(v.file, v.place)]
		current.isWaiting = false
		depths := current.depths // a file can include itself
		unit := r.sources[v.file].Unit
		if unit == nil || !r.isActive[v.file] {
			continue
		}
		for reference, targets := range r.links(v.file, unit.At(v.place)) {
			for _, target := range targets {
				place := placeOf(reference, v.place)
				reach(target, place, depthsOf(reference, place, depths))
				r.checkPlace(v.file, reference, target, place)
			}
		}
	}
	for _, places := range r.places {
		slices.SortFunc(places, func(a, b textPlace) int { return slices.Index(allPlaces, a.Place) - slices.Index(allPlaces, b.Place) })
	}
}

// checkPlace reports a directive that includes a file at a place where one of
// its statements cannot stand.
func (r *includeResolver) checkPlace(file int, directive *model.Reference, target int, place model.Place) {
	unit := r.sources[target].Unit
	if unit == nil || place == model.PlaceCode || directive.UnknownStructure {
		return
	}
	at := unit.At(place).Outside
	if nested := unit.At(place).Nested; place == model.PlaceStructure && nested != nil && (at == nil || nested.StartLine < at.StartLine) {
		at = nested // only a structure that is qualified or nested itself can contain another one
	}
	if at != nil {
		message := fmt.Sprintf("\"%s\" is included inside another declaration, but the statement in its line %d cannot stand there.", r.sources[target].File.Path, at.StartLine)
		key := problemAt{problem{model.DiagnosticSyntaxError, message}, directive.Location}
		if !r.misplaced[key] {
			r.misplaced[key] = true
			r.report(file, model.DiagnosticSyntaxError, &directive.Location, message)
		}
	}
}

// placeOf returns the place of the included text if the directive is in a file
// that is read at the given place.
func placeOf(directive *model.Reference, outer model.Place) model.Place {
	if directive.Place == model.PlaceCode && !isInProcedure(directive) {
		return outer
	}
	return directive.Place
}

// depthsOf returns how many data structures are around the text that is
// included at the given place. Those around the file of the directive have the
// numbers outer. Only the structures at the place QUALIFIED can contain others,
// so everywhere else counting begins again, as in a procedure.
func depthsOf(directive *model.Reference, place model.Place, outer depthSet) depthSet {
	switch {
	case place != model.PlaceQualified:
		return noStructure
	case isInProcedure(directive):
		outer = noStructure
	}
	return outer.inside(directive.Depth)
}

func isInProcedure(directive *model.Reference) bool {
	return directive.Owner > 0 || directive.UnknownOwner
}

// report adds a diagnostic. The location is nil for the whole file.
func (r *includeResolver) report(file int, code model.DiagnosticCode, location *model.SourceLocation, message string) {
	if location != nil {
		location = new(*location) // independent of the input
	}
	// The only possible error is an unknown code, and all codes here are constants.
	diagnostic, _ := model.NewDiagnostic(code, model.FileID(r.sources[file].File.Path), location, message)
	r.problems[file] = append(r.problems[file], diagnostic)
}

// result puts everything together in the order of the files.
func (r *includeResolver) result() *Result {
	result := &Result{Files: make([]File, len(r.sources))}
	first := make([]int, len(r.sources)) // reading of each file
	for i, places := range r.places {
		first[i] = len(result.Readings)
		for _, place := range places {
			result.Readings = append(result.Readings, Reading{File: i, Place: place.Place, Depth: place.depths.smallest()})
		}
	}
	for i, source := range r.sources {
		file := File{SourceFile: source.File, Unit: source.Unit, Included: r.included[i]}
		file.Role = nil
		switch {
		case file.Unit == nil:
			result.Diagnostics = append(result.Diagnostics, source.Diagnostics...)
		case r.isActive[i]:
			readings := result.Readings[first[i] : first[i]+len(r.places[i])]
			for n := range readings {
				readings[n].Unit = file.Unit.At(readings[n].Place)
			}
			diagnostics := diagnosticsOf(readings)
			for n, place := range r.places[i] {
				if place.Place == model.PlaceQualified {
					diagnostics = append(diagnostics, tooDeep(readings[n].Unit, place.depths)...)
				}
			}
			file.Status = statusOf(diagnostics)
			file.Role = new(model.SourceRoleProgramSource)
			result.Diagnostics = append(append(result.Diagnostics, source.Diagnostics...), diagnostics...)
		default:
			file.Status, file.Unit = model.SourceStatusSkipped, nil
			r.report(i, model.DiagnosticUnsupportedFormat, nil, unsupportedProgram)
		}
		if r.isIncluded[i] || hasCopybookExtension(file.Path) {
			file.Role = new(model.SourceRoleCopybook)
		}
		result.Files[i] = file
		result.Diagnostics = append(result.Diagnostics, r.problems[i]...)
	}
	for n, reading := range result.Readings {
		if reading.Unit == nil {
			continue
		}
		for reference, targets := range r.links(reading.File, reading.Unit) {
			resolution := model.ResolutionExact
			if len(targets) > 1 {
				resolution = model.ResolutionAmbiguous
			}
			for _, target := range targets {
				included := first[target] + slices.IndexFunc(r.places[target], func(p textPlace) bool { return p.Place == placeOf(reference, reading.Place) })
				result.Includes = append(result.Includes, Include{
					File: reading.File, Reading: n, Target: target, Included: included, Resolution: resolution,
					Scope: reference.Scope, Owner: reference.Owner, UnknownOwner: reference.UnknownOwner, Structure: reference.Declaration, Location: reference.Location,
				})
			}
		}
	}
	return result
}

// tooDeep reports the data structures of a file that are the first ones beyond
// the limit, for each number of structures around the text.
func tooDeep(unit *model.ParsedUnit, depths depthSet) []model.Diagnostic {
	var found []model.Diagnostic
	for i, s := range unit.Structures {
		if !depths.contains(skippedDepth-s.Depth) || i > 0 && unit.Structures[i-1].Location == s.Location {
			continue
		}
		// The only possible error is an unknown code.
		diagnostic, _ := model.NewDiagnostic(model.DiagnosticUnsupportedSyntax, model.FileID(unit.Path), new(s.Location), model.NestedTooDeep)
		found = append(found, diagnostic)
	}
	return found
}

// diagnosticsOf returns the problems that the parser found in a file at the
// places of its readings. What several of them have in common is returned once.
func diagnosticsOf(readings []Reading) []model.Diagnostic {
	if len(readings) == 1 {
		return readings[0].diagnostics()
	}
	var all []model.Diagnostic
	isKnown := map[problemAt]bool{}
	for _, reading := range readings {
		for _, d := range reading.diagnostics() {
			key := problemAt{problem: problem{d.Code, d.Message}}
			if d.Location != nil {
				key.place = *d.Location
			}
			if !isKnown[key] {
				isKnown[key] = true
				all = append(all, d)
			}
		}
	}
	return all
}
