package cli

import (
	"errors"
	"fmt"
	"strings"
)

// errHelp reports that the user asked for help instead of running a command.
var errHelp = errors.New("help requested")

// request holds the validated arguments of analyze or impact. Options that
// were not given are empty.
type request struct {
	project string
	name    string
	target  string
	output  string
}

// parseRequest parses the arguments after the command name. The flag package
// is not used because it stops at the first argument that is not a flag, while
// the documented syntax puts options after the project.
//
// A request for help is reported as errHelp. It makes required arguments
// optional, but the arguments that are given must still be valid.
func parseRequest(args []string, acceptsTarget bool) (request, error) {
	var req request
	options := map[string]*string{
		"--name":   &req.name,
		"--output": &req.output,
	}
	if acceptsTarget {
		options["--target"] = &req.target
	}

	help := false
	onlyProject := false // set by "--"
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if onlyProject || !strings.HasPrefix(arg, "-") {
			if req.project != "" {
				return request{}, fmt.Errorf("unexpected argument '%s'", arg)
			}
			if arg == "" {
				return request{}, errors.New("argument <project> is empty")
			}
			req.project = arg
			continue
		}
		switch arg {
		case "--":
			onlyProject = true
			continue
		case "-h", "--help":
			if help {
				return request{}, errors.New("option '--help' is given more than once")
			}
			help = true
			continue
		}

		option, value, hasValue := strings.Cut(arg, "=")
		field, known := options[option]
		if !known {
			return request{}, fmt.Errorf("unknown option '%s'", option)
		}
		if !hasValue && i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
			i++
			value = args[i]
		}
		if value == "" {
			return request{}, fmt.Errorf("option '%s' needs a value", option)
		}
		if *field != "" {
			return request{}, fmt.Errorf("option '%s' is given more than once", option)
		}
		*field = value
	}

	if help {
		return request{}, errHelp
	}
	if req.project == "" {
		return request{}, errors.New("missing argument <project>")
	}
	if acceptsTarget && req.target == "" {
		return request{}, errors.New("missing option --target")
	}
	return req, nil
}
