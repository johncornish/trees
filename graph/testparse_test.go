package graph_test

import (
	"strings"
	"testing"

	"trees/graph"
)

func TestParseTestJSON(t *testing.T) {
	// Simulate output from `go test -v -json`
	input := `{"Time":"2024-01-01T00:00:00Z","Action":"run","Package":"trees/graph","Test":"TestFoo"}
{"Time":"2024-01-01T00:00:01Z","Action":"pass","Package":"trees/graph","Test":"TestFoo","Elapsed":0.1}
{"Time":"2024-01-01T00:00:01Z","Action":"run","Package":"trees/graph","Test":"TestBar"}
{"Time":"2024-01-01T00:00:02Z","Action":"fail","Package":"trees/graph","Test":"TestBar","Elapsed":0.2}
{"Time":"2024-01-01T00:00:02Z","Action":"pass","Package":"trees/graph","Elapsed":0.3}
`
	results, err := graph.ParseTestJSON(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected 2 results, got %d", len(results))
	}

	byName := map[string]graph.TestResult{}
	for _, r := range results {
		byName[r.Name] = r
	}

	foo := byName["TestFoo"]
	if foo.Name != "TestFoo" {
		t.Errorf("expected name TestFoo, got %q", foo.Name)
	}
	if foo.Package != "trees/graph" {
		t.Errorf("expected package trees/graph, got %q", foo.Package)
	}
	if !foo.Passed {
		t.Error("expected TestFoo to be passed")
	}

	bar := byName["TestBar"]
	if bar.Name != "TestBar" {
		t.Errorf("expected name TestBar, got %q", bar.Name)
	}
	if bar.Passed {
		t.Error("expected TestBar to be failed")
	}
}

func TestParseTestJSONSkipsPackageLevelEvents(t *testing.T) {
	// Package-level pass/fail (no Test field) should be excluded
	input := `{"Time":"2024-01-01T00:00:00Z","Action":"pass","Package":"trees/graph","Elapsed":1.0}
{"Time":"2024-01-01T00:00:00Z","Action":"fail","Package":"trees/graph","Elapsed":1.0}
`
	results, err := graph.ParseTestJSON(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results (package-level events skipped), got %d", len(results))
	}
}

func TestParseTestJSONSkipsNonLeafActions(t *testing.T) {
	// Only "pass" and "fail" actions for named tests should be included
	input := `{"Time":"2024-01-01T00:00:00Z","Action":"run","Package":"trees/graph","Test":"TestFoo"}
{"Time":"2024-01-01T00:00:00Z","Action":"output","Package":"trees/graph","Test":"TestFoo","Output":"some output\n"}
{"Time":"2024-01-01T00:00:01Z","Action":"pass","Package":"trees/graph","Test":"TestFoo","Elapsed":0.1}
`
	results, err := graph.ParseTestJSON(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}
}

func TestParseTestJSONEmptyInput(t *testing.T) {
	results, err := graph.ParseTestJSON(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results for empty input, got %d", len(results))
	}
}

func TestParseTestJSONInvalidJSON(t *testing.T) {
	input := `not valid json`
	_, err := graph.ParseTestJSON(strings.NewReader(input))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestParseCoverProfile(t *testing.T) {
	// Standard go cover profile format
	input := `mode: set
trees/graph/graph.go:10.1,20.5 3 1
trees/graph/graph.go:25.1,30.5 2 1
trees/graph/graph.go:35.1,40.5 4 0
trees/store/store.go:5.1,15.3 5 1
trees/store/store.go:20.1,25.3 3 0
`
	coverage, err := graph.ParseCoverProfile(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// trees/graph: stmts with count>0: 3+2=5, total: 3+2+4=9 => 5/9 ≈ 0.5556
	graphCov, ok := coverage["trees/graph"]
	if !ok {
		t.Fatal("expected coverage for trees/graph")
	}
	expected := 5.0 / 9.0
	if abs(graphCov-expected) > 0.001 {
		t.Errorf("expected trees/graph coverage ~%.4f, got %.4f", expected, graphCov)
	}

	// trees/store: stmts with count>0: 5, total: 5+3=8 => 5/8 = 0.625
	storeCov, ok := coverage["trees/store"]
	if !ok {
		t.Fatal("expected coverage for trees/store")
	}
	expected = 5.0 / 8.0
	if abs(storeCov-expected) > 0.001 {
		t.Errorf("expected trees/store coverage ~%.4f, got %.4f", expected, storeCov)
	}
}

func TestParseCoverProfileAllCovered(t *testing.T) {
	input := `mode: set
trees/graph/graph.go:10.1,20.5 3 1
trees/graph/graph.go:25.1,30.5 2 1
`
	coverage, err := graph.ParseCoverProfile(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coverage["trees/graph"] != 1.0 {
		t.Errorf("expected 1.0 coverage when all stmts covered, got %f", coverage["trees/graph"])
	}
}

func TestParseCoverProfileNoneCovered(t *testing.T) {
	input := `mode: set
trees/graph/graph.go:10.1,20.5 3 0
trees/graph/graph.go:25.1,30.5 2 0
`
	coverage, err := graph.ParseCoverProfile(strings.NewReader(input))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if coverage["trees/graph"] != 0.0 {
		t.Errorf("expected 0.0 coverage when no stmts covered, got %f", coverage["trees/graph"])
	}
}

func TestParseCoverProfileEmptyInput(t *testing.T) {
	coverage, err := graph.ParseCoverProfile(strings.NewReader(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(coverage) != 0 {
		t.Errorf("expected empty coverage for empty input, got %d entries", len(coverage))
	}
}

func TestParseCoverProfileModeLineOnly(t *testing.T) {
	coverage, err := graph.ParseCoverProfile(strings.NewReader("mode: set\n"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(coverage) != 0 {
		t.Errorf("expected empty coverage for mode-only input, got %d entries", len(coverage))
	}
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
