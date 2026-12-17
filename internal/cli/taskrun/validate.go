package taskrun

import (
	"fmt"
	"strings"

	"github.com/pirakansa/vorbere/internal/cli/manifest"
)

// ValidateDependencies checks every task for undefined dependencies and cycles.
func ValidateDependencies(cfg *manifest.TaskConfig) error {
	active := make(map[string]bool)
	done := make(map[string]bool)
	for _, name := range ListTaskNames(cfg) {
		if err := visitDependencies(cfg, name, active, done, nil); err != nil {
			return err
		}
	}
	return nil
}

// PlanTask returns the command-bearing tasks reachable from name in execution order.
func PlanTask(cfg *manifest.TaskConfig, name string) ([]string, error) {
	var plan []string
	err := visitDependencies(cfg, name, make(map[string]bool), make(map[string]bool), func(taskName string) {
		if strings.TrimSpace(cfg.Tasks[taskName].Run) != "" {
			plan = append(plan, taskName)
		}
	})
	if err != nil {
		return nil, err
	}
	return plan, nil
}

func visitDependencies(cfg *manifest.TaskConfig, name string, active, done map[string]bool, afterDependencies func(string)) error {
	if done[name] {
		return nil
	}
	if active[name] {
		return fmt.Errorf("task dependency cycle detected at %q", name)
	}
	task, ok := cfg.Tasks[name]
	if !ok {
		return fmt.Errorf("task %q is not defined", name)
	}
	active[name] = true
	for _, dependency := range task.DependsOn {
		if _, ok := cfg.Tasks[dependency]; !ok {
			return fmt.Errorf("task %q depends on undefined task %q", name, dependency)
		}
		if err := visitDependencies(cfg, dependency, active, done, afterDependencies); err != nil {
			return err
		}
	}
	delete(active, name)
	done[name] = true
	if afterDependencies != nil {
		afterDependencies(name)
	}
	return nil
}
