package impact

import (
	"testing"
)

// If a procedure is affected, its owner is affected in the same way: at the
// same distance and with the same path.
func TestOwners(t *testing.T) {
	for _, tt := range []struct{ name, project, target, want string }{
		{"owner of the target", "procedure:A.P", "procedure:A.P", "program:A 0 []"},
		{"copybook as owner of the target", "1 program:B -> file:c\n2 program:C -> procedure:@c:P", "procedure:@c:P", "file:c 0 []\nprogram:B 1 [1]\nprogram:C 1 [2]"},
		{"callers of the target and of its owner", "2 program:B -> procedure:A.P\n1 program:B -> program:A\n3 program:A -> procedure:A.P", "procedure:A.P", "program:A 0 []\nprogram:B 1 [1]"},
		{"external procedure", "1 procedure:A.P -> procedure:y", "procedure:y", "procedure:A.P 1 [1]\nprogram:A 1 [1]"},
		{"owner on the way", "1 procedure:A.P -> program:T\n2 program:B -> program:A\n3 program:C -> procedure:A.P", "program:T", "procedure:A.P 1 [1]\nprogram:A 1 [1]\nprogram:B 2 [1 2]\nprogram:C 2 [1 3]"},
		{"several procedures of an owner", "3 procedure:A.P -> program:T\n2 procedure:A.Q -> program:T\n4 procedure:A.R -> program:T\n1 program:B -> program:A", "program:T",
			"procedure:A.P 1 [3]\nprocedure:A.Q 1 [2]\nprocedure:A.R 1 [4]\nprogram:A 1 [2]\nprogram:B 2 [2 1]"},
		{"own dependency of the owner is better", "1 program:A -> program:T\n2 procedure:A.P -> program:T", "program:T", "procedure:A.P 1 [2]\nprogram:A 1 [1]"},
		{"procedure is better than its owner", "2 program:A -> program:T\n1 procedure:A.P -> program:T", "program:T", "procedure:A.P 1 [1]\nprogram:A 1 [1]"},
		{"owner is nearer", "1 program:A -> program:T\n2 procedure:A.P -> program:B\n3 program:B -> program:T", "program:T", "program:A 1 [1]\nprogram:B 1 [3]\nprocedure:A.P 2 [3 2]"},
		{"equal paths to the same entity", "1 procedure:A.P -> program:T\n3 program:B -> program:A\n2 program:B -> procedure:A.P", "program:T", "procedure:A.P 1 [1]\nprogram:A 1 [1]\nprogram:B 2 [1 2]"},
		{"equal paths are followed together", "1 procedure:A.P -> program:T\n2 program:B -> program:T\n9 program:C -> procedure:A.P\n8 program:D -> program:A\n7 program:E -> program:B\n5 program:X -> program:D\n4 program:X -> program:C\n3 program:X -> program:E", "program:T",
			"procedure:A.P 1 [1]\nprogram:A 1 [1]\nprogram:B 1 [2]\nprogram:C 2 [1 9]\nprogram:D 2 [1 8]\nprogram:E 2 [2 7]\nprogram:X 3 [1 8 5]"},
		{"other procedures of an affected program", "1 program:A -> program:T\n2 program:B -> procedure:A.P", "program:T", "program:A 1 [1]"},
		{"the target is not its own owner", "1 procedure:A.P -> program:T\n2 program:T -> procedure:A.P\n3 procedure:T.Q -> program:A", "program:T", "procedure:A.P 1 [1]\nprogram:A 1 [1]"},
		{"changed procedures are not affected", "1 procedure:A.P -> procedure:A.Q\n2 program:B -> procedure:A.P", "program:A", "program:B 1 [2]"},
		{"table of a column is not affected", "1 procedure:A.P -> column:T.C\n2 program:B -> table:T", "column:T.C", "procedure:A.P 1 [1]\nprogram:A 1 [1]"},
		{"copybook with a procedure", "1 procedure:@c:P -> table:T\n2 file:d -> file:c\n3 program:A -> file:d", "table:T", "file:c 1 [1]\nprocedure:@c:P 1 [1]\nfile:d 2 [1 2]\nprogram:A 3 [1 2 3]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := describe(analyze(t, build(t, input(tt.project)), tt.target)); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}
