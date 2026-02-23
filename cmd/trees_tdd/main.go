package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"trees/graph"
	"trees/store"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: trees-tdd <command> [args]")
		fmt.Fprintln(os.Stderr, "commands: register, check, precheck, install-hooks")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "register":
		if err := cmdRegister(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "[trees-tdd] register error: %v\n", err)
			os.Exit(1)
		}
	case "check":
		if err := cmdCheck(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(2)
		}
	case "precheck":
		if err := cmdPrecheck(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
			os.Exit(2)
		}
	case "install-hooks":
		if err := cmdInstallHooks(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "[trees-tdd] install-hooks error: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		os.Exit(1)
	}
}

func stateFilePath() string {
	if v := os.Getenv("TREES_STATE_FILE"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "~/.trees/state.json"
	}
	return filepath.Join(home, ".trees", "state.json")
}

func cmdRegister(args []string) error {
	fs := flag.NewFlagSet("register", flag.ContinueOnError)
	slug := fs.String("slug", "", "repo slug (auto-detected from git remote if omitted)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	repoRoot, err := detectRepoRoot()
	if err != nil {
		return fmt.Errorf("detecting repo root: %w", err)
	}

	if *slug == "" {
		detected, err := detectRepoSlug(repoRoot)
		if err != nil {
			return fmt.Errorf("detecting repo slug: %w", err)
		}
		*slug = detected
	}

	s, err := store.New(stateFilePath())
	if err != nil {
		return fmt.Errorf("opening state: %w", err)
	}

	s.WithGraph(func(g *graph.Graph) {
		g.RegisterRepo(*slug, repoRoot)
	})

	if err := s.Save(); err != nil {
		return fmt.Errorf("saving state: %w", err)
	}

	fmt.Printf("registered repo %q at %s\n", *slug, repoRoot)
	return nil
}

func cmdCheck(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: trees-tdd check <file-path>")
	}
	filePath := args[0]

	// Only check .go files
	if !strings.HasSuffix(filePath, ".go") {
		return nil
	}

	repoRoot, err := detectRepoRoot()
	if err != nil {
		// Not in a git repo — silently skip
		return nil
	}

	slug, err := detectRepoSlug(repoRoot)
	if err != nil {
		// Can't determine slug — silently skip
		return nil
	}

	s, err := store.New(stateFilePath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "[trees-tdd] warning: could not open state: %v\n", err)
		return nil
	}

	g := s.Graph()
	if g.GetRepo(slug) == nil {
		fmt.Fprintf(os.Stderr, "[trees-tdd] warning: repo %q not registered. Run: trees-tdd register\n", slug)
		return nil
	}

	commitHash, err := detectCommit(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[trees-tdd] warning: could not detect commit: %v\n", err)
		commitHash = "unknown"
	}

	// Resolve file path to absolute, then determine package dir
	absFile := filePath
	if !filepath.IsAbs(absFile) {
		wd, _ := os.Getwd()
		absFile = filepath.Join(wd, absFile)
	}
	pkgDir := packageDirForFile(repoRoot, absFile)

	// Run go test
	coverFile, err := os.CreateTemp("", "trees-tdd-cover-*.out")
	if err != nil {
		return fmt.Errorf("creating temp cover file: %w", err)
	}
	coverFile.Close()
	defer os.Remove(coverFile.Name())

	testTarget := "./" + pkgDir + "/..."
	if pkgDir == "." {
		testTarget = "./..."
	}

	cmd := exec.Command("go", "test", "-v", "-json", "-coverprofile="+coverFile.Name(), testTarget)
	cmd.Dir = repoRoot
	testOut, _ := cmd.Output() // ignore exit code — tests may fail

	results, err := graph.ParseTestJSON(strings.NewReader(string(testOut)))
	if err != nil {
		return fmt.Errorf("parsing test output: %w", err)
	}

	coverData, _ := os.ReadFile(coverFile.Name())
	coverage, err := graph.ParseCoverProfile(strings.NewReader(string(coverData)))
	if err != nil {
		coverage = map[string]float64{}
	}

	// Determine the full package import path for coverage lookup
	moduleName := detectModuleName(repoRoot)
	pkgImportPath := moduleName
	if pkgDir != "." {
		pkgImportPath = moduleName + "/" + pkgDir
	}

	previousRun := s.Graph().LatestTestRunForPackage(slug, pkgImportPath)

	var newRun *graph.TestRun
	s.WithGraph(func(g *graph.Graph) {
		newRun = g.AddTestRun(slug, commitHash, results, coverage)
	})
	if err := s.Save(); err != nil {
		fmt.Fprintf(os.Stderr, "[trees-tdd] warning: could not save state: %v\n", err)
	}

	// Rule 1: Red-green discipline
	if err := graph.CheckRedGreenDiscipline(previousRun, newRun); err != nil {
		return err
	}

	// Rule 2: Coverage stability
	if err := graph.CheckCoverageStability(previousRun, newRun, pkgImportPath); err != nil {
		return err
	}

	passed := 0
	failed := 0
	for _, r := range results {
		if r.Passed {
			passed++
		} else {
			failed++
		}
	}
	cov := coverage[pkgImportPath]
	fmt.Printf("[trees-tdd] %s: %d passed, %d failed, coverage %.1f%%\n",
		pkgDir, passed, failed, cov*100)
	return nil
}

func cmdPrecheck(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: trees-tdd precheck <file-path>")
	}
	filePath := args[0]

	if !strings.HasSuffix(filePath, ".go") {
		return nil
	}

	repoRoot, err := detectRepoRoot()
	if err != nil {
		return nil
	}
	slug, err := detectRepoSlug(repoRoot)
	if err != nil {
		return nil
	}

	s, err := store.New(stateFilePath())
	if err != nil {
		return nil
	}

	if s.Graph().GetRepo(slug) == nil {
		return nil
	}

	violatingPkg := s.Graph().FindViolatingPackage(slug)
	if violatingPkg == "" {
		return nil // no outstanding violation — allow all edits
	}

	absFile := filePath
	if !filepath.IsAbs(absFile) {
		wd, _ := os.Getwd()
		absFile = filepath.Join(wd, filePath)
	}
	pkgDir := packageDirForFile(repoRoot, absFile)
	moduleName := detectModuleName(repoRoot)
	pkgImportPath := moduleName
	if pkgDir != "." {
		pkgImportPath = moduleName + "/" + pkgDir
	}

	if pkgImportPath == violatingPkg {
		return nil // editing the violating package — allowed, this is how you fix it
	}

	// Derive a representative file path for the manual unshackling instruction.
	// Strip module prefix to get the package dir relative to repo root.
	violatingDir := strings.TrimPrefix(violatingPkg, moduleName+"/")
	if violatingDir == moduleName {
		violatingDir = "."
	}

	return fmt.Errorf(
		"[trees-tdd] blocking edit to %s — outstanding TDD violation in %s.\n"+
			"Fix the violation there first (add/restore tests or revert coverage-reducing changes).\n"+
			"If the PostToolUse hook missed recording a clean run, clear it manually:\n"+
			"  trees-tdd check %s/<any-file>.go",
		pkgImportPath, violatingPkg, violatingDir,
	)
}

func detectRepoRoot() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --show-toplevel: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func detectRepoSlug(repoRoot string) (string, error) {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git remote get-url origin: %w", err)
	}
	return parseSlugFromURL(strings.TrimSpace(string(out))), nil
}

// parseSlugFromURL extracts "owner/repo" from git remote URLs.
func parseSlugFromURL(url string) string {
	// Handle SSH: git@github.com:owner/repo.git
	if strings.Contains(url, ":") && !strings.HasPrefix(url, "http") {
		parts := strings.SplitN(url, ":", 2)
		url = parts[1]
	}
	// Strip leading slashes
	url = strings.TrimPrefix(url, "/")
	// Strip trailing .git
	url = strings.TrimSuffix(url, ".git")
	// Take the last two path components
	parts := strings.Split(url, "/")
	if len(parts) >= 2 {
		return parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
	return url
}

func detectCommit(repoRoot string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// packageDirForFile returns the repo-root-relative directory of the file,
// e.g. "graph" for "/repo/graph/graph.go".
func packageDirForFile(repoRoot, absFilePath string) string {
	rel, err := filepath.Rel(repoRoot, absFilePath)
	if err != nil {
		return "."
	}
	dir := filepath.Dir(rel)
	if dir == "." || dir == "" {
		return "."
	}
	return filepath.ToSlash(dir)
}

// detectModuleName reads go.mod to find the module name.
func detectModuleName(repoRoot string) string {
	data, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	if err != nil {
		return "."
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}
	return "."
}
