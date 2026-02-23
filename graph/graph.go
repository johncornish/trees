package graph

import (
	"crypto/rand"
	"fmt"
	"path/filepath"
	"sort"
	"time"
)

type Repo struct {
	Slug        string    `json:"slug"`
	LocalPath   string    `json:"local_path"`
	LastTestRun time.Time `json:"last_test_run"`
	CreatedAt   time.Time `json:"created_at"`
}

type TestResult struct {
	Name    string `json:"name"`
	Package string `json:"package"`
	Passed  bool   `json:"passed"`
}

type TestRun struct {
	ID         string             `json:"id"`
	RepoSlug   string             `json:"repo_slug"`
	CommitHash string             `json:"commit_hash"`
	RecordedAt time.Time          `json:"recorded_at"`
	Results    []TestResult       `json:"results"`
	Coverage   map[string]float64 `json:"coverage"`
}

type Graph struct {
	Repos    map[string]*Repo    `json:"repos"`
	TestRuns map[string]*TestRun `json:"test_runs"`
}

func New() *Graph {
	return &Graph{
		Repos:    make(map[string]*Repo),
		TestRuns: make(map[string]*TestRun),
	}
}

func (g *Graph) RegisterRepo(slug, localPath string) *Repo {
	if slug == "" {
		return nil
	}
	if localPath == "" || !filepath.IsAbs(localPath) {
		return nil
	}
	repo := &Repo{
		Slug:      slug,
		LocalPath: localPath,
		CreatedAt: time.Now(),
	}
	g.Repos[slug] = repo
	return repo
}

func (g *Graph) GetRepo(slug string) *Repo {
	return g.Repos[slug]
}

func (g *Graph) ListRepos() []*Repo {
	repos := make([]*Repo, 0, len(g.Repos))
	for _, r := range g.Repos {
		repos = append(repos, r)
	}
	return repos
}

func (g *Graph) AddTestRun(repoSlug, commitHash string, results []TestResult, coverage map[string]float64) *TestRun {
	if g.Repos[repoSlug] == nil {
		return nil
	}
	if commitHash == "" {
		return nil
	}
	now := time.Now()
	run := &TestRun{
		ID:         newID(),
		RepoSlug:   repoSlug,
		CommitHash: commitHash,
		RecordedAt: now,
		Results:    results,
		Coverage:   coverage,
	}
	g.TestRuns[run.ID] = run
	g.Repos[repoSlug].LastTestRun = now
	return run
}

func (g *Graph) LatestTestRunForRepo(slug string) *TestRun {
	runs := g.TestRunsForRepo(slug)
	if len(runs) == 0 {
		return nil
	}
	return runs[len(runs)-1]
}

// LatestTestRunForPackage returns the most recent run for the repo that
// contains coverage data for pkg, or nil if no such run exists.
func (g *Graph) LatestTestRunForPackage(slug, pkg string) *TestRun {
	runs := g.TestRunsForPackage(slug, pkg)
	if len(runs) == 0 {
		return nil
	}
	return runs[len(runs)-1]
}

// TestRunsForPackage returns all runs for the repo that have coverage data
// for pkg, sorted ascending by RecordedAt.
func (g *Graph) TestRunsForPackage(slug, pkg string) []*TestRun {
	var runs []*TestRun
	for _, r := range g.TestRunsForRepo(slug) {
		if _, ok := r.Coverage[pkg]; ok {
			runs = append(runs, r)
		}
	}
	return runs
}

func (g *Graph) TestRunsForRepo(slug string) []*TestRun {
	var runs []*TestRun
	for _, r := range g.TestRuns {
		if r.RepoSlug == slug {
			runs = append(runs, r)
		}
	}
	sort.Slice(runs, func(i, j int) bool {
		return runs[i].RecordedAt.Before(runs[j].RecordedAt)
	})
	return runs
}

func newID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("%x", b)
}
