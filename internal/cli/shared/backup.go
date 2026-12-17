package shared

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	BackupNone      = "none"
	BackupTimestamp = "timestamp"
)

func BackupFile(path string, content []byte, mode os.FileMode, strategy string, now time.Time) error {
	if strategy != BackupTimestamp {
		return nil
	}
	base := fmt.Sprintf("%s.%s", path, now.Format("20060102150405"))
	temporary, err := os.CreateTemp(filepath.Dir(path), ".vorbere-backup-*")
	if err != nil {
		return err
	}
	defer func() {
		temporary.Close()
		os.Remove(temporary.Name())
	}()

	if _, err := temporary.Write(content); err != nil {
		return err
	}
	if err := temporary.Chmod(mode.Perm()); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	backupPath := base + ".bak"
	for suffix := 1; ; suffix++ {
		err := publishBackup(temporary.Name(), backupPath, content, mode.Perm())
		if !os.IsExist(err) {
			return err
		}
		// A directory at the backup path is a configuration error.
		if info, statErr := os.Lstat(backupPath); statErr == nil && info.IsDir() {
			return err
		}
		backupPath = fmt.Sprintf("%s.%d.bak", base, suffix)
	}
}

// writeExclusiveBackup is used when the filesystem cannot publish the staged file
// without replacing an existing name.
func writeExclusiveBackup(path string, content []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	complete := false
	defer func() {
		file.Close()
		if !complete {
			os.Remove(path)
		}
	}()
	if _, err := file.Write(content); err != nil {
		return err
	}
	if err := file.Chmod(mode); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	complete = true
	return nil
}
