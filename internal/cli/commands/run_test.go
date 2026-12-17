package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pirakansa/vorbere/internal/cli/shared"
)

func TestRunDryRun(t *testing.T) {
	path := writeRunConfig(t, `tasks:
  ci:
    depends_on: [left, right]
    run: 'echo fictitious-command > sentinel'
    env:
      TOKEN: fictitious-environment
  left:
    depends_on: [shared]
  right:
    depends_on: [shared]
    run: 'touch sentinel'
  shared:
    run: 'touch sentinel'
  unrelated:
    depends_on: [undefined]
`)
	output, err := executeRun(t, path, "ci", "--dry-run", "--", "fictitious-argument")
	if err != nil {
		t.Fatal(err)
	}
	const want = "Execution plan\n  1. shared\n  2. right\n  3. ci\n"
	if output != want {
		t.Fatalf("dry run output = %q, want %q", output, want)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "sentinel")); !os.IsNotExist(err) {
		t.Fatalf("unexpected side effect or stat error: %v", err)
	}
}

func TestRunDryRunRejectsInvalidGraph(t *testing.T) {
	path := writeRunConfig(t, `tasks:
  first:
    run: 'touch sentinel'
  missing:
    depends_on: [first, undefined]
  cycle:
    depends_on: [first, cycle]
`)
	for _, tc := range []struct {
		task, message string
		exit          int
	}{
		{"missing", "undefined task", shared.ExitTaskFailed},
		{"cycle", "dependency cycle", shared.ExitTaskFailed},
		{"unknown", `task "unknown" is not defined`, shared.ExitTaskUndefined},
	} {
		t.Run(tc.task, func(t *testing.T) {
			output, err := executeRun(t, path, "--dry-run", tc.task)
			if err == nil || !strings.Contains(err.Error(), tc.message) || mapExitCode(err) != tc.exit || output != "" {
				t.Fatalf("output = %q, err = %v; want no output and exit code %d", output, err, tc.exit)
			}
		})
	}
}

func TestRunDryRunAfterSeparatorIsPassedToTask(t *testing.T) {
	path := writeRunConfig(t, `tasks:
  capture:
    run: 'printf "%s" > captured'
`)
	if _, err := executeRun(t, path, "capture", "--", "--dry-run"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(filepath.Dir(path), "captured"))
	if err != nil || string(content) != "--dry-run" {
		t.Fatalf("captured = %q, err = %v", content, err)
	}
}

func writeRunConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vorbere.yaml")
	if err := os.WriteFile(path, []byte("version: 1\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func executeRun(t *testing.T, path string, args ...string) (string, error) {
	t.Helper()
	cmd := NewRootCmd("test")
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetArgs(append([]string{"--config", path, "run"}, args...))
	err := cmd.Execute()
	return output.String(), err
}

func TestRunUndefinedRequestedTask(t *testing.T) {
	path := writeRunConfig(t, "tasks:\n  build:\n    run: 'echo built'\n")
	for _, args := range [][]string{{"biuld"}, {"biuld", "--dry-run"}} {
		output, err := executeRun(t, path, args...)
		const want = "task \"biuld\" is not defined.\nDid you mean \"build\"?\nRun `vorbere tasks list` to list available tasks using the same --config value."
		if err == nil || err.Error() != want || mapExitCode(err) != shared.ExitTaskUndefined || output != "" {
			t.Fatalf("args = %v, output = %q, err = %v", args, output, err)
		}
	}
}
