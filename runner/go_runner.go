package runner

import (
	"os"
	"os/exec"
	"strings"

	"trees/graph"
)

// GoRunner runs `go test -v -json` for Go packages.
type GoRunner struct{}

func (r GoRunner) Name() string { return "go" }

func (r GoRunner) Matches(filePath string) bool {
	return strings.HasSuffix(filePath, ".go")
}

func (r GoRunner) Run(repoRoot, pkgDir string) ([]graph.TestResult, map[string]float64, error) {
	coverFile, err := os.CreateTemp("", "trees-tdd-cover-*.out")
	if err != nil {
		return nil, nil, err
	}
	coverFile.Close()
	defer os.Remove(coverFile.Name())

	target := "./" + pkgDir + "/..."
	if pkgDir == "." {
		target = "./..."
	}

	cmd := exec.Command("go", "test", "-v", "-json", "-coverprofile="+coverFile.Name(), target)
	cmd.Dir = repoRoot
	testOut, _ := cmd.Output()

	results, err := graph.ParseTestJSON(strings.NewReader(string(testOut)))
	if err != nil {
		return nil, nil, err
	}

	coverData, _ := os.ReadFile(coverFile.Name())
	coverage, err := graph.ParseCoverProfile(strings.NewReader(string(coverData)))
	if err != nil {
		coverage = map[string]float64{}
	}

	return results, coverage, nil
}
