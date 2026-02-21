package store

import (
	"os"
	"path/filepath"
	"testing"
	"trees/graph"
)

func TestNewStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")

	s, err := New(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s == nil {
		t.Fatal("expected non-nil store")
	}
	if s.Graph() == nil {
		t.Fatal("expected non-nil graph")
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")

	s, _ := New(path)
	var repoSlug string
	s.WithGraph(func(g *graph.Graph) {
		repo := g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
		repoSlug = repo.Slug
		g.AddTestRun(repoSlug, "abc123", []graph.TestResult{
			{Name: "TestFoo", Package: "trees/graph", Passed: true},
		}, map[string]float64{"trees/graph": 0.8})
	})

	if err := s.Save(); err != nil {
		t.Fatalf("save error: %v", err)
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("expected data file to exist")
	}

	s2, err := New(path)
	if err != nil {
		t.Fatalf("load error: %v", err)
	}
	g2 := s2.Graph()

	if len(g2.Repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(g2.Repos))
	}
	if len(g2.TestRuns) != 1 {
		t.Fatalf("expected 1 test run, got %d", len(g2.TestRuns))
	}

	repo := g2.GetRepo(repoSlug)
	if repo == nil {
		t.Fatal("expected to find repo after load")
	}
	if repo.LocalPath != "/home/johncornish/workspace/trees" {
		t.Errorf("expected local path %q, got %q", "/home/johncornish/workspace/trees", repo.LocalPath)
	}

	run := g2.LatestTestRunForRepo(repoSlug)
	if run == nil {
		t.Fatal("expected to find test run after load")
	}
	if run.CommitHash != "abc123" {
		t.Errorf("expected commit hash %q, got %q", "abc123", run.CommitHash)
	}
}

func TestLoadCreatesDirectoryIfNeeded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "subdir", "nested", "data.json")

	s, err := New(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	s.WithGraph(func(g *graph.Graph) {
		g.RegisterRepo("test/repo", "/tmp/test")
	})
	if err := s.Save(); err != nil {
		t.Fatalf("save error: %v", err)
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("expected nested data file to exist")
	}
}

func TestConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	s, _ := New(path)

	s.WithGraph(func(g *graph.Graph) {
		g.RegisterRepo("johncornish/trees", "/home/johncornish/workspace/trees")
	})

	done := make(chan bool, 10)
	for i := 0; i < 10; i++ {
		go func() {
			s.WithGraph(func(g *graph.Graph) {
				g.AddTestRun("johncornish/trees", "abc123", nil, nil)
			})
			done <- true
		}()
	}

	for i := 0; i < 10; i++ {
		<-done
	}

	g := s.Graph()
	if len(g.TestRuns) != 10 {
		t.Errorf("expected 10 test runs, got %d", len(g.TestRuns))
	}
}
