package taskrun

import (
	"fmt"

	"github.com/pirakansa/vorbere/internal/cli/manifest"
)

// ValidateDependencies checks every task for undefined dependencies and cycles.
func ValidateDependencies(cfg *manifest.TaskConfig) error {
	active := make(map[string]bool)
	done := make(map[string]bool)
	for _, name := range ListTaskNames(cfg) {
		if err := visitDependencies(cfg, name, active, done); err != nil {
			return err
		}
	}
	return nil
}

func visitDependencies(cfg *manifest.TaskConfig, name string, active, done map[string]bool) error {
	if done[name] {
		return nil
	}
	if active[name] {
		return fmt.Errorf("task dependency cycle detected at %q", name)
	}
	active[name] = true
	for _, dependency := range cfg.Tasks[name].DependsOn {
		if _, ok := cfg.Tasks[dependency]; !ok {
			return fmt.Errorf("task %q depends on undefined task %q", name, dependency)
		}
		if err := visitDependencies(cfg, dependency, active, done); err != nil {
			return err
		}
	}
	delete(active, name)
	done[name] = true
	return nil
}
