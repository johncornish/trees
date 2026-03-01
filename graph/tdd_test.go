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

// -- FindViolatingPackage tests --

func TestFindViolatingPackageNone(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("r/r", "/r")
	g.AddTestRun("r/r", "abc", allGreen("trees/graph"), cov("trees/graph", 0.80))
	g.AddTestRun("r/r", "def", allGreen("trees/graph"), cov("trees/graph", 0.85))

	if pkg := g.FindViolatingPackage("r/r"); pkg != "" {
		t.Errorf("expected no violation, got %q", pkg)
	}
}

func TestFindViolatingPackageCoverageDrop(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("r/r", "/r")
	g.AddTestRun("r/r", "abc", allGreen("trees/runner"), cov("trees/runner", 0.80))
	g.AddTestRun("r/r", "def", allGreen("trees/runner"), cov("trees/runner", 0.60))

	if pkg := g.FindViolatingPackage("r/r"); pkg != "trees/runner" {
		t.Errorf("expected trees/runner, got %q", pkg)
	}
}

func TestFindViolatingPackageDifferentPackagesNoViolation(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("r/r", "/r")
	// graph run, then runner run — different packages, no violation within either
	g.AddTestRun("r/r", "abc", allGreen("trees/graph"), cov("trees/graph", 0.80))
	g.AddTestRun("r/r", "def", allGreen("trees/runner"), cov("trees/runner", 0.75))

	if pkg := g.FindViolatingPackage("r/r"); pkg != "" {
		t.Errorf("expected no violation, got %q", pkg)
	}
}

func TestFindViolatingPackageOnlyOneRun(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("r/r", "/r")
	g.AddTestRun("r/r", "abc", allGreen("trees/runner"), cov("trees/runner", 0.80))

	if pkg := g.FindViolatingPackage("r/r"); pkg != "" {
		t.Errorf("expected no violation with only one run, got %q", pkg)
	}
}

// helpers for building test runs concisely
func allGreen(pkg string) []graph.TestResult {
	return []graph.TestResult{{Name: "TestSomething", Package: pkg, Passed: true}}
}

func cov(pkg string, ratio float64) map[string]float64 {
	return map[string]float64{pkg: ratio}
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

// -- CheckCoveragePresent tests --

func TestCheckCoveragePresentMissing(t *testing.T) {
	run := makeTestRun(nil, map[string]float64{})
	err := graph.CheckCoveragePresent(run, "trees/graph")
	if err == nil {
		t.Error("expected error when package has no coverage in run")
	}
}

func TestCheckCoveragePresentPresent(t *testing.T) {
	run := makeTestRun(nil, map[string]float64{"trees/graph": 0.75})
	err := graph.CheckCoveragePresent(run, "trees/graph")
	if err != nil {
		t.Errorf("expected nil when coverage exists, got %v", err)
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
	// Missing coverage in an all-green previous run is a violation, not a skip.
	prev := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{})
	latest := makeTestRun([]graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
	}, map[string]float64{"trees/graph": 0.8})
	err := graph.CheckCoverageStability(prev, latest, "trees/graph")
	if err == nil {
		t.Error("expected violation when pkg missing from all-green previous run's coverage")
	}
}
