package rpgle

import (
	"strings"

	"legacyscope/internal/lexer"
)

// setBranches enters the conditional branch in which each statement starts and
// returns ParsedUnit.Branches. The conditions are not evaluated: only the
// places of the directives count.
func setBranches(statements []statement) []int {
	if branches, fit := matchBranches(statements); fit {
		return branches
	}
	// Nobody knows which directives belong together, so nothing is known about
	// two statements with a directive between them.
	branches := []int{1}
	for i := range statements {
		switch conditionalDirective(statements[i]) {
		case "/if", "/elseif", "/else", "/endif":
			branches = append(branches, len(branches)+1)
		}
		statements[i].Branch = len(branches)
	}
	return branches
}

// matchBranches is setBranches for directives that fit together: every block
// has a start and an end, and /else starts its last branch. Otherwise fit is
// false, and the other results mean nothing.
func matchBranches(statements []statement) (branches []int, fit bool) {
	type block struct {
		around  int // branch around the block
		hasElse bool
	}
	var blocks []block // open ones
	current := 0
	start := func() {
		branches = append(branches, 0)
		current = len(branches)
	}
	for i := range statements {
		word := conditionalDirective(statements[i])
		switch word {
		case "/if":
			blocks = append(blocks, block{around: current})
			start()
		case "/elseif", "/else", "/endif":
			if len(blocks) == 0 {
				return nil, false
			}
			branches[current-1] = len(branches)
			b := &blocks[len(blocks)-1]
			if word == "/endif" {
				current = b.around
				blocks = blocks[:len(blocks)-1]
				break
			}
			if b.hasElse {
				return nil, false
			}
			b.hasElse = word == "/else"
			start()
		}
		statements[i].Branch = current
	}
	return branches, len(blocks) == 0
}

// conditionalDirective returns the word of a conditional directive in lower
// case, or "" for all other statements.
func conditionalDirective(s statement) string {
	if s.Kind != statementDirective {
		return ""
	}
	if word := directiveWord(s.Tokens[0]); conditionalDirectives[word] {
		return word
	}
	return ""
}

// directiveWord returns the first word of a directive in lower case.
func directiveWord(token lexer.Token) string {
	return strings.ToLower(strings.Fields(token.Lexeme)[0])
}

var conditionalDirectives = map[string]bool{
	"/if": true, "/elseif": true, "/else": true, "/endif": true, "/define": true, "/undefine": true, "/eof": true,
}
