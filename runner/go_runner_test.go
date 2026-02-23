package runner_test

import (
	"testing"

	"trees/runner"
)

func TestGoRunnerMatchesGoFiles(t *testing.T) {
	r := runner.GoRunner{}
	cases := []struct {
		file    string
		matches bool
	}{
		{"main.go", true},
		{"graph/graph.go", true},
		{"app.ts", false},
		{"app.tsx", false},
		{"README.md", false},
		{"", false},
	}
	for _, c := range cases {
		got := r.Matches(c.file)
		if got != c.matches {
			t.Errorf("GoRunner.Matches(%q) = %v, want %v", c.file, got, c.matches)
		}
	}
}

func TestGoRunnerName(t *testing.T) {
	r := runner.GoRunner{}
	if r.Name() != "go" {
		t.Errorf("expected name %q, got %q", "go", r.Name())
	}
}
