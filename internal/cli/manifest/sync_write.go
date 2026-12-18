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
	if opts.Locked && IsLockPath(opts.RootDir, targetPath) {
		return "", fmt.Errorf("sync output cannot replace %s", LockFilename)
	}
	entry, err := os.Lstat(targetPath)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	isLink := entry != nil && entry.Mode()&os.ModeSymlink != 0
	if isLink {
		referent, err := os.Stat(targetPath)
		if err != nil {
			return "", fmt.Errorf("cannot inspect symbolic link output %q: %w", targetPath, err)
		}
		entry = referent
	}
	if entry != nil && !entry.Mode().IsRegular() {
		return "", fmt.Errorf("output %q is not a regular file", targetPath)
	}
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

	if isLink {
		return "", fmt.Errorf("cannot replace symbolic link output %q", targetPath)
	}
	return writeTarget(targetPath, incoming, current, currentMode, exists, fileMode, enforceMode, opts)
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
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("output %q is not a regular file", path)
	}
	content, err := io.ReadAll(file)
	return content, info.Mode(), err
}

func writeTarget(path string, incoming, current []byte, currentMode os.FileMode, existed bool, fileMode string, enforceMode bool, opts SyncOptions) (string, error) {
	perm, err := resolveOutputMode(fileMode)
	if err != nil {
		return "", err
	}
	outcome := outcomeCreated
	if existed {
		outcome = outcomeUpdated
		if !enforceMode {
			perm = currentMode
		}
	}
	if opts.DryRun {
		return outcome, nil
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", err
	}
	stagingDir, err := os.MkdirTemp(parent, ".vorbere-output-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stagingDir)

	stagedPath := filepath.Join(stagingDir, "output")
	if err := stageOutput(stagedPath, incoming, perm.Perm(), existed); err != nil {
		return "", err
	}
	if existed && !opts.Overwrite {
		if err := shared.BackupFile(path, current, currentMode, shared.BackupTimestamp, opts.Now()); err != nil {
			return "", err
		}
	}
	if err := os.Rename(stagedPath, path); err != nil {
		return "", err
	}
	return outcome, nil
}

func stageOutput(path string, content []byte, perm os.FileMode, setExactMode bool) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(content); err != nil {
		return err
	}
	if setExactMode {
		if err := file.Chmod(perm); err != nil {
			return err
		}
	}
	return file.Close()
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
