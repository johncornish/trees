package runner_test

import (
	"testing"

	"trees/graph"
	"trees/runner"
)

func TestRegistryFindRunnerEmpty(t *testing.T) {
	r := runner.NewRegistry()
	if r.FindRunner("main.go") != nil {
		t.Error("expected nil from empty registry")
	}
}

func TestRegistryFindRunnerMatchesRegistered(t *testing.T) {
	r := runner.NewRegistry()
	stub := &stubRunner{name: "go", ext: ".go"}
	r.Register(stub)
	found := r.FindRunner("graph/graph.go")
	if found == nil {
		t.Fatal("expected to find a runner for .go file")
	}
	if found.Name() != "go" {
		t.Errorf("expected runner name %q, got %q", "go", found.Name())
	}
}

func TestRegistryFindRunnerNoMatch(t *testing.T) {
	r := runner.NewRegistry()
	r.Register(&stubRunner{name: "go", ext: ".go"})
	if r.FindRunner("app.ts") != nil {
		t.Error("expected nil when no runner matches")
	}
}

func TestRegistryFirstMatchWins(t *testing.T) {
	r := runner.NewRegistry()
	r.Register(&stubRunner{name: "first", ext: ".go"})
	r.Register(&stubRunner{name: "second", ext: ".go"})
	found := r.FindRunner("main.go")
	if found == nil || found.Name() != "first" {
		t.Error("expected first registered runner to win")
	}
}

// stubRunner is a test double for Runner.
type stubRunner struct {
	name string
	ext  string
}

func (s *stubRunner) Name() string { return s.name }
func (s *stubRunner) Matches(filePath string) bool {
	return len(filePath) >= len(s.ext) && filePath[len(filePath)-len(s.ext):] == s.ext
}
func (s *stubRunner) Run(_, _ string) ([]graph.TestResult, map[string]float64, error) {
	return nil, nil, nil
}
