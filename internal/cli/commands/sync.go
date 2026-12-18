package commands

import (
	"errors"
	"fmt"

	"github.com/pirakansa/vorbere/internal/cli/manifest"
	"github.com/pirakansa/vorbere/internal/cli/shared"
	"github.com/spf13/cobra"
)

type syncCommandOptions struct {
	overwrite bool
	dryRun    bool
	check     bool
	locked    bool
}

func newSyncCmd(ctx *appContext) *cobra.Command {
	opts := &syncCommandOptions{}

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync files from manifest sources",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSyncWithOptions(ctx, *opts)
		},
	}
	cmd.Flags().BoolVar(&opts.overwrite, "overwrite", false, "overwrite existing files without timestamp backup")
	cmd.Flags().BoolVar(&opts.dryRun, "dry-run", false, "show actions without writing files")
	cmd.Flags().BoolVar(&opts.check, "check", false, "check for sync changes without writing files")
	cmd.Flags().BoolVar(&opts.locked, "locked", false, "verify artifacts against vorbere.lock")
	return cmd
}

func runSyncWithOptions(ctx *appContext, opts syncCommandOptions) error {
	if opts.locked {
		if err := requireLocalLockConfig(ctx.configPath); err != nil {
			return err
		}
	}
	taskCfg, rootDir, err := loadTaskAndRoot(ctx.configPath)
	if err != nil {
		return err
	}
	syncCfg, err := manifest.ResolveSyncConfig(taskCfg, ctx.configPath)
	if err != nil {
		return newExitCodeError(shared.ExitConfigError, err)
	}

	res, err := manifest.Sync(syncCfg, manifest.SyncOptions{
		RootDir:   rootDir,
		Overwrite: opts.overwrite,
		DryRun:    opts.dryRun || opts.check,
		Locked:    opts.locked,
		OnFile: func(progress manifest.SyncFileProgress) {
			fmt.Println(formatSyncProgress(progress))
		},
	})
	printSyncResult(res)
	if err != nil {
		return newExitCodeError(shared.ExitSyncFailed, err)
	}
	if opts.check && (res.Created > 0 || res.Updated > 0) {
		return newExitCodeError(shared.ExitSyncDrift, errors.New("sync would change files"))
	}
	return nil
}

func printSyncResult(res *manifest.SyncResult) {
	if res == nil {
		return
	}
	fmt.Printf("created=%d updated=%d unchanged=%d\n", res.Created, res.Updated, res.Unchanged)
}

func formatSyncProgress(progress manifest.SyncFileProgress) string {
	return fmt.Sprintf("[%d/%d] %s %s", progress.Index, progress.Total, progress.Outcome, progress.Path)
}
