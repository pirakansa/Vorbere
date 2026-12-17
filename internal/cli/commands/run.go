package commands

import (
	"fmt"
	"io"

	"github.com/pirakansa/vorbere/internal/cli/shared"
	"github.com/pirakansa/vorbere/internal/cli/taskrun"
	"github.com/spf13/cobra"
)

func newRunCmd(ctx *appContext) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "run <task> [--dry-run] [-- args...]",
		Short: "Run a common task",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			taskCfg, rootDir, err := loadTaskAndRoot(ctx.configPath)
			if err != nil {
				return err
			}
			taskName := args[0]
			taskArgs := []string{}
			if len(args) > 1 {
				taskArgs = args[1:]
			}
			if _, ok := taskCfg.Tasks[taskName]; !ok {
				return newExitCodeError(shared.ExitTaskUndefined, taskNotDefined(taskName, taskrun.ListTaskNames(taskCfg), cmd.Flags().Changed("config")))
			}
			if dryRun {
				plan, err := taskrun.PlanTask(taskCfg, taskName)
				if err != nil {
					return newExitCodeError(shared.ExitTaskFailed, err)
				}
				return printTaskPlan(cmd.OutOrStdout(), plan)
			}
			if err := taskrun.RunTask(taskCfg, taskName, rootDir, taskArgs); err != nil {
				return newExitCodeError(shared.ExitTaskFailed, err)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Show task execution order without running commands")
	return cmd
}

func printTaskPlan(output io.Writer, plan []string) error {
	if len(plan) == 0 {
		_, err := fmt.Fprintln(output, "No task commands to run.")
		return err
	}
	if _, err := fmt.Fprintln(output, "Execution plan"); err != nil {
		return err
	}
	for index, name := range plan {
		if _, err := fmt.Fprintf(output, "  %d. %s\n", index+1, name); err != nil {
			return err
		}
	}
	return nil
}
