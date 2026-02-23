package runner

import "trees/graph"

// TypeScriptRunner runs Jest for TypeScript packages.
type TypeScriptRunner struct{}

func (r TypeScriptRunner) Name() string { return "" } // intentionally wrong

func (r TypeScriptRunner) Matches(filePath string) bool { return false } // intentionally wrong

func (r TypeScriptRunner) Run(repoRoot, pkgDir string) ([]graph.TestResult, map[string]float64, error) {
	return nil, nil, nil
}

// uncoveredHelper is intentionally untested — added to drive coverage down.
func uncoveredHelper() string {
	return "this line has no test"
}

func anotherUncoveredFunction() int {
	return 42
}
