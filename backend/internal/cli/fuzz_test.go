package cli

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// reference is a second, simple implementation of the rules for arguments. It
// first splits them into options and projects and then checks all of them.
func reference(args []string, acceptsTarget bool) (req request, isHelp, isValid bool) {
	var projects []string
	values := map[string][]string{} // by option
	if end := slices.IndexFunc(args, func(arg string) bool { return arg == "--" }); end >= 0 {
		// "--" can only be a separator, because a value cannot start with it.
		projects = args[end+1:]
		args = args[:end]
	}
	var before []string
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		option, value, hasValue := strings.Cut(arg, "=")
		switch {
		case !strings.HasPrefix(arg, "-"):
			before = append(before, arg)
			continue
		case arg == "-h":
			option = "--help"
		case arg == "--help", arg == "--overwrite":
		case option == "--name", option == "--output", option == "--target" && acceptsTarget:
			if !hasValue && len(args) > 0 && !strings.HasPrefix(args[0], "--") {
				value, args = args[0], args[1:]
			}
			if value == "" || !utf8.ValidString(value) {
				return request{}, false, false
			}
		default:
			return request{}, false, false
		}
		values[option] = append(values[option], value)
	}
	projects = append(before, projects...)
	for _, list := range values {
		if len(list) > 1 {
			return request{}, false, false
		}
	}
	first := func(list []string) string { return append(list, "")[0] }
	req = request{first(projects), first(values["--name"]), first(values["--target"]), first(values["--output"]), values["--overwrite"] != nil}
	isHelp = values["--help"] != nil
	isValid = len(projects) <= 1 && !slices.Contains(projects, "") && utf8.ValidString(req.project) &&
		(!req.overwrite || req.output != "") &&
		(isHelp || len(projects) == 1 && (!acceptsTarget || req.target != ""))
	return req, isHelp, isValid
}

func FuzzParseRequest(f *testing.F) {
	for _, args := range []string{
		"", "./project", "./project\x00--name\x00demo\x00--output=r.json\x00--overwrite", "--overwrite\x00--output\x00r.json\x00p",
		"p\x00--target\x00column:T.C", "--\x00--help", "--help\x00--\x00--help", "p\x00--overwrite", "--help\x00--overwrite", "p\x00--overwrite=true\x00--output=x",
		"p\x00--output\x00--overwrite", "p\x00--overwrite\x00--overwrite\x00--output=x", "-h\x00--help", "p\x00--name=a=b\x00--name=--", "p\x00--name\x00-x", "\xff", "p\x00--name=\xff",
		"p\x00\x00q", "--name=", "-", "p\x00--\x00--\x00", "p\x00--output=\xed\xa0\x80\x00-h", "p\x00--name\x00--", "Проект 1\x00--name\x00 ", "--overwrite=\x00--output=x\x00p", "-f\x00p",
	} {
		f.Add(args, true)
		f.Add(args, false)
	}
	f.Fuzz(func(t *testing.T, text string, acceptsTarget bool) {
		args := strings.Split(text, "\x00") // no argument of a process contains NUL
		given := slices.Clone(args)
		got, err := parseRequest(args, acceptsTarget)
		if !slices.Equal(args, given) {
			t.Errorf("%q were changed to %q", given, args)
		}
		want, isHelp, isValid := reference(args, acceptsTarget)
		switch {
		case !isValid:
			if err == nil || errors.Is(err, errHelp) {
				t.Errorf("%q: got %+v and %v, want an error", args, got, err)
			}
			return
		case isHelp:
			if !errors.Is(err, errHelp) {
				t.Errorf("%q: got %v, want help", args, err)
			}
			return
		case err != nil || got != want:
			t.Fatalf("%q: got %+v and %v, want %+v", args, got, err, want)
		}

		// The request can be written in another way with the same meaning.
		var again []string
		if got.overwrite {
			again = append(again, "--overwrite")
		}
		for option, value := range map[string]string{"--output": got.output, "--name": got.name, "--target": got.target} {
			if value != "" {
				again = append(again, option+"="+value)
			}
		}
		if back, err := parseRequest(append(again, "--", got.project), acceptsTarget); err != nil || back != got {
			t.Errorf("%q: got %+v and %v from %q", args, back, err, again)
		}
	})
}
