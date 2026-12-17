//go:build !windows

package shared

import "os"

// publishBackup creates a name for a completed backup without replacing any entry.
func publishBackup(source, destination string, content []byte, mode os.FileMode) error {
	if err := os.Link(source, destination); err == nil || os.IsExist(err) {
		return err
	}
	return writeExclusiveBackup(destination, content, mode)
}
