package cli

import (
	"errors"
	"testing"
)

func TestParseRequestValues(t *testing.T) {
	const target = "column:CUSTOMERS.CUSTOMER_ID"
	tests := []struct {
		name          string
		args          []string
		acceptsTarget bool
		want          request
	}{
		{"project only", []string{"./project"}, false, request{project: "./project"}},
		{"options after project", []string{"./project", "--name", "demo", "--output", "report.json"}, false,
			request{project: "./project", name: "demo", output: "report.json"}},
		{"options before project", []string{"--output", "report.json", "./project"}, false,
			request{project: "./project", output: "report.json"}},
		{"all impact options", []string{"./project", "--target", target, "--name", "demo", "--output", "impact.json"}, true,
			request{project: "./project", target: target, name: "demo", output: "impact.json"}},
		{"value split at first equals sign only", []string{"./project", "--name=a=b"}, false,
			request{project: "./project", name: "a=b"}},
		{"value with leading dashes", []string{"./project", "--name=--demo"}, false,
			request{project: "./project", name: "--demo"}},
		{"value with spaces and non-ASCII letters", []string{"./données été", "--name", "Entrepôt ERP"}, false,
			request{project: "./données été", name: "Entrepôt ERP"}},
		{"overwrite after output", []string{"./project", "--output", "report.json", "--overwrite"}, false,
			request{project: "./project", output: "report.json", overwrite: true}},
		{"overwrite before output and project", []string{"--overwrite", "./project", "--output=report.json"}, true,
			request{project: "./project", output: "report.json", overwrite: true}},
		{"overwrite as project and as value", []string{"--output=--overwrite", "--", "--overwrite"}, false,
			request{project: "--overwrite", output: "--overwrite"}},
		{"project after separator", []string{"--name", "demo", "--", "--project"}, false,
			request{project: "--project", name: "demo"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.want.target == "" && tt.acceptsTarget {
				tt.args = append(tt.args, "--target", "table:T")
				tt.want.target = "table:T"
			}
			got, err := parseRequest(tt.args, tt.acceptsTarget)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseRequestHelp(t *testing.T) {
	if _, err := parseRequest([]string{"--help"}, false); !errors.Is(err, errHelp) {
		t.Errorf("--help: error = %v, want errHelp", err)
	}
	// After the separator, everything is a project path.
	got, err := parseRequest([]string{"--", "--help"}, false)
	if err != nil || got.project != "--help" {
		t.Errorf("-- --help: got %+v, %v, want project --help", got, err)
	}
}
