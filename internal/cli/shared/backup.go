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
	ts := now.Format("20060102150405")
	backupPath := fmt.Sprintf("%s.%s.bak", path, ts)
	temporary, err := os.CreateTemp(filepath.Dir(backupPath), ".vorbere-backup-*")
	if err != nil {
		return err
	}
	published := false
	defer func() {
		temporary.Close()
		if !published {
			os.Remove(temporary.Name())
		}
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
	if err := os.Rename(temporary.Name(), backupPath); err != nil {
		return err
	}
	published = true
	return nil
}
