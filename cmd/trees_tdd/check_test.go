package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mustRun runs a command in dir and fatals the test on failure.
func mustRun(t *testing.T, dir string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v failed: %s", name, args, out)
	}
}

// withDir changes the working directory for the duration of the test.
// Tests using this must not be run in parallel.
func withDir(t *testing.T, dir string) {
	t.Helper()
	orig, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir to %s: %v", dir, err)
	}
	t.Cleanup(func() { os.Chdir(orig) })
}

// runInProc calls run() in-process with captured stdout/stderr and a scoped state file.
func runInProc(t *testing.T, stateFile string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var outBuf, errBuf bytes.Buffer
	t.Setenv("TREES_STATE_FILE", stateFile)
	code = run(args, &outBuf, &errBuf)
	return outBuf.String(), errBuf.String(), code
}

// setupTestRepo creates a minimal Go project inside a git repo with one
// passing test at 100% coverage. Returns the project dir and a state file path.
func setupTestRepo(t *testing.T) (proj, stateFile string) {
	t.Helper()
	proj = t.TempDir()

	mustRun(t, proj, "git", "init")
	mustRun(t, proj, "git", "remote", "add", "origin", "git@github.com:test/repo.git")
	mustRun(t, proj, "git", "config", "user.email", "test@test.com")
	mustRun(t, proj, "git", "config", "user.name", "Test")

	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(proj, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	write("go.mod", "module testproject\n\ngo 1.22\n")
	write("mypkg/mypkg.go", "package mypkg\n\nfunc Add(a, b int) int { return a + b }\n")
	write("mypkg/mypkg_test.go", `package mypkg

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Error("expected 3")
	}
}
`)
	mustRun(t, proj, "git", "add", ".")
	mustRun(t, proj, "git", "commit", "-m", "init")

	stateFile = filepath.Join(t.TempDir(), "state.json")
	return
}

// (H) Happy path — exact output format matches spec.
func TestCheckOutputFormat(t *testing.T) {
	proj, stateFile := setupTestRepo(t)
	withDir(t, proj)

	if _, _, code := runInProc(t, stateFile, "register"); code != 0 {
		t.Fatal("register failed")
	}

	stdout, _, code := runInProc(t, stateFile, "check", "mypkg/mypkg.go")
	if code != 0 {
		t.Fatalf("check failed with code %d", code)
	}
	want := "[trees-tdd] mypkg: 1 passed, 0 failed, coverage 100.0%\n"
	if stdout != want {
		t.Errorf("expected stdout %q, got %q", want, stdout)
	}
}

// (A) Ancillary — relative path produces the same output as absolute path.
func TestCheckRelativePath(t *testing.T) {
	proj, stateFile := setupTestRepo(t)
	withDir(t, proj)

	runInProc(t, stateFile, "register")

	stdout1, _, code1 := runInProc(t, stateFile, "check", "mypkg/mypkg.go")
	if code1 != 0 {
		t.Fatalf("relative path check failed with code %d", code1)
	}

	// Reset state so both calls start from the same (no previous run) baseline.
	os.Remove(stateFile)
	runInProc(t, stateFile, "register")

	stdout2, _, code2 := runInProc(t, stateFile, "check", filepath.Join(proj, "mypkg", "mypkg.go"))
	if code2 != 0 {
		t.Fatalf("absolute path check failed with code %d", code2)
	}

	if stdout1 != stdout2 {
		t.Errorf("relative path output %q differs from absolute %q", stdout1, stdout2)
	}
}

// (A) Ancillary — a second check call sees the run persisted by the first.
func TestCheckPersistence(t *testing.T) {
	proj, stateFile := setupTestRepo(t)
	withDir(t, proj)

	runInProc(t, stateFile, "register")

	// First check — records the run.
	if _, _, code := runInProc(t, stateFile, "check", "mypkg/mypkg.go"); code != 0 {
		t.Fatal("first check failed")
	}
	// Second check — coverage is stable and no rule violation because the
	// stored previous run has the same results.
	if _, _, code := runInProc(t, stateFile, "check", "mypkg/mypkg.go"); code != 0 {
		t.Fatal("second check failed — persistence or stability check broken")
	}
}

// (E) Exceptional — coverage drop from a seeded first run triggers exit 2.
func TestCheckCoverageDrop(t *testing.T) {
	proj, stateFile := setupTestRepo(t)
	withDir(t, proj)

	runInProc(t, stateFile, "register")

	// First check — 100% coverage recorded.
	if _, _, code := runInProc(t, stateFile, "check", "mypkg/mypkg.go"); code != 0 {
		t.Fatal("first check failed")
	}

	// Add an untested function to drop coverage, then commit.
	pkgFile := filepath.Join(proj, "mypkg", "mypkg.go")
	if err := os.WriteFile(pkgFile, []byte(
		"package mypkg\n\n"+
			"func Add(a, b int) int { return a + b }\n\n"+
			"func Sub(a, b int) int { return a - b }\n",
	), 0644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, proj, "git", "add", ".")
	mustRun(t, proj, "git", "commit", "-m", "add Sub without test")

	_, errOut, code := runInProc(t, stateFile, "check", "mypkg/mypkg.go")
	if code != 2 {
		t.Errorf("expected exit code 2 on coverage drop, got %d", code)
	}
	if !strings.Contains(errOut, "coverage") {
		t.Errorf("expected 'coverage' in stderr, got: %q", errOut)
	}
}

// (E) Exceptional — fixing two failing tests in one edit triggers red-green violation.
func TestCheckRedGreenViolation(t *testing.T) {
	proj, stateFile := setupTestRepo(t)

	// Overwrite the test file with two failing tests, then commit.
	testFile := filepath.Join(proj, "mypkg", "mypkg_test.go")
	if err := os.WriteFile(testFile, []byte(`package mypkg

import "testing"

func TestAdd(t *testing.T) { t.Error("failing") }
func TestSub(t *testing.T) { t.Error("failing") }
`), 0644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, proj, "git", "add", ".")
	mustRun(t, proj, "git", "commit", "-m", "two failing tests")

	withDir(t, proj)
	runInProc(t, stateFile, "register")

	// First check — records a run with 2 failures (no previous run → no violation).
	runInProc(t, stateFile, "check", "mypkg/mypkg.go")

	// Fix both tests in one edit and commit.
	if err := os.WriteFile(testFile, []byte(`package mypkg

import "testing"

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Error("expected 3")
	}
}
func TestSub(t *testing.T) {}
`), 0644); err != nil {
		t.Fatal(err)
	}
	mustRun(t, proj, "git", "add", ".")
	mustRun(t, proj, "git", "commit", "-m", "fix both tests at once")

	_, errOut, code := runInProc(t, stateFile, "check", "mypkg/mypkg.go")
	if code != 2 {
		t.Errorf("expected exit code 2 on red-green violation, got %d", code)
	}
	if !strings.Contains(errOut, "TDD violation") {
		t.Errorf("expected 'TDD violation' in stderr, got: %q", errOut)
	}
}
