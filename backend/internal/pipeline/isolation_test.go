package pipeline

import (
	"fmt"
	"testing"
)

// callbackProject gives two notices.
var callbackProject = map[string]string{
	"0.rpgle": "\xff", "1.rpgle": "\x00",
	"APP.rpgle": "**FREE\ndcl-pr b extpgm('B');\nend-pr;\nb();\n", "B.rpgle": valid,
}

// ISSUE-057: the settings are read once, before the callback can run.
func TestCallbackCannotChangeTheInput(t *testing.T) {
	root := writeProject(t, callbackProject)
	analyzeWith := func(t *testing.T, name, target *string, notify func(Notice)) string {
		t.Helper()
		result, err := Analyze(root, Options{ProjectName: name, Target: target, OnNotice: notify})
		noError(t, err)
		return write(t, result)
	}
	want := analyzeWith(t, new("demo"), new("program:APP"), nil)

	for _, tt := range []struct{ name, target string }{
		{"changed", "program:APP"}, {"", "program:APP"}, {"\xff", "program:APP"},
		{"demo", "program:B"}, {"demo", "program:MISSING"}, {"demo", ""}, {"demo", "\xff"},
		{"\xff", "\xff"},
	} {
		t.Run(fmt.Sprintf("%q and %q", tt.name, tt.target), func(t *testing.T) {
			name, target := "demo", "program:APP"
			if got := analyzeWith(t, &name, &target, func(Notice) { name, target = tt.name, tt.target }); got != want {
				t.Errorf("got\n%s", got)
			}
		})
	}

	t.Run("every call changes them", func(t *testing.T) {
		name, target, calls := "demo", "program:APP", 0
		got := analyzeWith(t, &name, &target, func(Notice) {
			calls++
			name += "x"
			target = []string{"program:B", "\xff"}[calls-1]
		})
		if got != want || calls != 2 || name != "demoxx" {
			t.Errorf("%d calls, got\n%s", calls, got)
		}
	})
	t.Run("one variable for both", func(t *testing.T) {
		both := "program:APP"
		want := analyzeWith(t, new(both), new(both), nil)
		if got := analyzeWith(t, &both, &both, func(Notice) { both = "program:B" }); got != want {
			t.Errorf("got\n%s", got)
		}
	})
	t.Run("missing values stay missing", func(t *testing.T) {
		options := Options{}
		options.OnNotice = func(Notice) { options.ProjectName, options.Target = new("changed"), new("program:B") }
		result, err := Analyze(root, options)
		noError(t, err)
		if result.Project.Name != nil || result.Impact != nil {
			t.Errorf("got the name %v and the impact %v", result.Project.Name, result.Impact)
		}
	})
	t.Run("another analysis inside", func(t *testing.T) {
		other := writeProject(t, map[string]string{"X.rpgle": valid, "bad.rpgle": "\xff"})
		wantInside, err := Analyze(other, Options{ProjectName: new("inside"), Target: new("program:X")})
		noError(t, err)
		name, target, calls := "demo", "program:APP", 0
		got := analyzeWith(t, &name, &target, func(Notice) {
			name, target = "inside", "program:X"
			inside, err := Analyze(other, Options{ProjectName: &name, Target: &target, OnNotice: func(Notice) { calls++; name, target = "", "" }})
			noError(t, err)
			if write(t, inside) != write(t, wantInside) {
				t.Errorf("inside: got %+v", inside)
			}
		})
		if got != want || calls != 2 {
			t.Errorf("%d calls inside, got\n%s", calls, got)
		}
	})
	t.Run("after the analysis", func(t *testing.T) {
		name, target := "demo", "program:APP"
		result, err := Analyze(root, Options{ProjectName: &name, Target: &target})
		noError(t, err)
		name, target = "\xff", "\xff"
		if got := write(t, result); got != want {
			t.Errorf("got\n%s", got)
		}
		*result.Project.Name = "mine"
		if name != "\xff" {
			t.Error("the result still belongs to the options")
		}
	})
}

// The values are checked as they were at the beginning, too.
func TestCopyOfOptions(t *testing.T) {
	name, target := "a", "b"
	options := Options{ProjectName: &name, Target: &target, AnalyzerVersion: "c", OnNotice: func(Notice) {}}
	got := options.copy()
	if got.ProjectName == options.ProjectName || got.Target == options.Target || *got.ProjectName != "a" || *got.Target != "b" || got.AnalyzerVersion != "c" || got.OnNotice == nil {
		t.Errorf("got %+v", got)
	}
	if got := (Options{}).copy(); got.ProjectName != nil || got.Target != nil || got.OnNotice != nil {
		t.Errorf("got %+v", got)
	}
	if options.ProjectName != &name || options.Target != &target {
		t.Error("the options were changed")
	}
}
