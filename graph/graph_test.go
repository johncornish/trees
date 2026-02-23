package graph_test

import (
	"testing"
	"time"

	"trees/graph"
)

func TestNewGraph(t *testing.T) {
	g := graph.New()
	if g == nil {
		t.Fatal("New() returned nil")
	}
	if len(g.Repos) != 0 {
		t.Errorf("expected empty Repos, got %d", len(g.Repos))
	}
	if len(g.TestRuns) != 0 {
		t.Errorf("expected empty TestRuns, got %d", len(g.TestRuns))
	}
}

func TestRegisterRepo(t *testing.T) {
	g := graph.New()
	repo := g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
	if repo == nil {
		t.Fatal("RegisterRepo returned nil for valid inputs")
	}
	if repo.Slug != "johncornish/trees" {
		t.Errorf("expected slug %q, got %q", "johncornish/trees", repo.Slug)
	}
	if repo.LocalPath != "/home/johncornish/workspace/trees" {
		t.Errorf("expected localPath %q, got %q", "/home/johncornish/workspace/trees", repo.LocalPath)
	}
	if repo.CreatedAt.IsZero() {
		t.Error("expected CreatedAt to be set")
	}
	if !repo.LastTestRun.IsZero() {
		t.Error("expected LastTestRun to be zero initially")
	}
}

func TestRegisterRepoRequiresNonEmptySlug(t *testing.T) {
	g := graph.New()
	repo := g.RegisterRepo("", "/home/johncornish/workspace/trees")
	if repo != nil {
		t.Error("RegisterRepo should return nil for empty slug")
	}
}

func TestRegisterRepoRequiresAbsolutePath(t *testing.T) {
	g := graph.New()
	repo := g.RegisterRepo("johncornish/trees", "relative/path")
	if repo != nil {
		t.Error("RegisterRepo should return nil for relative path")
	}
}

func TestRegisterRepoRequiresNonEmptyPath(t *testing.T) {
	g := graph.New()
	repo := g.RegisterRepo("johncornish/trees", "")
	if repo != nil {
		t.Error("RegisterRepo should return nil for empty path")
	}
}

func TestGetRepo(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
	repo := g.GetRepo("johncornish/trees")
	if repo == nil {
		t.Fatal("GetRepo returned nil for registered repo")
	}
	if repo.Slug != "johncornish/trees" {
		t.Errorf("expected slug %q, got %q", "johncornish/trees", repo.Slug)
	}
}

func TestGetRepoNotFound(t *testing.T) {
	g := graph.New()
	repo := g.GetRepo("nonexistent/repo")
	if repo != nil {
		t.Error("GetRepo should return nil for unregistered repo")
	}
}

func TestListRepos(t *testing.T) {
	g := graph.New()
	repos := g.ListRepos()
	if len(repos) != 0 {
		t.Errorf("expected empty list, got %d repos", len(repos))
	}

	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
	g.RegisterRepo("johncornish/other", "/home/johncornish/workspace/other")
	repos = g.ListRepos()
	if len(repos) != 2 {
		t.Errorf("expected 2 repos, got %d", len(repos))
	}
}

func TestAddTestRun(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	results := []graph.TestResult{
		{Name: "TestFoo", Package: "trees/graph", Passed: true},
		{Name: "TestBar", Package: "trees/graph", Passed: false},
	}
	coverage := map[string]float64{"trees/graph": 0.75}

	run := g.AddTestRun("johncornish/trees", "abc123", results, coverage)
	if run == nil {
		t.Fatal("AddTestRun returned nil for valid inputs")
	}
	if run.ID == "" {
		t.Error("expected non-empty ID")
	}
	if run.RepoSlug != "johncornish/trees" {
		t.Errorf("expected repo slug %q, got %q", "johncornish/trees", run.RepoSlug)
	}
	if run.CommitHash != "abc123" {
		t.Errorf("expected commit %q, got %q", "abc123", run.CommitHash)
	}
	if run.RecordedAt.IsZero() {
		t.Error("expected RecordedAt to be set")
	}
	if len(run.Results) != 2 {
		t.Errorf("expected 2 results, got %d", len(run.Results))
	}
	if run.Coverage["trees/graph"] != 0.75 {
		t.Errorf("expected coverage 0.75, got %f", run.Coverage["trees/graph"])
	}
}

func TestAddTestRunRequiresRegisteredRepo(t *testing.T) {
	g := graph.New()
	run := g.AddTestRun("nonexistent/repo", "abc123", nil, nil)
	if run != nil {
		t.Error("AddTestRun should return nil for unregistered repo")
	}
}

func TestAddTestRunRequiresNonEmptyCommit(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
	run := g.AddTestRun("johncornish/trees", "", nil, nil)
	if run != nil {
		t.Error("AddTestRun should return nil for empty commit hash")
	}
}

func TestAddTestRunUpdatesRepoLastTestRun(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	before := time.Now()
	g.AddTestRun("johncornish/trees", "abc123", nil, nil)
	after := time.Now()

	repo := g.GetRepo("johncornish/trees")
	if repo.LastTestRun.Before(before) || repo.LastTestRun.After(after) {
		t.Error("LastTestRun not updated correctly after AddTestRun")
	}
}

func TestLatestTestRunForRepo(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	latest := g.LatestTestRunForRepo("johncornish/trees")
	if latest != nil {
		t.Error("expected nil for repo with no test runs")
	}

	g.AddTestRun("johncornish/trees", "abc123", nil, nil)
	run2 := g.AddTestRun("johncornish/trees", "def456", nil, nil)

	latest = g.LatestTestRunForRepo("johncornish/trees")
	if latest == nil {
		t.Fatal("expected non-nil latest test run")
	}
	if latest.ID != run2.ID {
		t.Errorf("expected latest run ID %q, got %q", run2.ID, latest.ID)
	}
}

func TestLatestTestRunForRepoNotFound(t *testing.T) {
	g := graph.New()
	latest := g.LatestTestRunForRepo("nonexistent/repo")
	if latest != nil {
		t.Error("expected nil for unregistered repo")
	}
}

func TestTestRunsForRepo(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	runs := g.TestRunsForRepo("johncornish/trees")
	if len(runs) != 0 {
		t.Errorf("expected empty list, got %d runs", len(runs))
	}

	run1 := g.AddTestRun("johncornish/trees", "abc123", nil, nil)
	run2 := g.AddTestRun("johncornish/trees", "def456", nil, nil)

	runs = g.TestRunsForRepo("johncornish/trees")
	if len(runs) != 2 {
		t.Errorf("expected 2 runs, got %d", len(runs))
	}
	// Should be sorted ascending by RecordedAt
	if runs[0].ID != run1.ID {
		t.Errorf("expected first run ID %q, got %q", run1.ID, runs[0].ID)
	}
	if runs[1].ID != run2.ID {
		t.Errorf("expected second run ID %q, got %q", run2.ID, runs[1].ID)
	}
}

func TestTestRunsForRepoNotFound(t *testing.T) {
	g := graph.New()
	runs := g.TestRunsForRepo("nonexistent/repo")
	if len(runs) != 0 {
		t.Errorf("expected empty list for unregistered repo, got %d", len(runs))
	}
}

func TestLatestTestRunForPackageIgnoresRunsWithoutPackageCoverage(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	// Simulate the bug: a prior run that only tested trees/graph, not trees/runner.
	// LatestTestRunForRepo would return this run, causing CheckCoverageStability to
	// silently skip because coverage["trees/runner"] is absent.
	g.AddTestRun("johncornish/trees", "abc123",
		[]graph.TestResult{{Name: "TestFoo", Package: "trees/graph", Passed: true}},
		map[string]float64{"trees/graph": 0.80},
	)

	// No run has data for trees/runner, so the package-aware lookup must return nil.
	got := g.LatestTestRunForPackage("johncornish/trees", "trees/runner")
	if got != nil {
		t.Error("expected nil when no run has coverage for the package")
	}
}

func TestLatestTestRunForPackageReturnsCorrectRun(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	// Graph-only run (should be ignored for runner queries).
	g.AddTestRun("johncornish/trees", "abc123",
		[]graph.TestResult{{Name: "TestFoo", Package: "trees/graph", Passed: true}},
		map[string]float64{"trees/graph": 0.80},
	)
	// Runner run — this is the one that should be returned.
	run2 := g.AddTestRun("johncornish/trees", "def456",
		[]graph.TestResult{{Name: "TestBar", Package: "trees/runner", Passed: true}},
		map[string]float64{"trees/runner": 0.75},
	)

	got := g.LatestTestRunForPackage("johncornish/trees", "trees/runner")
	if got == nil {
		t.Fatal("expected non-nil run for trees/runner")
	}
	if got.ID != run2.ID {
		t.Errorf("expected run2 (ID %q), got %q", run2.ID, got.ID)
	}
}

func TestLatestTestRunForPackageReturnsNewest(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	g.AddTestRun("johncornish/trees", "abc123", nil,
		map[string]float64{"trees/runner": 0.80},
	)
	run2 := g.AddTestRun("johncornish/trees", "def456", nil,
		map[string]float64{"trees/runner": 0.75},
	)

	got := g.LatestTestRunForPackage("johncornish/trees", "trees/runner")
	if got == nil || got.ID != run2.ID {
		t.Errorf("expected newest run (ID %q), got %v", run2.ID, got)
	}
}

func TestTestRunsForPackageReturnsOnlyRunsWithCoverage(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	// Run with only graph coverage — must not appear in runner results.
	g.AddTestRun("johncornish/trees", "abc123", nil,
		map[string]float64{"trees/graph": 0.80},
	)
	run2 := g.AddTestRun("johncornish/trees", "def456", nil,
		map[string]float64{"trees/runner": 0.75},
	)
	run3 := g.AddTestRun("johncornish/trees", "ghi789", nil,
		map[string]float64{"trees/runner": 0.70},
	)

	runs := g.TestRunsForPackage("johncornish/trees", "trees/runner")
	if len(runs) != 2 {
		t.Fatalf("expected 2 runs for trees/runner, got %d", len(runs))
	}
	if runs[0].ID != run2.ID || runs[1].ID != run3.ID {
		t.Error("runs not in ascending order or wrong runs returned")
	}
}

func TestTestRunsForPackageEmpty(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")

	runs := g.TestRunsForPackage("johncornish/trees", "trees/runner")
	if len(runs) != 0 {
		t.Errorf("expected empty, got %d", len(runs))
	}
}

func TestTestRunsForRepoOnlyReturnsMatchingRepo(t *testing.T) {
	g := graph.New()
	g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
	g.RegisterRepo("johncornish/other", "/home/johncornish/workspace/other")

	g.AddTestRun("johncornish/trees", "abc123", nil, nil)
	g.AddTestRun("johncornish/other", "def456", nil, nil)

	runs := g.TestRunsForRepo("johncornish/trees")
	if len(runs) != 1 {
		t.Errorf("expected 1 run for trees, got %d", len(runs))
	}
	if runs[0].RepoSlug != "johncornish/trees" {
		t.Errorf("unexpected repo slug %q", runs[0].RepoSlug)
	}
}
