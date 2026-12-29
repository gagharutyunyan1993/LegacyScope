package resolver

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"legacyscope/internal/model"
)

// simpleDeclaration is a declaration in the simple version of the resolver.
type simpleDeclaration struct {
	kind   byte   // 'v'ariable, 'c'onstant, 'p'rocedure, 'e'xported procedure, prototype of a 'P'rogram or a 'Q' procedure
	name   string // unique in its scope, except for a procedure and its prototype
	link   string // external name, or the value of a constant
	symbol bool   // the external name is in the constant or variable link
}

type simpleFile struct {
	path     string
	program  string // empty for a copybook
	includes []int  // outside of procedures
	names    []simpleDeclaration
	inside   map[string][]simpleDeclaration // of each procedure
	copied   map[string][]int               // files that each procedure includes
	unused   []int                          // numbers of the procedures that are duplicates
}

// FuzzCalls compares the result for small projects with that of a simple
// version, which follows the rules of the document word by word and remembers
// nothing.
func FuzzCalls(f *testing.F) {
	f.Add([]byte{3, 0, 1, 2, 0, 1, 0, 0, 5, 0, 0, 1, 0, 9, 0, 2, 1, 3, 0, 0, 0, 1, 1, 0, 0})
	f.Add([]byte{4, 0, 0, 1, 2, 0, 2, 0, 3, 1, 0, 4, 1, 1, 4, 5, 2, 1, 3, 0, 1, 2, 1, 6, 3, 1, 1, 0, 7, 0, 2, 1, 5, 2, 2})
	f.Add([]byte("a program with many declarations, copybooks and calls"))
	f.Add([]byte("0123456789 9876543210 0246813579 1928374650 0101020305081321"))
	f.Fuzz(func(t *testing.T, program []byte) {
		if len(program) == 0 || len(program) > 200 {
			return
		}
		take := func(count int) int {
			if len(program) == 0 {
				return 0
			}
			b := program[0]
			program = program[1:]
			return int(b) % count
		}
		names, values := []string{"A", "B", "C", "D"}, []string{"A", "B", "x", "QCMDEXC", "", " ", "L/", "L/B"}
		count := 1 + take(5)
		files, built := make([]simpleFile, count), make([]declaring, count)
		for i := range files {
			files[i].inside, files[i].copied = map[string][]simpleDeclaration{}, map[string][]int{}
			if take(3) == 0 {
				files[i].path = fmt.Sprintf("%d/c.rpgleinc", i)
			} else {
				files[i].program = names[take(3)]
				files[i].path = fmt.Sprintf("%d/%s.rpgle", i, files[i].program)
			}
			built[i] = newFile(files[i].path)
		}
		// procedure chooses one of the procedures of a file, if there is one. It can
		// be a duplicate.
		procedure := func(i int) (number int, name string) {
			var numbers []int
			for n, d := range built[i].Unit.Declarations {
				if d.Kind == model.DeclarationProcedure {
					numbers = append(numbers, n+1)
				}
			}
			if len(numbers) == 0 {
				return 0, ""
			}
			number = numbers[take(len(numbers))]
			return number, built[i].Unit.Declarations[number-1].Name
		}
		for range take(25) {
			i := take(count)
			d := simpleDeclaration{kind: "vcpePQPQ"[take(8)], name: names[take(len(names))], link: values[take(len(values))]}
			owner, place := 0, &files[i].names
			scopeName := ""
			if d.kind != 'p' && d.kind != 'e' && take(3) == 0 { // in a procedure, if there is one
				if owner, scopeName = procedure(i); owner > 0 {
					inside := files[i].inside[scopeName]
					if slices.Contains(files[i].unused, owner) {
						scopeName, inside = "unused", nil
					}
					place = &inside
				}
			}
			isTaken := slices.ContainsFunc(*place, func(other simpleDeclaration) bool {
				isPair := strings.IndexByte("pe", other.kind) >= 0 && d.kind == 'Q' || other.kind == 'Q' && strings.IndexByte("pe", d.kind) >= 0
				return other.name == d.name && !isPair
			})
			if isTaken {
				if d.kind == 'p' || d.kind == 'e' {
					files[i].unused = append(files[i].unused, built[i].add(0, model.Declaration{Kind: model.DeclarationProcedure, Name: d.name}))
				}
				continue
			}
			if d.kind != 'c' && (d.link == "" || strings.ContainsAny(d.link, " /")) {
				d.link = "B" // the parser gives only valid names
			}
			link := &model.NameExpression{Kind: model.NameLiteral, Text: d.link}
			if strings.IndexByte("ePQ", d.kind) >= 0 && take(3) == 0 {
				d.symbol, d.link = true, names[take(len(names))]
				link = &model.NameExpression{Kind: model.NameSymbol, Text: d.link}
			}
			switch d.kind {
			case 'v':
				built[i].variable(owner, d.name, model.VariableKindVariable)
			case 'c':
				number := built[i].variable(owner, d.name, model.VariableKindConstant)
				built[i].Unit.Declarations[number-1].Value = link
			case 'p':
				built[i].add(owner, model.Declaration{Kind: model.DeclarationProcedure, Name: d.name})
			case 'e':
				built[i].add(owner, model.Declaration{Kind: model.DeclarationProcedure, Name: d.name, Linkage: new(model.LinkageProcedure), LinkageName: link})
			case 'P':
				built[i].add(owner, model.Declaration{Kind: model.DeclarationPrototype, Name: d.name, Linkage: new(model.LinkageProgram), LinkageName: link})
			case 'Q':
				built[i].add(owner, model.Declaration{Kind: model.DeclarationPrototype, Name: d.name, Linkage: new(model.LinkageProcedure), LinkageName: link})
			}
			*place = append(*place, d)
			if owner > 0 && scopeName != "unused" {
				files[i].inside[scopeName] = *place
			}
		}

		for range take(10) {
			from, to := take(count), take(count)
			r := model.Reference{Type: model.DependencyIncludes, Place: model.PlaceCode, PathPatterns: []string{files[to].path}, Location: model.SourceLocation{File: files[from].path, StartLine: 1, EndLine: 1}}
			owner, name := 0, ""
			switch take(5) {
			case 0, 1:
				owner, name = procedure(from)
			case 2:
				r.UnknownOwner = true
			}
			switch {
			case r.UnknownOwner: // visible nowhere
			case owner == 0:
				files[from].includes = append(files[from].includes, to)
			case !slices.Contains(files[from].unused, owner):
				files[from].copied[name] = append(files[from].copied[name], to)
			}
			if owner > 0 {
				r.Owner, r.Scope = owner, []string{name}
			}
			built[from].Unit.References = append(built[from].Unit.References, r)
			files[to].program = "" // an included program is a copybook, wherever the directive is
		}
		sources := make([]Source, count)
		for i := range files {
			sources[i] = built[i].Source
		}
		s := simpleResolver(files)

		var want []string
		line := 0
		for i := range files {
			for _, inside := range []string{"", "A", "B", "C", "D"} {
				owner := 0
				if inside != "" {
					owner = 1 + slices.IndexFunc(built[i].Unit.Declarations, func(d model.Declaration) bool {
						return d.Kind == model.DeclarationProcedure && d.Name == inside
					})
					if owner == 0 || slices.Contains(files[i].unused, owner) {
						continue
					}
				}
				for _, name := range names {
					line++
					r := model.Reference{Type: model.DependencyCalls, Owner: owner, Name: model.NameExpression{Kind: model.NameLiteral, Text: name}, Location: model.SourceLocation{File: files[i].path, StartLine: line, EndLine: line}}
					if owner > 0 {
						r.Scope = []string{inside}
					}
					built[i].Unit.References = append(built[i].Unit.References, r)
					for _, result := range s.call(i, inside, name) {
						want = append(want, fmt.Sprintf("%d %s", line, result))
					}
				}
			}
		}
		for _, result := range s.exportProblems() {
			want = append(want, "0 "+result)
		}

		calls := call(t, sources...)
		var got []string
		for _, d := range calls.Dependencies {
			got = append(got, fmt.Sprintf("%d %s %s", d.Evidence.StartLine, d.Target, d.Resolution))
		}
		for _, d := range calls.Diagnostics {
			// Exports are not in the lines of the calls.
			if strings.HasPrefix(d.Message, "The external name of") {
				d.Location.StartLine = 0
			}
			got = append(got, fmt.Sprintf("%d %s", d.Location.StartLine, d.Code))
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("files %+v\ngot  %q\nwant %q", files, got, want)
		}
	})
}

type simpleResolver []simpleFile

func (s simpleResolver) unit(file int) (prefix string) {
	f := s[file]
	if f.program == "" {
		return "@" + f.path + ":"
	}
	for i, other := range s {
		if i != file && other.program == f.program {
			return f.program + "@" + f.path + ":"
		}
	}
	return f.program + "."
}

// search returns the files in the order of the search. A copybook gives only
// what it includes outside of its own procedures.
func (s simpleResolver) search(file int, visited []int) []int {
	if slices.Contains(visited, file) {
		return visited
	}
	visited = append(visited, file)
	for _, next := range s[file].includes {
		visited = s.search(next, visited)
	}
	return visited
}

// copies returns the files whose names a procedure gets from its own
// directives.
func (s simpleResolver) copies(file int, inside string) (files []int) {
	for _, next := range s[file].copied[inside] {
		files = s.search(next, files)
	}
	return files
}

// find returns the declaration of a name, the file and the procedure that
// contain it. The search has the four steps of the document.
func (s simpleResolver) find(file int, inside, name string) (d simpleDeclaration, at int, in string, ok bool) {
	choose := func(list []simpleDeclaration) bool {
		for _, one := range list {
			if one.name == name && (!ok || one.kind == 'p' || one.kind == 'e') {
				d, ok = one, true
			}
		}
		return ok
	}
	if inside != "" {
		if choose(s[file].inside[inside]) { // 1
			return d, file, inside, true
		}
		for _, next := range s.copies(file, inside) { // 2
			if choose(s[next].names) {
				return d, next, "", true
			}
		}
	}
	for _, next := range s.search(file, nil) { // 3 and 4
		if choose(s[next].names) {
			return d, next, "", true
		}
	}
	return
}

// externalName returns the external name of d, which is used in the given
// file and procedure, or a code.
func (s simpleResolver) externalName(d simpleDeclaration, at int, in string, user int, inside string) (name, code string) {
	if !d.symbol {
		return d.link, ""
	}
	holder, _, _, ok := s.find(at, in, d.link)
	if !ok && at != user && slices.Contains(s.copies(user, inside), at) {
		holder, _, _, ok = s.find(user, inside, d.link)
	}
	if !ok {
		holder, _, _, ok = s.find(user, "", d.link)
	}
	switch {
	case !ok:
		return "", "UNKNOWN_SYMBOL"
	case holder.kind != 'c':
		return "", "DYNAMIC_CALL"
	case holder.link == "" || holder.link == " " || holder.link == "L/" && d.kind == 'P':
		return "", "UNSUPPORTED_SYNTAX"
	case holder.link == "L/B" && d.kind == 'P':
		return "B", ""
	}
	return holder.link, ""
}

func (s simpleResolver) exportProblems() (codes []string) {
	for i, file := range s {
		for _, d := range file.names {
			if d.kind == 'e' {
				if _, code := s.externalName(d, i, d.name, i, ""); code != "" {
					codes = append(codes, code)
				}
			}
		}
	}
	return codes
}

func (s simpleResolver) call(file int, inside, name string) []string {
	d, at, in, ok := s.find(file, inside, name)
	if !ok {
		return []string{"UNKNOWN_SYMBOL"}
	}
	switch d.kind {
	case 'v', 'c':
		return nil
	case 'p', 'e':
		return []string{"procedure:" + s.unit(at) + d.name + " EXACT"}
	}
	link, code := s.externalName(d, at, in, file, inside)
	if code != "" {
		return []string{code}
	}

	var targets, results []string
	if d.kind == 'P' {
		link = strings.ToUpper(link)
		for i, f := range s {
			if f.program == link {
				targets = append(targets, "program:"+strings.TrimRight(s.unit(i), ".:"))
			}
		}
		if link == "QCMDEXC" {
			results = append(results, "DYNAMIC_CALL")
		}
		if targets == nil {
			return append(results, "program:"+link+" EXACT", "UNKNOWN_PROGRAM")
		}
	} else {
		implementations := func(i int, exportedOnly bool) (ids []string) {
			for _, p := range s[i].names {
				own := p.name
				if p.kind == 'e' {
					own, _ = s.externalName(p, i, p.name, i, "")
				}
				if own == link && (p.kind == 'e' || p.kind == 'p' && !exportedOnly) {
					ids = append(ids, "procedure:"+s.unit(i)+p.name)
				}
			}
			return ids
		}
		for _, i := range append(s.copies(file, inside), s.search(file, nil)...) {
			if targets = implementations(i, false); targets != nil {
				break
			}
		}
		if targets == nil {
			for i := range s {
				targets = append(targets, implementations(i, true)...)
			}
		}
		if targets == nil {
			return []string{"procedure:" + link + " EXACT", "UNKNOWN_PROCEDURE"}
		}
	}
	if len(targets) == 1 {
		return append(results, targets[0]+" EXACT")
	}
	slices.SortFunc(targets, cmp.Compare)
	for _, target := range targets {
		results = append(results, target+" AMBIGUOUS")
	}
	return append(results, "AMBIGUOUS_REFERENCE")
}

// FuzzCallSources checks with any source text that all steps fit together. The
// rest is checked by call.
func FuzzCallSources(f *testing.F) {
	f.Add("dcl-pr p extpgm(target) end-pr;\n/copy b.rpgleinc\np(); q(1); r(2);\ndcl-proc q; p(); end-proc;", "dcl-c target 'LIB/A';\ndcl-ds row; r ind dim(5); end-ds;\ndcl-pr s extproc(t.u) end-pr;\ns();")
	f.Add("dcl-proc p export; dcl-pi *n extproc(n) end-pi; p(); end-proc;\ndcl-c n 'x';", "dcl-pr y extproc('x') end-pr;\ny();\n/copy a.rpgle\ndcl-pr run extpgm('QCMDEXC') end-pr;\nrun();")
	f.Add("dcl-proc;\n/copy b.rpgleinc\nend-proc;\np();\ndcl-proc na?me\nexec sql include b;\nq();\nend-proc;\ndcl-proc r; p(); end-proc;", "dcl-pr p extpgm('X') end-pr;\ndcl-proc 5;\n/include a.rpgle\nend-proc;")
	f.Fuzz(func(t *testing.T, first, second string) {
		if len(first)+len(second) < 2000 {
			call(t, source("a.rpgle", first), source("b.rpgleinc", second), source("c/a.rpgle", second))
		}
	})
}
