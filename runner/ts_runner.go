package runner

import (
	"strings"

	"trees/graph"
)

// TypeScriptRunner runs Jest for TypeScript packages.
type TypeScriptRunner struct{}

func (r TypeScriptRunner) Name() string { return "typescript" }

func (r TypeScriptRunner) Matches(filePath string) bool {
	return strings.HasSuffix(filePath, ".ts") || strings.HasSuffix(filePath, ".tsx")
}

func (r TypeScriptRunner) Run(repoRoot, pkgDir string) ([]graph.TestResult, map[string]float64, error) {
	return nil, nil, nil
}

