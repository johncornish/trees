package service

import (
	"path/filepath"

	"trees/graph"
	"trees/runner"
)

type GitContext struct {
	RepoRoot   string
	Slug       string
	CommitHash string
	ModuleName string
}

type Store interface {
	Graph() *graph.Graph
	WithGraph(fn func(*graph.Graph))
	Save() error
}

type CheckResult struct {
	Pkg      string
	Passed   int
	Failed   int
	Coverage float64
}

type CheckService struct {
	Store  Store
	Runner runner.Runner
}

func PackageDirForFile(repoRoot, absFilePath string) string {
	rel, _ := filepath.Rel(repoRoot, absFilePath)
	return filepath.ToSlash(filepath.Dir(rel))
}
func PackageImportPath(moduleName, pkgDir string) string {
	if pkgDir == "." {
		return moduleName
	}
	return moduleName + "/" + pkgDir
}

func (s *CheckService) Check(ctx GitContext, filePath string) (*CheckResult, error) {
	pkgDir := PackageDirForFile(ctx.RepoRoot, filePath)
	results, coverage, err := s.Runner.Run(ctx.RepoRoot, pkgDir)
	if err != nil {
		return nil, err
	}
	pkgImportPath := PackageImportPath(ctx.ModuleName, pkgDir)

	if err := graph.CheckCoveragePresent(&graph.TestRun{Coverage: coverage}, pkgImportPath); err != nil {
		return nil, err
	}

	previousRun := s.Store.Graph().LatestTestRunForPackage(ctx.Slug, pkgImportPath)

	var newRun *graph.TestRun
	s.Store.WithGraph(func(g *graph.Graph) {
		newRun = g.AddTestRun(ctx.Slug, ctx.CommitHash, results, coverage)
	})
	s.Store.Save()

	if err := graph.CheckRedGreenDiscipline(previousRun, newRun); err != nil {
		return nil, err
	}
	if err := graph.CheckCoverageStability(previousRun, newRun, pkgImportPath); err != nil {
		return nil, err
	}

	passed, failed := 0, 0
	for _, r := range results {
		if r.Passed {
			passed++
		} else {
			failed++
		}
	}
	return &CheckResult{Pkg: pkgImportPath, Passed: passed, Failed: failed, Coverage: coverage[pkgImportPath]}, nil
}
