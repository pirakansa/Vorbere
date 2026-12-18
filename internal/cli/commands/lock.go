package commands

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/pirakansa/vorbere/internal/cli/manifest"
	"github.com/pirakansa/vorbere/internal/cli/shared"
	"github.com/spf13/cobra"
)

func requireLocalLockConfig(configPath string) error {
	if manifest.IsRemoteConfigLocation(configPath) {
		return newExitCodeError(shared.ExitConfigError, errors.New("artifact locking requires a local configuration"))
	}
	absolute, err := filepath.Abs(configPath)
	if err != nil {
		return newExitCodeError(shared.ExitConfigError, err)
	}
	if manifest.IsLockPath(filepath.Dir(absolute), absolute) {
		return newExitCodeError(shared.ExitConfigError, errors.New("the manifest and lock file must have different paths"))
	}
	return nil
}

func newLockCmd(ctx *appContext) *cobra.Command {
	return &cobra.Command{
		Use:   "lock",
		Short: "Record configured artifact digests in vorbere.lock",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireLocalLockConfig(ctx.configPath); err != nil {
				return err
			}
			taskCfg, rootDir, err := loadTaskAndRoot(ctx.configPath)
			if err != nil {
				return err
			}
			cfg, err := manifest.ResolveSyncConfig(taskCfg, ctx.configPath)
			if err != nil {
				return newExitCodeError(shared.ExitConfigError, err)
			}
			if err := manifest.WriteLock(cfg, rootDir); err != nil {
				return newExitCodeError(shared.ExitSyncFailed, err)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s\n", manifest.LockFilename)
			return err
		},
	}
}
