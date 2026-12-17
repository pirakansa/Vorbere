package shared

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestBackupFilePreservesPermissions(t *testing.T) {
	modeMask := os.ModePerm
	if runtime.GOOS == "windows" {
		modeMask = 0o200
	}

	for _, name := range []string{"new", "existing"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "source")
			content := []byte("original contents")
			now := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			backup := path + ".20260102030405.bak"
			if name == "existing" {
				if err := os.WriteFile(backup, []byte("stale backup"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := BackupFile(path, content, 0o440, BackupTimestamp, now); err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS == "windows" {
				t.Cleanup(func() {
					os.Chmod(backup, 0o600)
				})
			}
			got, err := os.ReadFile(backup)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(content) {
				t.Errorf("backup content = %q, want %q", got, content)
			}
			info, err := os.Stat(backup)
			if err != nil {
				t.Fatal(err)
			}
			if mode := info.Mode() & modeMask; mode != 0o440&modeMask {
				t.Errorf("backup mode = %04o, want %04o", mode, 0o440&modeMask)
			}
		})
	}
}
