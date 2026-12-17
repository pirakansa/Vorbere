package manifest

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/pirakansa/vorbere/internal/cli/shared"
)

func applyRule(targetPath string, incoming []byte, fileMode string, enforceMode bool, opts SyncOptions) (string, error) {
	current, currentMode, err := readTarget(targetPath)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}

	incomingHash := shared.SHA256Hex(incoming)
	if exists && shared.SHA256Hex(current) == incomingHash {
		if enforceMode {
			perm, err := resolveOutputMode(fileMode)
			if err != nil {
				return "", err
			}
			return syncExistingMode(targetPath, perm, opts.DryRun)
		}
		return outcomeUnchanged, nil
	}

	backup := shared.BackupTimestamp
	if opts.Overwrite {
		backup = shared.BackupNone
	}

	return writeTarget(targetPath, incoming, current, currentMode, exists, fileMode, backup, opts)
}

func readTarget(path string) ([]byte, os.FileMode, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, 0, err
	}
	content, err := io.ReadAll(file)
	return content, info.Mode(), err
}

func writeTarget(path string, incoming, current []byte, currentMode os.FileMode, existed bool, fileMode, backup string, opts SyncOptions) (string, error) {
	if opts.DryRun {
		if existed {
			return outcomeUpdated, nil
		}
		return outcomeCreated, nil
	}
	if existed {
		if err := shared.BackupFile(path, current, currentMode, backup, opts.Now()); err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	perm, err := resolveOutputMode(fileMode)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, incoming, perm); err != nil {
		return "", err
	}
	if existed {
		return outcomeUpdated, nil
	}
	return outcomeCreated, nil
}

func syncExistingMode(path string, perm os.FileMode, dryRun bool) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return outcomeUnchanged, nil
	}
	mask := os.ModePerm
	if runtime.GOOS == "windows" {
		// Windows uses only the owner write bit to represent read-only files.
		mask = 0o200
	}
	if info.Mode()&mask == perm&mask {
		return outcomeUnchanged, nil
	}
	if !dryRun {
		if err := os.Chmod(path, perm.Perm()); err != nil {
			return "", err
		}
	}
	return outcomeUpdated, nil
}

func resolveOutputMode(value string) (os.FileMode, error) {
	if strings.TrimSpace(value) == "" {
		return 0o644, nil
	}
	parsed, err := strconv.ParseUint(value, 8, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid file mode %q", value)
	}
	return os.FileMode(parsed), nil
}
