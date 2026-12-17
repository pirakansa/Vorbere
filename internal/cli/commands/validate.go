package commands

import (
	"fmt"

	"github.com/pirakansa/vorbere/internal/cli/manifest"
	"github.com/pirakansa/vorbere/internal/cli/shared"
	"github.com/pirakansa/vorbere/internal/cli/taskrun"
	"github.com/spf13/cobra"
)

func newValidateCmd(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check the manifest before running tasks or syncing files",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, rootDir, err := loadTaskAndRootWith(ctx.configPath, manifest.LoadTaskConfigForValidation)
			if err != nil {
				return err
			}
			if err := taskrun.ValidateDependencies(cfg); err != nil {
				return newExitCodeError(shared.ExitConfigError, err)
			}
			if err := manifest.ValidateSyncRules(cfg, ctx.configPath, rootDir); err != nil {
				return newExitCodeError(shared.ExitConfigError, err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Manifest is valid.")
			return err
		},
	}
}
