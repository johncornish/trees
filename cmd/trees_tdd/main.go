package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"trees/graph"
	"trees/runner"
	"trees/service"
	"trees/store"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "usage: trees-tdd <command> [args]")
		fmt.Fprintln(stderr, "commands: register, check, precheck, install-hooks")
		return 1
	}
	switch args[0] {
	case "register":
		if err := cmdRegister(args[1:], stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "[trees-tdd] register error: %v\n", err)
			return 1
		}
	case "check":
		if err := cmdCheck(args[1:], stdout, stderr); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 2
		}
	case "precheck":
		if err := cmdPrecheck(args[1:], stdout, stderr); err != nil {
			fmt.Fprintln(stderr, err.Error())
			return 2
		}
	case "install-hooks":
		if err := cmdInstallHooks(args[1:], stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "[trees-tdd] install-hooks error: %v\n", err)
			return 1
		}
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		return 1
	}
	return 0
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

func cmdRegister(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("register", flag.ContinueOnError)
	fs.SetOutput(stderr)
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

	fmt.Fprintf(stdout, "registered repo %q at %s\n", *slug, repoRoot)
	return nil
}

func cmdCheck(args []string, stdout, stderr io.Writer) error {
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
		fmt.Fprintf(stderr, "[trees-tdd] warning: could not open state: %v\n", err)
		return nil
	}

	if s.Graph().GetRepo(slug) == nil {
		fmt.Fprintf(stderr, "[trees-tdd] warning: repo %q not registered. Run: trees-tdd register\n", slug)
		return nil
	}

	commitHash, err := detectCommit(repoRoot)
	if err != nil {
		fmt.Fprintf(stderr, "[trees-tdd] warning: could not detect commit: %v\n", err)
		commitHash = "unknown"
	}

	// Resolve file path to absolute
	absFile := filePath
	if !filepath.IsAbs(absFile) {
		wd, _ := os.Getwd()
		absFile = filepath.Join(wd, absFile)
	}

	moduleName := detectModuleName(repoRoot)
	ctx := service.GitContext{
		RepoRoot:   repoRoot,
		Slug:       slug,
		CommitHash: commitHash,
		ModuleName: moduleName,
	}

	reg := runner.NewRegistry()
	reg.Register(runner.GoRunner{})
	r := reg.FindRunner(absFile)
	if r == nil {
		return nil // no runner for this file type
	}

	svc := &service.CheckService{Store: s, Runner: r}
	result, err := svc.Check(ctx, absFile)
	if err != nil {
		return err
	}

	pkgDir := service.PackageDirForFile(repoRoot, absFile)
	fmt.Fprintf(stdout, "[trees-tdd] %s: %d passed, %d failed, coverage %.1f%%\n",
		pkgDir, result.Passed, result.Failed, result.Coverage*100)
	return nil
}

func cmdPrecheck(args []string, stdout, stderr io.Writer) error {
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
	moduleName := detectModuleName(repoRoot)
	pkgDir := service.PackageDirForFile(repoRoot, absFile)
	pkgImportPath := service.PackageImportPath(moduleName, pkgDir)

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
