package shared

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// publishBackup moves a completed backup without replacing any entry.
func publishBackup(source, destination string, _ []byte, _ os.FileMode) error {
	from, err := backupPathPointer(source)
	if err != nil {
		return err
	}
	to, err := backupPathPointer(destination)
	if err != nil {
		return err
	}
	if err := syscall.MoveFile(from, to); err != nil {
		return &os.LinkError{Op: "move backup", Old: source, New: destination, Err: err}
	}
	return nil
}

// backupPathPointer prepares paths for MoveFile, including long paths.
func backupPathPointer(path string) (*uint16, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	const longPathThreshold = 248
	if len(absolute) >= longPathThreshold && !strings.HasPrefix(absolute, `\\?\`) && !strings.HasPrefix(absolute, `\\.\`) {
		if strings.HasPrefix(absolute, `\\`) {
			absolute = `\\?\UNC\` + absolute[2:]
		} else {
			absolute = `\\?\` + absolute
		}
	}
	return syscall.UTF16PtrFromString(absolute)
}
