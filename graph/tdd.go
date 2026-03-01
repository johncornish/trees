package graph

import (
	"fmt"
	"path/filepath"
	"strings"
)

// CommonParentPackage returns the longest common directory prefix
// of repo-root-relative .go file paths, as a Go package dir path.
// ["graph/graph.go","graph/git.go"] -> "graph"
// ["api/handlers.go","graph/graph.go"] -> "."
func CommonParentPackage(files []string) string {
	if len(files) == 0 {
		return "."
	}

	dirs := make([]string, len(files))
	for i, f := range files {
		dirs[i] = filepath.Dir(f)
	}

	common := dirs[0]
	for _, d := range dirs[1:] {
		common = commonPrefix(common, d)
	}

	if common == "" || common == "." {
		return "."
	}
	return common
}

// commonPrefix returns the longest common directory prefix of two slash-separated paths.
func commonPrefix(a, b string) string {
	aParts := strings.Split(filepath.ToSlash(a), "/")
	bParts := strings.Split(filepath.ToSlash(b), "/")

	var common []string
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		if aParts[i] == bParts[i] {
			common = append(common, aParts[i])
		} else {
			break
		}
	}
	if len(common) == 0 {
		return "."
	}
	return strings.Join(common, "/")
}

// FindViolatingPackage scans all packages ever tested for the repo and
// returns the import path of the most recently violated one, or "" if none.
// A package is "violating" if its latest two runs fail CheckRedGreenDiscipline
// or CheckCoverageStability.
func (g *Graph) FindViolatingPackage(slug string) string {
	// Collect every package seen across all runs.
	packages := map[string]bool{}
	for _, r := range g.TestRunsForRepo(slug) {
		for pkg := range r.Coverage {
			packages[pkg] = true
		}
	}

	var latestViolation TestRun
	violatingPkg := ""

	for pkg := range packages {
		runs := g.TestRunsForPackage(slug, pkg)
		if len(runs) < 2 {
			continue
		}
		prev := runs[len(runs)-2]
		latest := runs[len(runs)-1]
		if CheckRedGreenDiscipline(prev, latest) != nil ||
			CheckCoverageStability(prev, latest, pkg) != nil {
			if violatingPkg == "" || latest.RecordedAt.After(latestViolation.RecordedAt) {
				latestViolation = *latest
				violatingPkg = pkg
			}
		}
	}
	return violatingPkg
}

// CheckRedGreenDiscipline implements Rule 1.
// If previousRun had any failures, count tests that went failing->passing.
// Return error if more than one test transitioned.
// If previousRun is nil or had no failures: skip (return nil).
func CheckRedGreenDiscipline(previousRun, latestRun *TestRun) error {
	if previousRun == nil {
		return nil
	}

	// Collect failing tests from previous run
	prevFailing := map[string]bool{}
	for _, r := range previousRun.Results {
		if !r.Passed {
			prevFailing[r.Package+"/"+r.Name] = true
		}
	}
	if len(prevFailing) == 0 {
		// Previous run was all-green: skip
		return nil
	}

	// Count how many previously-failing tests now pass
	var transitioned []TestResult
	for _, r := range latestRun.Results {
		key := r.Package + "/" + r.Name
		if prevFailing[key] && r.Passed {
			transitioned = append(transitioned, r)
		}
	}

	if len(transitioned) > 1 {
		names := make([]string, len(transitioned))
		for i, r := range transitioned {
			names[i] = fmt.Sprintf("%s (%s)", r.Name, r.Package)
		}
		return fmt.Errorf(
			"[trees-tdd] TDD violation: %d tests went from failing to passing (only 1 allowed per edit).\nTests that changed: %s\nMake only one test pass at a time. Consider reverting to fix only %s first.",
			len(transitioned),
			strings.Join(names, ", "),
			transitioned[0].Name,
		)
	}
	return nil
}

// CheckCoveragePresent returns an error if run has no coverage data for pkg.
func CheckCoveragePresent(run *TestRun, pkg string) error {
	if _, ok := run.Coverage[pkg]; !ok {
		return fmt.Errorf(
			"[trees-tdd] TDD violation: no coverage recorded for %s.\nEnsure tests exist and the package is compiled.",
			pkg,
		)
	}
	return nil
}

// CheckCoverageStability implements Rule 2.
// If previousRun was all-green, check coverage[pkg] has not decreased.
// If previousRun is nil or had failures: skip (return nil).
// pkg: Go import path for the common parent package (e.g. "trees/graph").
func CheckCoverageStability(previousRun, latestRun *TestRun, pkg string) error {
	if previousRun == nil {
		return nil
	}

	// Check if previous run had any failures
	for _, r := range previousRun.Results {
		if !r.Passed {
			return nil
		}
	}

	prevCov, ok := previousRun.Coverage[pkg]
	if !ok {
		return fmt.Errorf(
			"[trees-tdd] TDD violation: no coverage recorded for %s in the previous run.\nRun tests with coverage before editing this package.",
			pkg,
		)
	}

	latestCov := latestRun.Coverage[pkg]
	if latestCov < prevCov {
		return fmt.Errorf(
			"[trees-tdd] TDD violation: coverage for %s dropped from %.1f%% to %.1f%%.\nWhen all tests are passing, edits must not reduce coverage.\nConsider adding tests or reverting unneeded deletions.",
			pkg,
			prevCov*100,
			latestCov*100,
		)
	}
	return nil
}
