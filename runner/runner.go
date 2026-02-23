package runner

import "trees/graph"

// Runner is implemented by each language plugin.
type Runner interface {
	Name() string
	Matches(filePath string) bool
	Run(repoRoot, pkgDir string) ([]graph.TestResult, map[string]float64, error)
}

// Registry holds the registered runners and picks one per file.
type Registry struct {
	runners []Runner
}

func NewRegistry() *Registry {
	return &Registry{}
}

func (r *Registry) Register(runner Runner) {
	r.runners = append(r.runners, runner)
}

// FindRunner returns the first registered runner that matches filePath, or nil.
func (r *Registry) FindRunner(filePath string) Runner {
	for _, rr := range r.runners {
		if rr.Matches(filePath) {
			return rr
		}
	}
	return nil
}
