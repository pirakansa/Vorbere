package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

func newInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create vorbere.yaml template",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := writeIfNotExists("vorbere.yaml", taskTemplate()); err != nil {
				return err
			}
			fmt.Println("initialized: vorbere.yaml")
			return nil
		},
	}
	return cmd
}

func writeIfNotExists(path, content string) error {
	_, err := os.Stat(path)
	if err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

func taskTemplate() string {
	return `version: 1
tasks:
  setup:
    run: "echo define setup command"
    desc: prepare the workspace
  check:
    run: "echo define static checks command"
    desc: run static checks
  test:
    run: "echo define test command"
    desc: run tests
  build:
    run: "echo define build command"
    desc: build artifacts
  ci:
    depends_on: [setup, check, test, build]
# To enable sync, uncomment this example and set your repository URL and file name.
# repositories:
#   - url: https://example.com/
#     files:
#       - file_name: path/to/file
#         out_dir: .
#         rename: file
#         mode: "0644"
`
}
