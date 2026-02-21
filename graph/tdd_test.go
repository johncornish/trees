package graph_test

import (
	"testing"
	"time"

	"trees/graph"
)

// helpers to build TestRun values for testing

func makeTestRun(results []graph.TestResult, coverage map[string]float64) *graph.TestRun {
	return &graph.TestRun{
		ID:         "test-id",
		RepoSlug:   "johncornish/trees",
		CommitHash: "abc123",
		RecordedAt: time.Now(),
		Results:    results,
		Coverage:   coverage,
	}
}

// -- CommonParentPackage tests --

func TestCommonParentPackageSingleFile(t *testing.T) {
	got := graph.CommonParentPackage([]string{"graph/graph.go"})
	if got != "graph" {
		t.Errorf("expected %q, got %q", "graph", got)
	}
}

func TestCommonParentPackageSameDir(t *testing.T) {
	got := graph.CommonParentPackage([]string{"graph/graph.go", "graph/git.go"})
	if got != "graph" {
		t.Errorf("expected %q, got %q", "graph", got)
	}
}

func TestCommonParentPackageDifferentDirs(t *testing.T) {
	got := graph.CommonParentPackage([]string{"api/handlers.go", "graph/graph.go"})
	if got != "." {
		t.Errorf("expected %q, got %q", ".", got)
	}
}

func TestCommonParentPackageNestedDirs(t *testing.T) {
	got := graph.CommonParentPackage([]string{"cmd/trees_tdd/main.go", "cmd/trees_cli/main.go"})
	if got != "cmd" {
		t.Errorf("expected %q, got %q", "cmd", got)
	}
}

func TestCommonParentPackageEmpty(t *testing.T) {
	got := graph.CommonParentPackage([]string{})
	if got != "." {
		t.Errorf("expected %q for empty input, got %q", ".", got)
	}
}

func TestCommonParentPackageRootFile(t *testing.T) {
	got := graph.CommonParentPackage([]string{"main.go"})
	if got != "." {
		t.Errorf("expected %q, got %q", ".", got)
	}
}

// -- CheckRedGreenDiscipline tests --

func TestCheckRedGreenDisciplineNoPreviousRun(t *testing.T) {
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, nil)
	err := graph.CheckRedGreenDiscipline(nil, latest)
	if err != nil {
		t.Errorf("expected nil error when no previous run, got %v", err)
	}
}

func TestCheckRedGreenDisciplinePreviousAllGreen(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, nil)
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
		{Name: "TestBar", Package: "trees/graph", Passed: true},
	}, nil)
	err := graph.CheckRedGreenDiscipline(prev, latest)
	if err != nil {
		t.Errorf("expected nil error when previous was all-green (rule skips), got %v", err)
	}
}

func TestCheckRedGreenDisciplineOneTestFixed(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: false},
		{Name: "TestBar", Package: "trees/graph", Passed: true},
	}, nil)
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
		{Name: "TestBar", Package: "trees/graph", Passed: true},
	}, nil)
	err := graph.CheckRedGreenDiscipline(prev, latest)
	if err != nil {
		t.Errorf("expected nil error when exactly one test fixed, got %v", err)
	}
}

func TestCheckRedGreenDisciplineTwoTestsFixed(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: false},
		{Name: "TestBar", Package: "trees/graph", Passed: false},
	}, nil)
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
		{Name: "TestBar", Package: "trees/graph", Passed: true},
	}, nil)
	err := graph.CheckRedGreenDiscipline(prev, latest)
	if err == nil {
		t.Error("expected error when two tests went from failing to passing")
	}
}

func TestCheckRedGreenDisciplineNoTestsFixed(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: false},
		{Name: "TestBar", Package: "trees/graph", Passed: true},
	}, nil)
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: false},
		{Name: "TestBar", Package: "trees/graph", Passed: true},
	}, nil)
	err := graph.CheckRedGreenDiscipline(prev, latest)
	if err != nil {
		t.Errorf("expected nil error when no tests changed, got %v", err)
	}
}

// -- CheckCoverageStability tests --

func TestCheckCoverageStabilityNoPreviousRun(t *testing.T) {
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.8})
	err := graph.CheckCoverageStability(nil, latest, "trees/graph")
	if err != nil {
		t.Errorf("expected nil error when no previous run, got %v", err)
	}
}

func TestCheckCoverageStabilityPreviousHadFailures(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: false},
	}, map[string]float64{"trees/graph": 0.8})
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.5})
	err := graph.CheckCoverageStability(prev, latest, "trees/graph")
	if err != nil {
		t.Errorf("expected nil error when previous had failures (rule skips), got %v", err)
	}
}

func TestCheckCoverageStabilityMaintained(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.8})
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.85})
	err := graph.CheckCoverageStability(prev, latest, "trees/graph")
	if err != nil {
		t.Errorf("expected nil error when coverage increased, got %v", err)
	}
}

func TestCheckCoverageStabilityDropped(t *testing.T) {
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.8})
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.5})
	err := graph.CheckCoverageStability(prev, latest, "trees/graph")
	if err == nil {
		t.Error("expected error when coverage dropped")
	}
}

func TestCheckCoverageStabilityNoPkgInPrevious(t *testing.T) {
	// If pkg not in previous coverage, skip
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{})
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.8})
	err := graph.CheckCoverageStability(prev, latest, "trees/graph")
	if err != nil {
		t.Errorf("expected nil error when pkg not in previous coverage, got %v", err)
	}
}
