package graph

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// testEvent is the JSON structure emitted by `go test -v -json`.
type testEvent struct {
	Action  string `json:"Action"`
	Package string `json:"Package"`
	Test    string `json:"Test"`
}

// ParseTestJSON parses newline-delimited JSON from `go test -v -json`.
// Returns only leaf test function results (Test field non-empty, Action is "pass" or "fail").
func ParseTestJSON(r io.Reader) ([]TestResult, error) {
	var results []TestResult
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev testEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, fmt.Errorf("parsing test JSON: %w", err)
		}
		if ev.Test == "" {
			continue
		}
		if ev.Action != "pass" && ev.Action != "fail" {
			continue
		}
		results = append(results, TestResult{
			Name:    ev.Test,
			Package: ev.Package,
			Passed:  ev.Action == "pass",
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

// ParseCoverProfile parses a go coverage profile (cover.out format).
// Returns pkg import path -> line coverage ratio [0.0, 1.0].
// Computed as: sum(numStmt where count>0) / sum(numStmt) per package.
func ParseCoverProfile(r io.Reader) (map[string]float64, error) {
	type pkgStats struct {
		covered int
		total   int
	}
	stats := map[string]*pkgStats{}

	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		// Format: name.go:startLine.startCol,endLine.endCol numStmt count
		// e.g.: trees/graph/graph.go:10.1,20.5 3 1
		colonIdx := strings.LastIndex(line, ":")
		if colonIdx < 0 {
			continue
		}
		filePath := line[:colonIdx]
		rest := line[colonIdx+1:]

		// rest is: "startLine.startCol,endLine.endCol numStmt count"
		parts := strings.Fields(rest)
		if len(parts) != 3 {
			continue
		}
		numStmt, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		count, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}

		// Derive package import path: strip the filename from the path
		pkgPath := path.Dir(filePath)

		if _, ok := stats[pkgPath]; !ok {
			stats[pkgPath] = &pkgStats{}
		}
		stats[pkgPath].total += numStmt
		if count > 0 {
			stats[pkgPath].covered += numStmt
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	coverage := make(map[string]float64, len(stats))
	for pkg, s := range stats {
		if s.total == 0 {
			coverage[pkg] = 0.0
		} else {
			coverage[pkg] = float64(s.covered) / float64(s.total)
		}
	}
	return coverage, nil
}
