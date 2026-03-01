package service_test

import (
	"errors"
	"path/filepath"
	"testing"

	"trees/graph"
	"trees/service"
	"trees/store"
)

// fakeRunner is a test double for runner.Runner.
type fakeRunner struct {
	results  []graph.TestResult
	coverage map[string]float64
	err      error
}

func (f *fakeRunner) Name() string                   { return "fake" }
func (f *fakeRunner) Matches(_ string) bool          { return true }
func (f *fakeRunner) Run(_, _ string) ([]graph.TestResult, map[string]float64, error) {
	return f.results, f.coverage, f.err
}

func makeStore(t *testing.T, slug, repoRoot string) *store.Store {
	t.Helper()
	s, err := store.New(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	s.WithGraph(func(g *graph.Graph) {
		g.RegisterRepo(slug, repoRoot)
	})
	return s
}

func makeCtx(repoRoot, slug string) service.GitContext {
	return service.GitContext{
		RepoRoot:   repoRoot,
		Slug:       slug,
		CommitHash: "abc123",
		ModuleName: "trees",
	}
}

// (E) Exceptional: two failing tests fixed in one edit → red-green violation
func TestCheckRedGreenViolation(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	const pkgPath = "trees/graph"
	s.WithGraph(func(g *graph.Graph) {
		g.AddTestRun(slug, "prev-commit", []graph.TestResult{
			{Name: "TestFoo", Package: pkgPath, Passed: false},
			{Name: "TestBar", Package: pkgPath, Passed: false},
		}, map[string]float64{pkgPath: 0.50})
	})

	r := &fakeRunner{
		results: []graph.TestResult{
			{Name: "TestFoo", Package: pkgPath, Passed: true},
			{Name: "TestBar", Package: pkgPath, Passed: true},
		},
		coverage: map[string]float64{pkgPath: 0.80},
	}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	_, err := svc.Check(makeCtx(repoRoot, slug), filePath)
	if err == nil {
		t.Error("expected error when two tests fixed in one edit")
	}
}

// (E) Exceptional: coverage present but for a different package → error (Req 1)
func TestCheckCoverageMissingForPackage(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	r := &fakeRunner{
		results:  []graph.TestResult{{Name: "TestFoo", Package: "trees/graph", Passed: true}},
		coverage: map[string]float64{"trees/other": 0.80}, // coverage exists, but wrong package
	}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	_, err := svc.Check(makeCtx(repoRoot, slug), filePath)
	if err == nil {
		t.Error("expected error when coverage missing for the checked package")
	}
}

// (E) Exceptional: no coverage recorded → error (Req 1)
func TestCheckNoCoverage(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	r := &fakeRunner{
		results:  []graph.TestResult{{Name: "TestFoo", Package: "trees/graph", Passed: true}},
		coverage: map[string]float64{},
	}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	_, err := svc.Check(makeCtx(repoRoot, slug), filePath)
	if err == nil {
		t.Error("expected error when no coverage recorded for package")
	}
}

// (E) Exceptional: coverage drop from seeded previous run → error (Req 4)
func TestCheckCoverageDrop(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	const pkgPath = "trees/graph"
	// Seed an all-green previous run with 80% coverage
	s.WithGraph(func(g *graph.Graph) {
		g.AddTestRun(slug, "prev-commit", []graph.TestResult{
			{Name: "TestFoo", Package: pkgPath, Passed: true},
		}, map[string]float64{pkgPath: 0.80})
	})

	r := &fakeRunner{
		results:  []graph.TestResult{{Name: "TestFoo", Package: pkgPath, Passed: true}},
		coverage: map[string]float64{pkgPath: 0.50}, // coverage drop
	}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	_, err := svc.Check(makeCtx(repoRoot, slug), filePath)
	if err == nil {
		t.Error("expected error when coverage dropped from previous all-green run")
	}
}

// (D) Degenerate: runner returns error → Check propagates it
func TestCheckRunnerError(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	r := &fakeRunner{err: errors.New("runner failed")}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	_, err := svc.Check(makeCtx(repoRoot, slug), filePath)
	if err == nil {
		t.Error("expected error when runner fails")
	}
}

// (A) Ancillary: successful Check persists the run to the store
func TestCheckPersistsRun(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	const pkgPath = "trees/graph"
	r := &fakeRunner{
		results:  []graph.TestResult{{Name: "TestFoo", Package: pkgPath, Passed: true}},
		coverage: map[string]float64{pkgPath: 0.80},
	}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	if _, err := svc.Check(makeCtx(repoRoot, slug), filePath); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if run := s.Graph().LatestTestRunForPackage(slug, pkgPath); run == nil {
		t.Error("expected run to be persisted in store after Check")
	}
}

// (H) Happy path: good results + coverage → CheckResult with correct counts
func TestCheckHappyPath(t *testing.T) {
	repoRoot := t.TempDir()
	slug := "test/repo"
	s := makeStore(t, slug, repoRoot)

	const pkgPath = "trees/graph"
	r := &fakeRunner{
		results: []graph.TestResult{
			{Name: "TestFoo", Package: pkgPath, Passed: true},
			{Name: "TestBar", Package: pkgPath, Passed: false},
		},
		coverage: map[string]float64{pkgPath: 0.80},
	}

	svc := &service.CheckService{Store: s, Runner: r}
	filePath := filepath.Join(repoRoot, "graph", "graph.go")

	result, err := svc.Check(makeCtx(repoRoot, slug), filePath)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if result.Passed != 1 {
		t.Errorf("expected 1 passed, got %d", result.Passed)
	}
	if result.Failed != 1 {
		t.Errorf("expected 1 failed, got %d", result.Failed)
	}
	if result.Coverage != 0.80 {
		t.Errorf("expected coverage 0.80, got %f", result.Coverage)
	}
}
